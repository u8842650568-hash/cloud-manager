package service

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/models"

	"gorm.io/gorm"
)

// AlertService 告警服务
type AlertService struct {
	db                *gorm.DB
	prometheusService *PrometheusService
}

// NewAlertService 创建告警服务
func NewAlertService(db *gorm.DB, prometheusAddr string) *AlertService {
	var prometheusService *PrometheusService
	if prometheusAddr != "" {
		prometheusService = NewPrometheusService(prometheusAddr)
	}

	return &AlertService{
		db:                db,
		prometheusService: prometheusService,
	}
}

// ListRules 获取告警规则列表
func (s *AlertService) ListRules(page, pageSize int, keyword string) ([]*models.AlertRule, int64, error) {
	var rules []*models.AlertRule
	var total int64

	query := s.db.Model(&models.AlertRule{})

	if keyword != "" {
		query = query.Where("name LIKE ? OR display_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Order("created_at DESC").
		Offset(offset).Limit(pageSize).Find(&rules).Error; err != nil {
		return nil, 0, err
	}

	return rules, total, nil
}

// GetRule 获取告警规则详情
func (s *AlertService) GetRule(id uint) (*models.AlertRule, error) {
	var rule models.AlertRule
	if err := s.db.First(&rule, id).Error; err != nil {
		return nil, err
	}
	return &rule, nil
}

// CreateRule 创建告警规则
func (s *AlertService) CreateRule(name, displayName, category, promQL string, duration int,
	threshold float64, operator, severity string, channelIDs []uint, description string) (*models.AlertRule, error) {

	// 验证操作符
	validOperators := []string{models.OperatorEqual, models.OperatorNotEqual,
		models.OperatorGreater, models.OperatorGreaterEq,
		models.OperatorLess, models.OperatorLessEq}
	opValid := false
	for _, op := range validOperators {
		if operator == op {
			opValid = true
			break
		}
	}
	if !opValid {
		return nil, errors.New("无效的操作符")
	}

	// 序列化 ChannelIDs
	channelIDsJSON, _ := json.Marshal(channelIDs)

	rule := &models.AlertRule{
		Name:        name,
		DisplayName: displayName,
		Description: description,
		Category:    category,
		PromQL:      promQL,
		Duration:    duration,
		Threshold:   threshold,
		Operator:    operator,
		Severity:    severity,
		ChannelIDs:  channelIDsJSON,
		Status:      models.AlertStatusEnabled,
		Enabled:     true,
	}

	if err := s.db.Create(rule).Error; err != nil {
		return nil, err
	}

	return rule, nil
}

// UpdateRule 更新告警规则
func (s *AlertService) UpdateRule(id uint, displayName, description, promQL, operator, severity string,
	duration int, threshold float64, channelIDs []uint) error {

	updates := make(map[string]interface{})

	if displayName != "" {
		updates["display_name"] = displayName
	}
	if description != "" {
		updates["description"] = description
	}
	if promQL != "" {
		updates["promql"] = promQL
	}
	if operator != "" {
		updates["operator"] = operator
	}
	if severity != "" {
		updates["severity"] = severity
	}
	if duration > 0 {
		updates["duration"] = duration
	}
	if threshold > 0 {
		updates["threshold"] = threshold
	}
	if channelIDs != nil {
		channelIDsJSON, _ := json.Marshal(channelIDs)
		updates["channel_ids"] = channelIDsJSON
	}

	return s.db.Model(&models.AlertRule{}).Where("id = ?", id).Updates(updates).Error
}

// DeleteRule 删除告警规则
func (s *AlertService) DeleteRule(id uint) error {
	return s.db.Delete(&models.AlertRule{}, id).Error
}

// EnableRule 启用告警规则
func (s *AlertService) EnableRule(id uint) error {
	return s.db.Model(&models.AlertRule{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":  models.AlertStatusEnabled,
			"enabled": true,
		}).Error
}

// DisableRule 禁用告警规则
func (s *AlertService) DisableRule(id uint) error {
	return s.db.Model(&models.AlertRule{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":  models.AlertStatusDisabled,
			"enabled": false,
		}).Error
}

// CheckAlerts 检查告警
func (s *AlertService) CheckAlerts() error {
	var rules []*models.AlertRule
	if err := s.db.Where("enabled = ?", true).Find(&rules).Error; err != nil {
		return err
	}

	for _, rule := range rules {
		s.checkRule(rule)
	}

	return nil
}

// checkRule 检查单个告警规则
func (s *AlertService) checkRule(rule *models.AlertRule) {
	if s.prometheusService == nil {
		return
	}

	// 使用规则的 PromQL 查询 Prometheus
	metrics, err := s.prometheusService.QueryMetrics(rule.PromQL)
	if err != nil {
		fmt.Printf("Failed to query metric %s: %v\n", rule.PromQL, err)
		return
	}

	// 检查是否有触发告警的值
	for _, value := range metrics {
		// 根据操作符检查阈值
		shouldAlert := false
		switch rule.Operator {
		case models.OperatorGreater:
			shouldAlert = value > rule.Threshold
		case models.OperatorGreaterEq:
			shouldAlert = value >= rule.Threshold
		case models.OperatorLess:
			shouldAlert = value < rule.Threshold
		case models.OperatorLessEq:
			shouldAlert = value <= rule.Threshold
		case models.OperatorEqual:
			shouldAlert = value == rule.Threshold
		case models.OperatorNotEqual:
			shouldAlert = value != rule.Threshold
		}

		if shouldAlert {
			s.createAlertHistory(rule, fmt.Sprintf("阈值告警: 当前值 %.2f, 阈值 %.2f", value, rule.Threshold))
		}
	}
}

// createAlertHistory 创建告警历史
func (s *AlertService) createAlertHistory(rule *models.AlertRule, message string) error {
	// 检查是否有重复告警（在静默期内）
	var recentAlert models.AlertHistory
	silenceTime := time.Now().Add(-30 * time.Minute)
	s.db.Where("rule_name = ? AND created_at > ?", rule.Name, silenceTime).
		Order("created_at DESC").First(&recentAlert)

	if recentAlert.ID > 0 && recentAlert.Status == models.AlertStatusFiring {
		// 在静默期内且有未解决的告警，不重复告警
		return nil
	}

	now := time.Now()
	history := &models.AlertHistory{
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Status:    models.AlertStatusFiring,
		Message:   message,
		Severity:  rule.Severity,
		Value:     rule.Threshold,
	}

	// 解析 ChannelIDs
	var channelIDs []uint
	if rule.ChannelIDs != nil {
		json.Unmarshal(rule.ChannelIDs, &channelIDs)
	}
	notifiedChannelsJSON, _ := json.Marshal(channelIDs)
	history.NotifiedChannels = notifiedChannelsJSON

	if err := s.db.Create(history).Error; err != nil {
		return err
	}

	// 更新规则的触发统计
	s.db.Model(rule).Updates(map[string]interface{}{
		"trigger_count": rule.TriggerCount + 1,
		"last_trigger":  &now,
	})

	// 发送通知
	s.sendNotifications(history, channelIDs)

	return nil
}

// ListHistory 获取告警历史
func (s *AlertService) ListHistory(page, pageSize int, status string) ([]*models.AlertHistory, int64, error) {
	var history []*models.AlertHistory
	var total int64

	query := s.db.Model(&models.AlertHistory{})

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Rule").
		Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&history).Error; err != nil {
		return nil, 0, err
	}

	return history, total, nil
}

// ResolveAlert 解决告警
func (s *AlertService) ResolveAlert(id uint) error {
	now := time.Now()
	return s.db.Model(&models.AlertHistory{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":      models.AlertStatusResolved,
			"resolved_at": &now,
		}).Error
}

// GetPrometheusAlerts 获取 Prometheus 当前告警
func (s *AlertService) GetPrometheusAlerts() ([]map[string]interface{}, error) {
	if s.prometheusService == nil {
		return nil, errors.New("Prometheus service not available")
	}

	return s.prometheusService.GetAlerts()
}

// GetPrometheusTargets 获取 Prometheus Targets
func (s *AlertService) GetPrometheusTargets() ([]map[string]interface{}, error) {
	if s.prometheusService == nil {
		return nil, errors.New("Prometheus service not available")
	}

	return s.prometheusService.GetTargets()
}

// sendNotifications 发送通知
func (s *AlertService) sendNotifications(alert *models.AlertHistory, channelIDs []uint) {
	for _, channelID := range channelIDs {
		var config models.NotificationChannel
		if err := s.db.First(&config, channelID).Error; err != nil {
			continue
		}

		// 根据类型发送通知
		switch config.Type {
		case models.ChannelTypeEmail:
			s.sendEmail(alert, config)
		case models.ChannelTypeDingTalk:
			s.sendDingTalk(alert, config)
		case models.ChannelTypeWeChat:
			s.sendWeChat(alert, config)
		case models.ChannelTypeWebhook:
			s.sendWebhook(alert, config)
		}
	}
}

// sendEmail 发送邮件通知
func (s *AlertService) sendEmail(alert *models.AlertHistory, config models.NotificationChannel) {
	// TODO: 实现邮件发送
	fmt.Printf("Sending email alert: %s\n", alert.RuleName)
}

// sendDingTalk 发送钉钉通知
func (s *AlertService) sendDingTalk(alert *models.AlertHistory, config models.NotificationChannel) {
	var cfg map[string]interface{}
	if err := json.Unmarshal(config.Config, &cfg); err != nil {
		return
	}

	webhook, ok := cfg["webhook"].(string)
	if !ok || webhook == "" {
		return
	}

	message := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]interface{}{
			"content": fmt.Sprintf("【告警】%s\n%s\n严重程度: %s\n时间: %s",
				alert.RuleName, alert.Message, alert.Severity,
				alert.CreatedAt.Format("2006-01-02 15:04:05")),
		},
	}

	// 如果有签名，添加签名
	if secret, ok := cfg["secret"].(string); ok && secret != "" {
		timestamp := time.Now().UnixMilli()
		stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
		h := hmac.New(sha256.New, []byte(secret))
		h.Write([]byte(stringToSign))
		sign := hex.EncodeToString(h.Sum(nil))

		message["sign"] = sign
		message["timestamp"] = timestamp
	}

	data, _ := json.Marshal(message)
	http.Post(webhook, "application/json", bytes.NewBuffer(data))
}

// sendWeChat 发送企业微信通知
func (s *AlertService) sendWeChat(alert *models.AlertHistory, config models.NotificationChannel) {
	var cfg map[string]interface{}
	if err := json.Unmarshal(config.Config, &cfg); err != nil {
		return
	}

	webhook, ok := cfg["webhook"].(string)
	if !ok || webhook == "" {
		return
	}

	message := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]interface{}{
			"content": fmt.Sprintf("【告警】%s\n%s\n严重程度: %s\n时间: %s",
				alert.RuleName, alert.Message, alert.Severity,
				alert.CreatedAt.Format("2006-01-02 15:04:05")),
		},
	}

	data, _ := json.Marshal(message)
	http.Post(webhook, "application/json", bytes.NewBuffer(data))
}

// sendWebhook 发送 Webhook 通知
func (s *AlertService) sendWebhook(alert *models.AlertHistory, config models.NotificationChannel) {
	var cfg map[string]interface{}
	if err := json.Unmarshal(config.Config, &cfg); err != nil {
		return
	}

	webhook, ok := cfg["webhook"].(string)
	if !ok || webhook == "" {
		return
	}

	payload := map[string]interface{}{
		"alert_id":   alert.ID,
		"rule_name":  alert.RuleName,
		"message":    alert.Message,
		"status":     alert.Status,
		"severity":   alert.Severity,
		"value":      alert.Value,
		"timestamp":  alert.CreatedAt.Format(time.RFC3339),
	}

	data, _ := json.Marshal(payload)
	http.Post(webhook, "application/json", bytes.NewBuffer(data))
}
