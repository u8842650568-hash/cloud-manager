package apis

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AlertController 告警控制器
type AlertController struct {
	alertService *service.AlertService
}

// NewAlertController 创建告警控制器
func NewAlertController(db *gorm.DB, prometheusAddr string) *AlertController {
	return &AlertController{
		alertService: service.NewAlertService(db, prometheusAddr),
	}
}

// ListRules 获取告警规则列表
func (c *AlertController) ListRules(ctx *gin.Context) {
	var req dto.AlertRuleListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	rules, total, err := c.alertService.ListRules(req.Page, req.PageSize, req.Keyword)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取告警规则列表失败", err))
		return
	}

	items := make([]*dto.AlertRuleResponse, len(rules))
	for i, rule := range rules {
		items[i] = c.toAlertRuleResponse(rule)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// GetRule 获取告警规则详情
func (c *AlertController) GetRule(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	rule, err := c.alertService.GetRule(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "告警规则不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toAlertRuleResponse(rule)))
}

// CreateRule 创建告警规则
func (c *AlertController) CreateRule(ctx *gin.Context) {
	var req dto.AlertRuleCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 解析 duration 字符串为秒数
	duration := 300 // 默认 5 分钟
	if req.Duration != "" {
		// 简单解析，假设格式为 "30s", "5m", "1h" 等
		d, err := time.ParseDuration(req.Duration)
		if err == nil {
			duration = int(d.Seconds())
		}
	}

	// 转换 channel codes 为 IDs
	channelIDs := make([]uint, 0)
	for _, code := range req.NotificationChannels {
		// TODO: 根据 code 查找 channel ID
		// 暂时跳过
		_ = code
	}

	rule, err := c.alertService.CreateRule(
		req.Name,
		req.Name, // display name 默认与 name 相同
		"system", // category 默认为 system
		req.Metric,
		duration,
		req.Threshold,
		req.Operator,
		"warning", // severity 默认为 warning
		channelIDs,
		req.Description,
	)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toAlertRuleResponse(rule)))
}

// UpdateRule 更新告警规则
func (c *AlertController) UpdateRule(ctx *gin.Context) {
	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var req dto.AlertRuleUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 解析 duration
	duration := 0
	if req.Duration != "" {
		d, err := time.ParseDuration(req.Duration)
		if err == nil {
			duration = int(d.Seconds())
		}
	}

	if err := c.alertService.UpdateRule(
		uriReq.ID,
		req.Name,
		req.Description,
		req.Metric,
		req.Operator,
		"warning", // severity
		duration,
		req.Threshold,
		nil, // channel IDs
	); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "更新失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "更新成功"}))
}

// DeleteRule 删除告警规则
func (c *AlertController) DeleteRule(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.alertService.DeleteRule(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "删除失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// EnableRule 启用告警规则
func (c *AlertController) EnableRule(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.alertService.EnableRule(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "启用失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "启用成功"}))
}

// DisableRule 禁用告警规则
func (c *AlertController) DisableRule(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.alertService.DisableRule(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "禁用失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "禁用成功"}))
}

// ListHistory 获取告警历史
func (c *AlertController) ListHistory(ctx *gin.Context) {
	var req dto.AlertHistoryListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	history, total, err := c.alertService.ListHistory(req.Page, req.PageSize, req.Status)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取告警历史失败", err))
		return
	}

	items := make([]*dto.AlertHistoryResponse, len(history))
	for i, h := range history {
		items[i] = c.toAlertHistoryResponse(h)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// ResolveAlert 解决告警
func (c *AlertController) ResolveAlert(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.alertService.ResolveAlert(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "解决失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "解决成功"}))
}

// CheckAlerts 手动检查告警
func (c *AlertController) CheckAlerts(ctx *gin.Context) {
	if err := c.alertService.CheckAlerts(); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "检查告警失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "检查完成"}))
}

// GetPrometheusAlerts 获取 Prometheus 告警
func (c *AlertController) GetPrometheusAlerts(ctx *gin.Context) {
	alerts, err := c.alertService.GetPrometheusAlerts()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取告警失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(alerts))
}

// GetPrometheusTargets 获取 Prometheus Targets
func (c *AlertController) GetPrometheusTargets(ctx *gin.Context) {
	targets, err := c.alertService.GetPrometheusTargets()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取 Targets 失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(targets))
}

// toAlertRuleResponse 转换为告警规则响应格式
func (c *AlertController) toAlertRuleResponse(rule *models.AlertRule) *dto.AlertRuleResponse {
	// 解析 ChannelIDs JSON
	var channels []string
	if rule.ChannelIDs != nil {
		var channelIDs []uint
		json.Unmarshal(rule.ChannelIDs, &channelIDs)
		// TODO: 将 ID 转换为 code
		for _, id := range channelIDs {
			channels = append(channels, fmt.Sprintf("channel-%d", id))
		}
	}

	resp := &dto.AlertRuleResponse{
		ID:                   rule.ID,
		Name:                 rule.Name,
		Metric:               rule.PromQL,
		Threshold:            rule.Threshold,
		Operator:             rule.Operator,
		Duration:             fmt.Sprintf("%ds", rule.Duration),
		NotificationChannels: channels,
		Status:               rule.Status,
		Description:          rule.Description,
		CreatedAt:            rule.CreatedAt.Format(time.RFC3339),
		UpdatedAt:            rule.UpdatedAt.Format(time.RFC3339),
	}

	return resp
}

// toAlertHistoryResponse 转换为告警历史响应格式
func (c *AlertController) toAlertHistoryResponse(history *models.AlertHistory) *dto.AlertHistoryResponse {
	resp := &dto.AlertHistoryResponse{
		ID:        history.ID,
		RuleID:    history.RuleID,
		RuleName:  history.RuleName,
		Status:    history.Status,
		Summary:   history.RuleName,
		Message:   history.Message,
		Severity:  history.Severity,
		CreatedAt: history.CreatedAt.Format(time.RFC3339),
	}

	if history.ResolvedAt != nil {
		resp.ResolvedAt = history.ResolvedAt.Format(time.RFC3339)
	}

	return resp
}
