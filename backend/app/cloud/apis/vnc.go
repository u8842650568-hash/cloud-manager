package apis

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"
	"bdc/cloud-manager/config"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
)

// VNCController VNC 控制器
type VNCController struct {
	vmService   *service.VMService
	agentClient *service.AgentClient
	db          *gorm.DB
}

// NewVNCController 创建 VNC 控制器
func NewVNCController(db *gorm.DB, nomadService *service.NomadService) *VNCController {
	ctrl := &VNCController{
		vmService: service.NewVMService(db, nomadService),
		db:        db,
	}

	// Initialize agent client if configured
	if config.C != nil && len(config.C.Agent.Nodes) > 0 {
		client, err := service.NewAgentClient()
		if err == nil {
			ctrl.agentClient = client
		}
	}

	return ctrl
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许所有来源
	},
}

// HandleVNCWebSocket 处理 VNC WebSocket 连接
func (c *VNCController) HandleVNCWebSocket(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vm, err := c.vmService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "虚拟机不存在", err))
		return
	}

	if vm.Status != models.VMStatusRunning {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "虚拟机未运行", nil))
		return
	}

	isLocal := c.vmService.IsLocalNode(vm.NodeName)

	wsConn, err := upgrader.Upgrade(ctx.Writer, ctx.Request, nil)
	if err != nil {
		fmt.Printf("WebSocket upgrade failed: %v\n", err)
		return
	}
	defer wsConn.Close()

	if !isLocal && c.agentClient != nil {
		c.proxyVNCToAgent(wsConn, vm)
	} else {
		c.proxyVNCLocal(wsConn, vm)
	}
}

// proxyVNCLocal 本地 VNC 代理
func (c *VNCController) proxyVNCLocal(wsConn *websocket.Conn, vm *models.VM) {
	host, port, err := c.vmService.GetVNCAddress(vm.ID)
	if err != nil {
		wsConn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("获取 VNC 地址失败: %v", err)))
		return
	}

	vncAddr := fmt.Sprintf("%s:%d", host, port)
	vncConn, err := net.DialTimeout("tcp", vncAddr, 10*time.Second)
	if err != nil {
		wsConn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("连接 VNC 失败: %v", err)))
		return
	}
	defer vncConn.Close()

	fmt.Printf("VNC WebSocket connected (local): VM %d -> %s\n", vm.ID, vncAddr)
	c.tcpWSProxy(wsConn, vncConn, vm.ID)
}

// proxyVNCToAgent 通过 Agent 代理远程 VNC
// 浏览器 WS -> Backend WS -> Agent WS -> Agent TCP -> VNC
func (c *VNCController) proxyVNCToAgent(browserWS *websocket.Conn, vm *models.VM) {
	nodeName := vm.NodeName
	nodes := config.C.Agent.Nodes
	agentURL, ok := nodes[nodeName]
	if !ok {
		browserWS.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("未找到节点 %s 的 Agent 配置", nodeName)))
		return
	}

	wsURL := strings.Replace(agentURL, "https://", "wss://", 1)
	wsURL = fmt.Sprintf("%s/vm/vnc/stream?name=%s", wsURL, vm.LibvirtName)

	tlsConfig, err := c.buildAgentTLSConfig()
	if err != nil {
		browserWS.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("TLS 配置失败: %v", err)))
		return
	}

	dialer := &websocket.Dialer{
		TLSClientConfig:  tlsConfig,
		HandshakeTimeout: 10 * time.Second,
	}
	agentWS, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		browserWS.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("连接 Agent VNC 失败: %v", err)))
		return
	}
	defer agentWS.Close()

	fmt.Printf("VNC WebSocket connected (remote): VM %d -> Agent %s\n", vm.ID, nodeName)
	c.wsWSProxy(browserWS, agentWS, vm.ID)
}

// wsWSProxy 双向 WebSocket 到 WebSocket 代理（远程 VNC 场景）
func (c *VNCController) wsWSProxy(browserWS, agentWS *websocket.Conn, vmID uint) {
	done := make(chan struct{}, 2)
	var wg sync.WaitGroup
	wg.Add(2)

	// Agent WS -> Browser WS
	go func() {
		defer wg.Done()
		for {
			msgType, data, err := agentWS.ReadMessage()
			if err != nil {
				select {
				case done <- struct{}{}:
				default:
				}
				return
			}
			if err := browserWS.WriteMessage(msgType, data); err != nil {
				select {
				case done <- struct{}{}:
				default:
				}
				return
			}
		}
	}()

	// Browser WS -> Agent WS
	go func() {
		defer wg.Done()
		for {
			msgType, data, err := browserWS.ReadMessage()
			if err != nil {
				select {
				case done <- struct{}{}:
				default:
				}
				return
			}
			if err := agentWS.WriteMessage(msgType, data); err != nil {
				select {
				case done <- struct{}{}:
				default:
				}
				return
			}
		}
	}()

	wg.Wait()
	fmt.Printf("VNC WebSocket disconnected (remote): VM %d\n", vmID)
}

// tcpWSProxy 双向 TCP 到 WebSocket 代理（本地 VNC 场景）
func (c *VNCController) tcpWSProxy(wsConn *websocket.Conn, vncConn net.Conn, vmID uint) {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	// VNC TCP -> WebSocket
	go func() {
		defer wg.Done()
		buf := make([]byte, 32768)
		for {
			n, err := vncConn.Read(buf)
			if err != nil {
				close(done)
				return
			}
			if err := wsConn.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
				close(done)
				return
			}
		}
	}()

	// WebSocket -> VNC TCP
	go func() {
		defer wg.Done()
		for {
			_, data, err := wsConn.ReadMessage()
			if err != nil {
				close(done)
				return
			}
			if _, err := vncConn.Write(data); err != nil {
				close(done)
				return
			}
		}
	}()

	wg.Wait()
	fmt.Printf("VNC WebSocket disconnected: VM %d\n", vmID)
}

// buildAgentTLSConfig builds TLS config for connecting to agent
func (c *VNCController) buildAgentTLSConfig() (*tls.Config, error) {
	cfg := config.C.Agent

	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load agent client cert: %w", err)
	}

	caCert, err := os.ReadFile(cfg.CACert)
	if err != nil {
		return nil, fmt.Errorf("read CA cert: %w", err)
	}
	caCertPool := x509.NewCertPool()
	if !caCertPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("append CA cert")
	}

	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caCertPool,
		MinVersion:   tls.VersionTLS12,
	}, nil
}
