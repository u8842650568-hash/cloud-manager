package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the application configuration
type Config struct {
	Server      ServerConfig      `yaml:"server"`
	Database    DatabaseConfig    `yaml:"database"`
	Redis       RedisConfig       `yaml:"redis"`
	Nomad       NomadConfig       `yaml:"nomad"`
	Consul      ConsulConfig      `yaml:"consul"`
	Prometheus  PrometheusConfig  `yaml:"prometheus"`
	Libvirt     LibvirtConfig     `yaml:"libvirt"`
	VM          VMConfig          `yaml:"vm"`
	Cron        CronConfig        `yaml:"cron"`
	JWT         JWTConfig         `yaml:"jwt"`
	WebSocket   WebSocketConfig   `yaml:"websocket"`
	Notification NotificationConfig `yaml:"notification"`
	Agent       AgentConfig      `yaml:"agent"`
	Ceph        CephConfig       `yaml:"ceph"`
}

type ServerConfig struct {
	Port int    `yaml:"port"`
	Mode string `yaml:"mode"`
}

type DatabaseConfig struct {
	Driver        string `yaml:"driver"`
	Host          string `yaml:"host"`
	Port          int    `yaml:"port"`
	Username      string `yaml:"username"`
	Password      string `yaml:"password"`
	Database      string `yaml:"database"`
	Charset       string `yaml:"charset"`
	MaxIdleConns  int    `yaml:"max_idle_conns"`
	MaxOpenConns  int    `yaml:"max_open_conns"`
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=Local",
		d.Username, d.Password, d.Host, d.Port, d.Database, d.Charset)
}

type RedisConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

func (r RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

type NomadConfig struct {
	Addr      string `yaml:"addr"`
	Region    string `yaml:"region"`
	Namespace string `yaml:"namespace"`
	Token     string `yaml:"token"`
}

type ConsulConfig struct {
	Addr    string `yaml:"addr"`
	Token   string `yaml:"token"`
	Scheme  string `yaml:"scheme"`
}

type PrometheusConfig struct {
	Addr string `yaml:"addr"`
}

type LibvirtConfig struct {
	Connection string `yaml:"connection"`
	VirshPath  string `yaml:"virsh_path"`
	VNCHost    string `yaml:"vnc_host"`
	NodeName   string `yaml:"node_name"`
}

type VMConfig struct {
	DefaultBridge    string `yaml:"default_bridge"`
	DefaultNetworkType string `yaml:"default_network_type"`
	IPRangeStart     string `yaml:"ip_range_start"`
	IPRangeEnd       string `yaml:"ip_range_end"`
	ExternalPortRange string `yaml:"external_port_range"`
	CoolingPeriodHours int   `yaml:"cooling_period_hours"`
}

type CronConfig struct {
	VMCleanup  string `yaml:"vm_cleanup"`
	AlertCheck string `yaml:"alert_check"`
}

type JWTConfig struct {
	Secret      string        `yaml:"secret"`
	ExpireHours time.Duration `yaml:"expire_hours"`
}

func (j JWTConfig) ExpireDuration() time.Duration {
	return j.ExpireHours * time.Hour
}

type WebSocketConfig struct {
	ReadTimeout  int `yaml:"read_timeout"`
	WriteTimeout int `yaml:"write_timeout"`
	PingPeriod   int `yaml:"ping_period"`
	PongTimeout  int `yaml:"pong_timeout"`
}

type NotificationConfig struct {
	SilenceMinutes  int  `yaml:"silence_minutes"`
	EnableRecovery  bool `yaml:"enable_recovery"`
}

type AgentConfig struct {
	CACert    string            `yaml:"ca_cert"`
	CertFile  string            `yaml:"cert_file"`
	KeyFile   string            `yaml:"key_file"`
	Nodes     map[string]string `yaml:"nodes"`      // node_name -> agent_url
	Timeout   int               `yaml:"timeout"`    // seconds
	SyncToken string            `yaml:"sync_token"` // token for agent sync authentication
}

type CephConfig struct {
	MonHost      string `yaml:"mon_host"`       // e.g. "10.0.0.11,10.0.0.12,10.0.0.13"
	PoolName     string `yaml:"pool_name"`      // e.g. "rbdpool"
	UserID       string `yaml:"user_id"`        // e.g. "admin"
	Keyring      string `yaml:"keyring"`        // path to keyring file or key value
	SecretUUID   string `yaml:"secret_uuid"`    // libvirt secret UUID for RBD auth
	BaseImageDir string `yaml:"base_image_dir"` // RBD directory for base images, e.g. "base-images"
}

// C holds the global configuration
var C *Config

// Load loads configuration from file
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Set default values
	if cfg.VM.CoolingPeriodHours == 0 {
		cfg.VM.CoolingPeriodHours = 3
	}

	return cfg, nil
}

// MustLoad loads configuration or panics
func MustLoad(path string) {
	cfg, err := Load(path)
	if err != nil {
		panic(err)
	}
	C = cfg
}
