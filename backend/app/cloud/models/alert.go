package models

import (
	"encoding/json"
	"time"
)

// AlertRule represents an alert rule
type AlertRule struct {
	BaseModel
	Name        string          `gorm:"size:128;not null;uniqueIndex" json:"name"`
	DisplayName string          `gorm:"size:128;not null" json:"display_name"`
	Description string          `gorm:"size:512" json:"description"`
	Category    string          `gorm:"size:64" json:"category"` // vm, job, node, system

	// Rule configuration
	PromQL      string          `gorm:"size:512;not null" json:"promql"`
	Duration    int             `gorm:"not null;default:300" json:"duration"` // seconds
	Threshold   float64         `gorm:"not null" json:"threshold"`
	Operator    string          `gorm:"size:10;not null;default:>" json:"operator"` // >, >=, <, <=, ==, !=
	Severity    string          `gorm:"size:20;not null;default:warning" json:"severity"` // critical, warning, info

	// Notification
	ChannelIDs  json.RawMessage `gorm:"type:json" json:"channel_ids"` // Array of channel IDs
	EscalationID *uint          `gorm:"index" json:"escalation_id,omitempty"` // Escalation rule ID
	EscalationDelay int         `gorm:"default:0" json:"escalation_delay"` // seconds before escalation

	// Status
	Status      string          `gorm:"size:20;not null;default:enabled" json:"status"`
	Enabled     bool            `gorm:"not null;default:true" json:"enabled"`

	// Metadata
	Labels      json.RawMessage `gorm:"type:json" json:"labels,omitempty"`
	Annotations json.RawMessage `gorm:"type:json" json:"annotations,omitempty"`

	// Stats
	TriggerCount int            `gorm:"default:0" json:"trigger_count"`
	LastTrigger  *time.Time     `json:"last_trigger,omitempty"`
}

const (
	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"

	AlertStatusEnabled  = "enabled"
	AlertStatusDisabled = "disabled"

	OperatorEqual      = "=="
	OperatorNotEqual   = "!="
	OperatorGreater    = ">"
	OperatorGreaterEq  = ">="
	OperatorLess       = "<"
	OperatorLessEq     = "<="
)

// TableName specifies the table name for AlertRule
func (AlertRule) TableName() string {
	return "cloud_alert_rules"
}

// AlertHistory represents an alert history record
type AlertHistory struct {
	BaseModel
	RuleID      uint       `gorm:"not null;index" json:"rule_id"`
	Rule        *AlertRule `gorm:"foreignKey:RuleID" json:"rule,omitempty"`
	RuleName    string     `gorm:"size:128;not null;index" json:"rule_name"`
	Severity    string     `gorm:"size:20;not null;index" json:"severity"`
	Status      string     `gorm:"size:20;not null;index" json:"status"` // firing, resolved, silenced

	// Alert details
	Message     string     `gorm:"type:text" json:"message"`
	Labels      json.RawMessage `gorm:"type:json" json:"labels,omitempty"`
	Annotations json.RawMessage `gorm:"type:json" json:"annotations,omitempty"`
	Value       float64    `json:"value"`

	// Notification
	NotifiedChannels json.RawMessage `gorm:"type:json" json:"notified_channels,omitempty"`
	NotifiedAt      *time.Time       `json:"notified_at,omitempty"`

	// Silencing
	SilencedUntil *time.Time `json:"silenced_until,omitempty"`
	SilencedBy    uint       `json:"silenced_by,omitempty"`

	// Recovery
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy    uint       `json:"resolved_by,omitempty"`
	RecoverySent  bool       `gorm:"default:false" json:"recovery_sent"`
}

const (
	AlertStatusFiring  = "firing"
	AlertStatusResolved = "resolved"
	AlertStatusSilenced = "silenced"
)

// TableName specifies the table name for AlertHistory
func (AlertHistory) TableName() string {
	return "cloud_alert_history"
}

// NotificationChannel represents a notification channel
type NotificationChannel struct {
	BaseModel
	Name        string          `gorm:"size:128;not null;uniqueIndex" json:"name"`
	Type        string          `gorm:"size:20;not null" json:"type"` // email, dingtalk, wechat, webhook
	Enabled     bool            `gorm:"not null;default:true" json:"enabled"`

	// Channel configuration (JSON for flexibility)
	Config      json.RawMessage `gorm:"type:json;not null" json:"config"`

	// Description
	Description string          `gorm:"size:512" json:"description"`

	// Status
	Status      string          `gorm:"size:20;not null;default:active" json:"status"`
	LastTestAt  *time.Time      `json:"last_test_at,omitempty"`
	LastError   string          `gorm:"type:text" json:"last_error,omitempty"`
}

const (
	ChannelTypeEmail    = "email"
	ChannelTypeDingTalk = "dingtalk"
	ChannelTypeWeChat   = "wechat"
	ChannelTypeWebhook  = "webhook"

	ChannelStatusActive    = "active"
	ChannelStatusInactive  = "inactive"
	ChannelStatusError     = "error"
)

// TableName specifies the table name for NotificationChannel
func (NotificationChannel) TableName() string {
	return "cloud_notification_channels"
}

// EmailConfig represents email configuration
type EmailConfig struct {
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	From     string   `json:"from"`
	To       []string `json:"to"`
}

// DingTalkConfig represents DingTalk configuration
type DingTalkConfig struct {
	Webhook string   `json:"webhook"`
	Secret  string   `json:"secret"`
	Mobiles []string `json:"mobiles,omitempty"`
}

// WeChatConfig represents WeChat Work configuration
type WeChatConfig struct {
	Webhook string   `json:"webhook"`
	MentionedList []string `json:"mentioned_list,omitempty"`
}

// WebhookConfig represents generic webhook configuration
type WebhookConfig struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
}
