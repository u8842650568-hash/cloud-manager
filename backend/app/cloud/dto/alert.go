package dto

// AlertRuleListRequest 告警规则列表请求
type AlertRuleListRequest struct {
	Page      int    `form:"page,default=1"`
	PageSize  int    `form:"pageSize,default=10"`
	ProjectID uint   `form:"project_id"`
	Keyword   string `form:"keyword"`
}

// AlertRuleCreateRequest 创建告警规则请求
type AlertRuleCreateRequest struct {
	Name                 string   `json:"name" binding:"required,min=2,max=128"`
	Metric               string   `json:"metric" binding:"required"`
	Threshold            float64  `json:"threshold" binding:"required"`
	Operator             string   `json:"operator" binding:"required,oneof=> < >= <= == !="`
	Duration             string   `json:"duration" binding:"required"`
	ProjectID            uint     `json:"project_id" binding:"required"`
	NotificationChannels []string `json:"notification_channels"`
	Description          string   `json:"description,max=500"`
}

// AlertRuleUpdateRequest 更新告警规则请求
type AlertRuleUpdateRequest struct {
	Name                 string   `json:"name" binding:"min=2,max=128"`
	Metric               string   `json:"metric"`
	Threshold            float64  `json:"threshold"`
	Operator             string   `json:"operator" binding:"oneof=> < >= <= == !="`
	Duration             string   `json:"duration"`
	NotificationChannels []string `json:"notification_channels"`
	Description          string   `json:"description,max=500"`
}

// AlertRuleResponse 告警规则响应
type AlertRuleResponse struct {
	ID                   uint   `json:"id"`
	Name                 string `json:"name"`
	Metric               string `json:"metric"`
	Threshold            float64 `json:"threshold"`
	Operator             string `json:"operator"`
	Duration             string `json:"duration"`
	ProjectID            uint   `json:"project_id"`
	ProjectName          string `json:"project_name,omitempty"`
	CreatorID            uint   `json:"creator_id"`
	CreatorName          string `json:"creator_name,omitempty"`
	NotificationChannels []string `json:"notification_channels"`
	Status               string `json:"status"`
	Description          string `json:"description"`
	CreatedAt            string `json:"created_at"`
	UpdatedAt            string `json:"updated_at"`
}

// AlertHistoryListRequest 告警历史列表请求
type AlertHistoryListRequest struct {
	Page      int    `form:"page,default=1"`
	PageSize  int    `form:"pageSize,default=10"`
	ProjectID uint   `form:"project_id"`
	Status    string `form:"status"`
}

// AlertHistoryResponse 告警历史响应
type AlertHistoryResponse struct {
	ID         uint   `json:"id"`
	RuleID     uint   `json:"rule_id"`
	RuleName   string `json:"rule_name,omitempty"`
	ProjectID  uint   `json:"project_id"`
	ProjectName string `json:"project_name,omitempty"`
	Status     string `json:"status"`
	Summary    string `json:"summary"`
	Message    string `json:"message"`
	Severity   string `json:"severity"`
	CreatedAt  string `json:"created_at"`
	ResolvedAt string `json:"resolved_at,omitempty"`
}

// NotificationChannelListRequest 通知通道列表请求
type NotificationChannelListRequest struct {
	Page   int    `form:"page,default=1"`
	Status string `form:"status"`
	Type  string `form:"type"`
}

// NotificationChannelCreateRequest 创建通知通道请求
type NotificationChannelCreateRequest struct {
	Name        string                 `json:"name" binding:"required,min=2,max=64"`
	Type        string                 `json:"type" binding:"required,oneof=email dingtalk wechat webhook"`
	Code        string                 `json:"code" binding:"required,min=2,max=64"`
	Config      map[string]interface{} `json:"config" binding:"required"`
	Description string                 `json:"description,max=500"`
}

// NotificationChannelUpdateRequest 更新通知通道请求
type NotificationChannelUpdateRequest struct {
	Name        string                 `json:"name" binding:"min=2,max=64"`
	Config      map[string]interface{} `json:"config"`
	Description string                 `json:"description,max=500"`
}

// NotificationChannelResponse 通知通道响应
type NotificationChannelResponse struct {
	ID          uint                   `json:"id"`
	Name        string                 `json:"name"`
	Type        string                 `json:"type"`
	Code        string                 `json:"code"`
	Config      map[string]interface{} `json:"config"`
	Description string                 `json:"description"`
	Status      string                 `json:"status"`
	CreatedAt   string                 `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// PrometheusQueryRequest Prometheus 查询请求
type PrometheusQueryRequest struct {
	Query string `form:"query" binding:"required"`
	Time  string `form:"time"` // Unix timestamp
}

// PrometheusRangeQueryRequest Prometheus 范围查询请求
type PrometheusRangeQueryRequest struct {
	Query string `form:"query" binding:"required"`
	Start string `form:"start" binding:"required"` // Unix timestamp
	End   string `form:"end" binding:"required"`   // Unix timestamp
	Step  string `form:"step" binding:"required"`  // Duration (e.g., "15s")
}
