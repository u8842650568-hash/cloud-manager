package service

import (
	"encoding/xml"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"

	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/config"

	"gorm.io/gorm"
)

// NetworkService 网络管理服务
type NetworkService struct {
	db           *gorm.DB
	nomadService *NomadService
	agentClient  *AgentClient
}

// NewNetworkService 创建网络服务
func NewNetworkService(db *gorm.DB, nomadService *NomadService) *NetworkService {
	var ac *AgentClient
	if client, err := NewAgentClient(); err == nil {
		ac = client
	}
	return &NetworkService{
		db:           db,
		nomadService: nomadService,
		agentClient:  ac,
	}
}

// List 获取网络列表
func (s *NetworkService) List(page, pageSize int, nodeName, keyword, status string) ([]*models.Network, int64, error) {
	var networks []*models.Network
	var total int64

	query := s.db.Model(&models.Network{})

	if nodeName != "" {
		query = query.Where("node_name = ?", nodeName)
	}
	if keyword != "" {
		query = query.Where("name LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Project").Preload("Creator").
		Order("id DESC").
		Offset(offset).Limit(pageSize).
		Find(&networks).Error; err != nil {
		return nil, 0, err
	}

	return networks, total, nil
}

// Get 获取单个网络
func (s *NetworkService) Get(id uint) (*models.Network, error) {
	var network models.Network
	if err := s.db.Preload("Project").Preload("Creator").First(&network, id).Error; err != nil {
		return nil, err
	}
	return &network, nil
}

// Create 创建网络
func (s *NetworkService) Create(name, nodeName, subnet, gateway, dhcpStart, dhcpEnd, description string, autoStart bool, projectID, creatorID uint) (*models.Network, error) {
	// Resolve node name to canonical agent name (e.g. "nomad-204" -> "consul-204")
	if s.agentClient != nil {
		nodeName = s.agentClient.ResolveNodeName(nodeName)
	}

	// Validate subnet and gateway
	ip, ipNet, err := net.ParseCIDR(subnet)
	if err != nil {
		return nil, fmt.Errorf("无效的子网格式: %s", subnet)
	}
	_ = ip

	if net.ParseIP(gateway) == nil {
		return nil, fmt.Errorf("无效的网关地址: %s", gateway)
	}

	// Auto-calculate DHCP range if not provided
	mask := ipNet.Mask
	if dhcpStart == "" || dhcpEnd == "" {
		// Use .100-.200 range in the subnet
		subnetIP := ipNet.IP
		dhcpStart, dhcpEnd = autoDHCPRange(subnetIP, mask)
	}

	// Generate bridge name from network name
	bridgeName := "virbr-" + strings.ReplaceAll(name, "_", "-")
	if len(bridgeName) > 15 {
		bridgeName = bridgeName[:15]
	}

	// Calculate netmask from CIDR
	netmask := net.IP(mask).String()

	// Build libvirt network XML
	xmlContent := buildNetworkXML(name, bridgeName, gateway, netmask, dhcpStart, dhcpEnd)

	// Create network on target node
	if s.isLocalNode(nodeName) {
		if err := s.createLocalNetwork(xmlContent, name); err != nil {
			return nil, fmt.Errorf("创建本地网络失败: %w", err)
		}
	} else {
		if err := s.createRemoteNetwork(nodeName, xmlContent, name); err != nil {
			return nil, fmt.Errorf("创建远程网络失败: %w", err)
		}
	}

	// Save to database
	network := &models.Network{
		Name:        name,
		BridgeName:  bridgeName,
		Description: description,
		Subnet:      subnet,
		Gateway:     gateway,
		DHCPStart:   dhcpStart,
		DHCEnd:      dhcpEnd,
		Status:      models.NetworkStatusActive,
		NodeName:    nodeName,
		AutoStart:   autoStart,
		ProjectID:   projectID,
		CreatorID:   creatorID,
	}

	if err := s.db.Create(network).Error; err != nil {
		// Try to cleanup the libvirt network
		if s.isLocalNode(nodeName) {
			exec.Command("virsh", "net-destroy", name).Run()
			exec.Command("virsh", "net-undefine", name).Run()
		}
		return nil, fmt.Errorf("保存网络记录失败: %w", err)
	}

	return network, nil
}

// Delete 删除网络
func (s *NetworkService) Delete(id uint) error {
	network, err := s.Get(id)
	if err != nil {
		return err
	}

	// 1. 禁止删除 default 网络
	if network.Name == "default" {
		return fmt.Errorf("默认网络不可删除")
	}

	// 2. 检查是否有 VM 在使用该网桥
	vmCount := s.countVMsOnBridge(network.BridgeName, network.NodeName)
	if vmCount > 0 {
		return fmt.Errorf("该网络上有 %d 台虚拟机正在使用，无法删除", vmCount)
	}

	// 3. Delete from libvirt
	if s.isLocalNode(network.NodeName) {
		exec.Command("virsh", "net-destroy", network.Name).Run()
		exec.Command("virsh", "net-undefine", network.Name).Run()
	} else {
		s.deleteRemoteNetwork(network.NodeName, network.Name)
	}

	// Hard delete from database (networks don't need cooling period)
	return s.db.Unscoped().Delete(network).Error
}

// Update 更新网络（仅限未被使用的网络）
func (s *NetworkService) Update(id uint, subnet, gateway, dhcpStart, dhcpEnd, description string) (*models.Network, error) {
	network, err := s.Get(id)
	if err != nil {
		return nil, err
	}

	// 禁止修改 default 网络
	if network.Name == "default" {
		return nil, fmt.Errorf("默认网络不可修改")
	}

	// 检查是否有 VM 在使用该网桥
	vmCount := s.countVMsOnBridge(network.BridgeName, network.NodeName)
	if vmCount > 0 {
		return nil, fmt.Errorf("该网络上有 %d 台虚拟机正在使用，无法修改", vmCount)
	}

	// 标准化 subnet 为 CIDR 格式
	subnet = normalizeSubnet(subnet)

	// 校验新参数
	_, ipNet, err := net.ParseCIDR(subnet)
	if err != nil {
		return nil, fmt.Errorf("无效的子网格式: %s", subnet)
	}
	if net.ParseIP(gateway) == nil {
		return nil, fmt.Errorf("无效的网关地址: %s", gateway)
	}

	// 计算网关所在的 netmask（从 subnet CIDR 推导）
	netmask := net.IP(ipNet.Mask).String()

	// 如果 DHCP 范围为空，自动计算
	if dhcpStart == "" || dhcpEnd == "" {
		dhcpStart, dhcpEnd = autoDHCPRange(ipNet.IP, ipNet.Mask)
	}

	// 重建 libvirt 网络：先删后建
	xmlContent := buildNetworkXML(network.Name, network.BridgeName, gateway, netmask, dhcpStart, dhcpEnd)

	if s.isLocalNode(network.NodeName) {
		exec.Command("virsh", "net-destroy", network.Name).Run()
		exec.Command("virsh", "net-undefine", network.Name).Run()
		if err := s.createLocalNetwork(xmlContent, network.Name); err != nil {
			return nil, fmt.Errorf("重建网络失败: %w", err)
		}
	} else {
		s.deleteRemoteNetwork(network.NodeName, network.Name)
		if err := s.createRemoteNetwork(network.NodeName, xmlContent, network.Name); err != nil {
			return nil, fmt.Errorf("重建远程网络失败: %w", err)
		}
	}

	// 更新数据库
	updates := map[string]interface{}{
		"subnet":      subnet,
		"gateway":     gateway,
		"dhcp_start":  dhcpStart,
		"dhc_end":     dhcpEnd,
		"description": description,
	}
	if err := s.db.Model(network).Updates(updates).Error; err != nil {
		return nil, err
	}

	return s.Get(id)
}

// countVMsOnBridge 统计指定节点上使用某个网桥的 VM 数量
func (s *NetworkService) countVMsOnBridge(bridgeName, nodeName string) int64 {
	var count int64
	s.db.Model(&models.VM{}).
		Where("bridge = ? AND node_name = ? AND status != ?",
			bridgeName, nodeName, models.VMStatusPendingDelete).
		Count(&count)
	return count
}

// SyncAll 同步所有节点的网络信息
func (s *NetworkService) SyncAll() (int, int, error) {
	totalSynced := 0
	totalCreated := 0

	// Sync local node
	localNodeName := config.C.Libvirt.NodeName
	if localNodeName == "" {
		hostname, _ := os.Hostname()
		localNodeName = hostname
	}

	localNetworks, err := s.listLocalNetworks()
	if err == nil {
		synced, created := s.syncNetworksToDB(localNodeName, localNetworks)
		totalSynced += synced
		totalCreated += created
	}

	// Sync remote agent nodes
	if s.agentClient != nil {
		for _, nodeName := range s.agentClient.GetNodes() {
			if nodeName == localNodeName {
				continue
			}
			remoteNetworks, err := s.listRemoteNetworks(nodeName)
			if err != nil {
				fmt.Printf("Warning: failed to sync networks from %s: %v\n", nodeName, err)
				continue
			}
			synced, created := s.syncNetworksToDB(nodeName, remoteNetworks)
			totalSynced += synced
			totalCreated += created
		}
	}

	return totalSynced, totalCreated, nil
}

// --- Internal helpers ---

func (s *NetworkService) isLocalNode(nodeName string) bool {
	localName := config.C.Libvirt.NodeName
	if localName == "" {
		hostname, _ := os.Hostname()
		localName = hostname
	}
	return nodeName == "" || nodeName == localName
}

func (s *NetworkService) createLocalNetwork(xmlContent, name string) error {
	tmpFile := fmt.Sprintf("/tmp/network-%s.xml", name)
	if err := os.WriteFile(tmpFile, []byte(xmlContent), 0644); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	defer os.Remove(tmpFile)

	if err := s.createLocalNetworkFromFile(tmpFile, name); err != nil {
		return err
	}
	return nil
}

func (s *NetworkService) createLocalNetworkFromFile(xmlFile, name string) error {
	// Define network
	cmd := exec.Command("virsh", "net-define", xmlFile)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("virsh net-define 失败: %s: %w", strings.TrimSpace(string(output)), err)
	}

	// Start network
	cmd = exec.Command("virsh", "net-start", name)
	if output, err := cmd.CombinedOutput(); err != nil {
		fmt.Printf("Warning: virsh net-start failed: %s\n", string(output))
	}

	// Set autostart
	cmd = exec.Command("virsh", "net-autostart", name)
	cmd.CombinedOutput()

	return nil
}

func (s *NetworkService) createRemoteNetwork(nodeName, xmlContent, name string) error {
	if s.agentClient == nil {
		return fmt.Errorf("agent 客户端未配置，无法在远程节点 %s 创建网络", nodeName)
	}
	return s.agentClient.CreateNetwork(nodeName, xmlContent, name)
}

func (s *NetworkService) deleteRemoteNetwork(nodeName, name string) error {
	if s.agentClient == nil {
		return fmt.Errorf("agent 客户端未配置")
	}
	return s.agentClient.DeleteNetwork(nodeName, name)
}

func (s *NetworkService) listLocalNetworks() ([]NetworkDetail, error) {
	cmd := exec.Command("virsh", "net-list", "--all", "--name")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var networks []NetworkDetail
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}

		detail := s.getLocalNetworkDetail(name)
		if detail != nil {
			networks = append(networks, *detail)
		}
	}
	return networks, nil
}

func (s *NetworkService) listRemoteNetworks(nodeName string) ([]NetworkDetail, error) {
	if s.agentClient == nil {
		return nil, fmt.Errorf("agent client not configured")
	}
	return s.agentClient.ListNetworks(nodeName)
}

func (s *NetworkService) getLocalNetworkDetail(name string) *NetworkDetail {
	detail := &NetworkDetail{Name: name}

	// Get network info via virsh net-info
	cmd := exec.Command("virsh", "net-info", name)
	output, err := cmd.Output()
	if err != nil {
		return detail
	}

	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])

		switch key {
		case "Bridge":
			detail.BridgeName = val
		case "State":
			if val == "active" {
				detail.Status = "active"
			} else {
				detail.Status = "inactive"
			}
		case "Autostart":
			detail.AutoStart = val == "yes"
		}
	}

	// Get DHCP info via virsh net-dumpxml
	xmlCmd := exec.Command("virsh", "net-dumpxml", name)
	xmlOutput, err := xmlCmd.Output()
	if err == nil {
		var netXML libvirtNetwork
		if err := xml.Unmarshal(xmlOutput, &netXML); err == nil {
			if len(netXML.IP) > 0 {
				detail.Gateway = netXML.IP[0].Address
				detail.Netmask = netXML.IP[0].Netmask
				if detail.Netmask != "" {
					detail.Subnet = detail.Gateway + "/" + detail.Netmask
				}
				if len(netXML.IP[0].DHCP.Range) > 0 {
					detail.DHCPStart = netXML.IP[0].DHCP.Range[0].Start
					detail.DHCEnd = netXML.IP[0].DHCP.Range[0].End
				}
			}
		}
	}

	return detail
}

func (s *NetworkService) syncNetworksToDB(nodeName string, networks []NetworkDetail) (int, int) {
	synced := 0
	created := 0

	for _, net := range networks {
		synced++
		var existing models.Network
		result := s.db.Where("name = ? AND node_name = ?", net.Name, nodeName).First(&existing)

		if result.Error == gorm.ErrRecordNotFound {
			// Auto-register
			network := models.Network{
				Name:       net.Name,
				BridgeName: net.BridgeName,
				Subnet:     net.Subnet,
				Gateway:    net.Gateway,
				DHCPStart:  net.DHCPStart,
				DHCEnd:     net.DHCEnd,
				Status:     net.Status,
				NodeName:   nodeName,
				AutoStart:  net.AutoStart,
				ProjectID:  1,
				CreatorID:  1,
			}
			if err := s.db.Create(&network).Error; err == nil {
				created++
			}
		} else if result.Error == nil {
			// Update existing - only info fields, not status
			updates := map[string]interface{}{
				"bridge_name": net.BridgeName,
				"subnet":      net.Subnet,
				"gateway":     net.Gateway,
				"dhcp_start":  net.DHCPStart,
				"dhc_end":     net.DHCEnd,
			}
			s.db.Model(&existing).Updates(updates)
		}
	}

	return synced, created
}

// NetworkDetail represents parsed network info
type NetworkDetail struct {
	Name       string `json:"name"`
	BridgeName string `json:"bridge_name"`
	Status     string `json:"status"`
	AutoStart  bool   `json:"auto_start"`
	Subnet     string `json:"subnet"`
	Gateway    string `json:"gateway"`
	Netmask    string `json:"netmask"`
	DHCPStart  string `json:"dhcp_start"`
	DHCEnd     string `json:"dhcp_end"`
}

// libvirt XML structures for parsing
type libvirtNetwork struct {
	XMLName xml.Name         `xml:"network"`
	Name    string           `xml:"name"`
	Bridge  libvirtBridge    `xml:"bridge"`
	IP      []libvirtNetIP   `xml:"ip"`
}

type libvirtBridge struct {
	Name string `xml:"name,attr"`
}

type libvirtNetIP struct {
	Address  string          `xml:"address,attr"`
	Netmask  string          `xml:"netmask,attr"`
	DHCP     libvirtDHCP     `xml:"dhcp"`
}

type libvirtDHCP struct {
	Range []libvirtDHCPRange `xml:"range"`
}

type libvirtDHCPRange struct {
	Start string `xml:"start,attr"`
	End   string `xml:"end,attr"`
}

// buildNetworkXML constructs libvirt network XML
func buildNetworkXML(name, bridge, gateway, netmask, dhcpStart, dhcpEnd string) string {
	return fmt.Sprintf(`<network>
  <name>%s</name>
  <forward mode="nat">
    <nat>
      <port start="1024" end="65535"/>
    </nat>
  </forward>
  <bridge name="%s" stp="on" delay="0"/>
  <ip address="%s" netmask="%s">
    <dhcp>
      <range start="%s" end="%s"/>
    </dhcp>
  </ip>
</network>`, name, bridge, gateway, netmask, dhcpStart, dhcpEnd)
}

// autoDHCPRange generates default DHCP range from subnet
func autoDHCPRange(subnetIP net.IP, mask net.IPMask) (string, string) {
	// Use .100 to .200 in the subnet
	ip4 := subnetIP.To4()
	if ip4 == nil {
		return "", ""
	}
	start := net.IP{ip4[0], ip4[1], ip4[2], 100}
	end := net.IP{ip4[0], ip4[1], ip4[2], 200}
	return start.String(), end.String()
}

// normalizeSubnet converts "192.168.1.1/255.255.255.0" to "192.168.1.0/24"
func normalizeSubnet(subnet string) string {
	parts := strings.SplitN(subnet, "/", 2)
	if len(parts) != 2 {
		return subnet
	}
	ip := net.ParseIP(parts[0])
	if ip == nil {
		return subnet
	}
	mask := net.ParseIP(parts[1])
	if mask == nil {
		// Already CIDR notation or invalid
		return subnet
	}
	// Convert dotted netmask to CIDR prefix length
	ip4 := mask.To4()
	if ip4 == nil {
		return subnet
	}
	ones, _ := net.IPv4Mask(ip4[0], ip4[1], ip4[2], ip4[3]).Size()
	// Use the network address, not the gateway
	ipNet := &net.IPNet{IP: ip, Mask: net.CIDRMask(ones, 32)}
	return ipNet.String()
}

// AllocateIP allocates an unused IP from the network's DHCP range.
// It queries existing VMs on the same bridge to avoid conflicts.
func (s *NetworkService) AllocateIP(bridgeName string) (string, error) {
	var network models.Network
	if err := s.db.Where("bridge_name = ?", bridgeName).First(&network).Error; err != nil {
		return "", fmt.Errorf("network not found for bridge %s: %w", bridgeName, err)
	}

	if network.DHCPStart == "" || network.DHCEnd == "" {
		return "", fmt.Errorf("network %s has no DHCP range configured", bridgeName)
	}

	startIP := net.ParseIP(network.DHCPStart)
	endIP := net.ParseIP(network.DHCEnd)
	if startIP == nil || endIP == nil {
		return "", fmt.Errorf("invalid DHCP range: %s - %s", network.DHCPStart, network.DHCEnd)
	}

	// Collect all IPs already assigned to VMs on this bridge
	var assignedIPs []string
	s.db.Model(&models.VM{}).Where("bridge = ? AND ip_address != '' AND ip_address IS NOT NULL", bridgeName).
		Pluck("ip_address", &assignedIPs)
	assignedSet := make(map[string]bool)
	for _, ip := range assignedIPs {
		assignedSet[ip] = true
	}

	// Iterate from start to end, return first unassigned IP
	for ip := startIP; !ip.Equal(endIP); ip = nextIP(ip) {
		if !assignedSet[ip.String()] {
			return ip.String(), nil
		}
	}
	// Check the last IP too
	if !assignedSet[endIP.String()] {
		return endIP.String(), nil
	}

	return "", fmt.Errorf("no available IPs in DHCP range %s-%s", network.DHCPStart, network.DHCEnd)
}

// nextIP returns the next IP address (increments last octet)
func nextIP(ip net.IP) net.IP {
	result := make(net.IP, len(ip))
	copy(result, ip)
	for i := len(result) - 1; i >= 0; i-- {
		result[i]++
		if result[i] != 0 {
			break
		}
	}
	return result
}
