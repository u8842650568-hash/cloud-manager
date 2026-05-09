package apis

import (
	"net/http"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
)

// ConsulController Consul 控制器
type ConsulController struct {
	consulService *service.ConsulService
}

// NewConsulController 创建 Consul 控制器
func NewConsulController(addr string) (*ConsulController, error) {
	consulService, err := service.NewConsulService(addr)
	if err != nil {
		return nil, err
	}

	return &ConsulController{
		consulService: consulService,
	}, nil
}

// ListServices 获取服务列表
func (c *ConsulController) ListServices(ctx *gin.Context) {
	var req dto.ServiceListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	services, err := c.consulService.GetServices()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取服务列表失败", err))
		return
	}

	// 转换为响应格式
	items := make([]*dto.ServiceInfo, 0, len(services))
	for name, instances := range services {
		// 过滤关键字
		if req.Keyword != "" {
			// TODO: 实现关键字过滤
		}

		// 获取服务健康状态
		status, _ := c.consulService.GetServiceHealth(name)

		// 获取第一个实例的地址和端口
		address := ""
		port := 0
		if len(instances) > 0 {
			// 解析实例地址
			// instances format: ["ip:port", "ip:port"]
			// TODO: 解析地址和端口
		}

		items = append(items, &dto.ServiceInfo{
			Name:      name,
			Instances: instances,
			Status:    status,
			Address:   address,
			Port:      port,
		})
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// GetService 获取服务详情
func (c *ConsulController) GetService(ctx *gin.Context) {
	serviceName := ctx.Param("service_name")
	if serviceName == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少服务名", nil))
		return
	}

	services, name, err := c.consulService.GetService(serviceName)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "服务不存在", err))
		return
	}

	// 获取健康状态
	status, _ := c.consulService.GetServiceHealth(name)

	// 转换为响应格式
	instances := make([]string, 0, len(services))
	for _, s := range services {
		if s.Service != nil {
			instances = append(instances, s.Service.Address+":"+string(s.Service.Port))
		}
	}

	address := ""
	port := 0
	if len(services) > 0 && services[0].Service != nil {
		address = services[0].Service.Address
		port = services[0].Service.Port
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(&dto.ServiceInfo{
		Name:      name,
		Instances: instances,
		Status:    status,
		Address:   address,
		Port:      port,
	}))
}

// GetServiceHealth 获取服务健康状态
func (c *ConsulController) GetServiceHealth(ctx *gin.Context) {
	serviceName := ctx.Param("service_name")
	if serviceName == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少服务名", nil))
		return
	}

	status, err := c.consulService.GetServiceHealth(serviceName)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取健康状态失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"service": serviceName,
		"status":  status,
	}))
}

// ListKV 列出 KV 数据
func (c *ConsulController) ListKV(ctx *gin.Context) {
	var req dto.KVListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	pairs, err := c.consulService.KVList(req.Prefix)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取 KV 列表失败", err))
		return
	}

	// 转换为响应格式
	items := make([]gin.H, 0, len(pairs))
	for _, pair := range pairs {
		items = append(items, gin.H{
			"key":   pair.Key,
			"value": string(pair.Value),
		})
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// GetKV 获取 KV 数据
func (c *ConsulController) GetKV(ctx *gin.Context) {
	key := ctx.Param("key")
	if key == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少 key", nil))
		return
	}

	value, err := c.consulService.KVGet(key)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取 KV 失败", err))
		return
	}

	if value == "" {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "KV 不存在", nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"key":   key,
		"value": value,
	}))
}

// PutKV 写入 KV 数据
func (c *ConsulController) PutKV(ctx *gin.Context) {
	var req dto.KVPutRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.consulService.KVPut(req.Key, req.Value); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "写入 KV 失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"message": "写入成功",
		"key":     req.Key,
	}))
}

// DeleteKV 删除 KV 数据
func (c *ConsulController) DeleteKV(ctx *gin.Context) {
	key := ctx.Param("key")
	if key == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少 key", nil))
		return
	}

	if err := c.consulService.KVDelete(key); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "删除 KV 失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"message": "删除成功",
		"key":     key,
	}))
}

// GetAgentInfo 获取 Agent 信息
func (c *ConsulController) GetAgentInfo(ctx *gin.Context) {
	info, err := c.consulService.GetAgentInfo()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取 Agent 信息失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(info))
}
