package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"gopkg.in/yaml.v3"
)

type Config struct {
	NodeName   string         `yaml:"node_name"`
	Port       int            `yaml:"port"`
	LibvirtURI string         `yaml:"libvirt_uri"`
	TLS        TLSConfig      `yaml:"tls"`
	Backend    BackendConfig  `yaml:"backend"`
	Sync       SyncConfig     `yaml:"sync"`
	Election   ElectionConfig `yaml:"election"`
}

type TLSConfig struct {
	CACert   string `yaml:"ca_cert"`
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

type BackendConfig struct {
	URL       string `yaml:"url"`
	SyncToken string `yaml:"sync_token"`
	CACert    string `yaml:"ca_cert,omitempty"`
	CertFile  string `yaml:"cert_file,omitempty"`
	KeyFile   string `yaml:"key_file,omitempty"`
}

type SyncConfig struct {
	Interval int `yaml:"interval"` // seconds
}

type ElectionConfig struct {
	Enabled    bool   `yaml:"enabled"`
	ConsulAddr string `yaml:"consul_addr"`
	LockKey    string `yaml:"lock_key"`
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}
	cfg := &Config{
		Port:       9190,
		LibvirtURI: "qemu:///system",
		Sync:       SyncConfig{Interval: 5},
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	// Override with env vars
	if v := os.Getenv("AGENT_NODE_NAME"); v != "" {
		cfg.NodeName = v
	}
	if v := os.Getenv("AGENT_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &cfg.Port)
	}
	if v := os.Getenv("LIBVIRT_DEFAULT_URI"); v != "" {
		cfg.LibvirtURI = v
	}
	if cfg.NodeName == "" {
		hostname, _ := os.Hostname()
		cfg.NodeName = hostname
	}
	return cfg, nil
}

func main() {
	// Force English locale for virsh output parsing
	os.Setenv("LANG", "C")
	os.Setenv("LC_ALL", "C")

	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config.yml"
	}

	cfg, err := loadConfig(configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	libvirtSvc, err := NewLibvirtService(cfg.LibvirtURI)
	if err != nil {
		log.Fatalf("Failed to initialize libvirt: %v", err)
	}

	// Context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start election service
	election := NewElectionService(cfg)
	go election.Run(ctx.Done())

	// Start clock sync
	clock := NewClockService(cfg)
	go clock.Run(ctx.Done())

	// Start sync service (only leader syncs)
	syncSvc := NewSyncService(cfg, libvirtSvc, clock, election)
	go syncSvc.Run(ctx.Done())

	// HTTP handler
	handler := &Handler{
		config:  cfg,
		libvirt: libvirtSvc,
	}

	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("/health", handler.Health)

	// VM operations
	mux.HandleFunc("/vm/define", handler.VMDefine)
	mux.HandleFunc("/vm/start", handler.VMStart)
	mux.HandleFunc("/vm/stop", handler.VMStop)
	mux.HandleFunc("/vm/force-stop", handler.VMForceStop)
	mux.HandleFunc("/vm/restart", handler.VMRestart)
	mux.HandleFunc("/vm/undefine", handler.VMUndefine)
	mux.HandleFunc("/vm/delete-disk", handler.VMDeleteDisk)
	mux.HandleFunc("/vm/list", handler.VMList)
	mux.HandleFunc("/vm/info", handler.VMInfo)
	mux.HandleFunc("/vm/vnc", handler.VNCAddress)
	mux.HandleFunc("/vm/ip", handler.VMIPAddress)
	mux.HandleFunc("/vm/vnc/enable", handler.VNCEnable)
	mux.HandleFunc("/vm/vnc/check", handler.VNCCheck)

	// VNC WebSocket proxy
	mux.HandleFunc("/vm/vnc/stream", handler.VNCStream)

	// Snapshot operations
	mux.HandleFunc("/vm/snapshot/create", handler.SnapshotCreate)
	mux.HandleFunc("/vm/snapshot/list", handler.SnapshotList)
	mux.HandleFunc("/vm/snapshot/delete", handler.SnapshotDelete)
	mux.HandleFunc("/vm/snapshot/revert", handler.SnapshotRevert)

	// RBD snapshot operations
	mux.HandleFunc("/vm/rbd-snapshot/create", handler.RBDSnapCreate)
	mux.HandleFunc("/vm/rbd-snapshot/delete", handler.RBDSnapDelete)
	mux.HandleFunc("/vm/rbd-snapshot/rollback", handler.RBDSnapRollback)

	// VM suspend/resume
	mux.HandleFunc("/vm/suspend", handler.VMSuspend)
	mux.HandleFunc("/vm/resume", handler.VMResume)

	// Local snapshot → Ceph backup
	mux.HandleFunc("/vm/local-snapshot/create", handler.LocalSnapCreate)
	mux.HandleFunc("/vm/local-snapshot/delete", handler.LocalSnapDelete)
	mux.HandleFunc("/vm/local-snapshot/rollback", handler.LocalSnapRollback)

	// Guest agent command execution
	mux.HandleFunc("/vm/guest-exec", handler.GuestExec)

	// Disk operations
	mux.HandleFunc("/disk/create", handler.DiskCreate)
	mux.HandleFunc("/disk/delete", handler.DiskDelete)
	mux.HandleFunc("/disk/info", handler.DiskInfo)
	mux.HandleFunc("/disk/rbd-delete", handler.RBDDiskDelete)
		mux.HandleFunc("/disk/rbd-create", handler.DiskRBDCreate)
		mux.HandleFunc("/disk/hotattach", handler.DiskHotAttach)
		mux.HandleFunc("/disk/hotdetach", handler.DiskHotDetach)
		mux.HandleFunc("/disk/resize", handler.DiskResize)

	// Cloud-init
	mux.HandleFunc("/cloud-init/generate", handler.CloudInitGenerate)

	// Images
	mux.HandleFunc("/images/list", handler.ImagesList)

	// Image operations (heavy host-level operations for VM->image conversion)
	mux.HandleFunc("/image/flatten-rbd", handler.ImageFlattenRBD)
	mux.HandleFunc("/image/export-rbd", handler.ImageExportRBD)
	mux.HandleFunc("/image/flatten-local", handler.ImageFlattenLocal)
	mux.HandleFunc("/image/clean-personalization", handler.ImageCleanPersonalization)
	mux.HandleFunc("/image/import-rbd", handler.ImageImportRBD)
	mux.HandleFunc("/image/distribute", handler.ImageDistribute)
	mux.HandleFunc("/image/info", handler.ImageInfo)

	// Node info
	mux.HandleFunc("/node/info", handler.NodeInfo)

		// Network management
		mux.HandleFunc("/network/list", handler.NetworkList)
		mux.HandleFunc("/network/create", handler.NetworkCreate)
		mux.HandleFunc("/network/delete", handler.NetworkDelete)
		mux.HandleFunc("/network/dhcp-host/add", handler.DHCPHostAdd)
		mux.HandleFunc("/network/dhcp-host/remove", handler.DHCPHostRemove)

		// Port forwarding (iptables DNAT)
		mux.HandleFunc("/port/forward/add", handler.PortForwardAdd)
		mux.HandleFunc("/port/forward/remove", handler.PortForwardRemove)

	// Wrap with mTLS verification
	tlsConfig, err := BuildTLSConfig(cfg.TLS)
	if err != nil {
		log.Fatalf("Failed to configure TLS: %v", err)
	}

	wrappedHandler := &mTLSMiddleware{
		config:  cfg.TLS,
		handler: mux,
	}

	server := &http.Server{
		Addr:      fmt.Sprintf(":%d", cfg.Port),
		Handler:   wrappedHandler,
		TLSConfig: tlsConfig,
	}

	// Signal handling
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		log.Println("Shutting down...")
		cancel()
		server.Close()
	}()

	log.Printf("Cloud Agent starting on :%d (node: %s)", cfg.Port, cfg.NodeName)
	log.Printf("  TLS: ca=%s cert=%s key=%s", cfg.TLS.CACert, cfg.TLS.CertFile, cfg.TLS.KeyFile)
	log.Printf("  Backend: %s", cfg.Backend.URL)
	log.Printf("  Sync interval: %ds", cfg.Sync.Interval)
	log.Printf("  Election: enabled=%v consul=%s", cfg.Election.Enabled, cfg.Election.ConsulAddr)

	if err := server.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed: %v", err)
	}
}

// mTLSMiddleware enforces client certificate on all endpoints except /health
type mTLSMiddleware struct {
	config  TLSConfig
	handler http.Handler
}

func (m *mTLSMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" {
		m.handler.ServeHTTP(w, r)
		return
	}
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, `{"error":"client certificate required"}`, http.StatusUnauthorized)
		return
	}
	m.handler.ServeHTTP(w, r)
}
