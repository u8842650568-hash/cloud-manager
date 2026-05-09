package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// SyncService periodically pushes VM state to the backend
type SyncService struct {
	cfg      *Config
	libvirt  *LibvirtService
	clock    *ClockService
	election *ElectionService
	client   *http.Client
}

// SyncPayload is the data pushed to the backend
type SyncPayload struct {
	NodeName  string         `json:"node_name"`
	Timestamp int64          `json:"timestamp"`
	VMs       []SyncVM       `json:"vms"`
	NodeStats *NodeStats     `json:"node_stats,omitempty"`
	Networks  []SyncNetwork  `json:"networks,omitempty"`
}

// SyncVM represents a single VM state for sync
type SyncVM struct {
	Name       string `json:"name"`
	UUID       string `json:"uuid"`
	Status     string `json:"status"`
	CPU        int    `json:"cpu"`
	MemoryMB   int    `json:"memory_mb"`
	DiskPath   string `json:"disk_path"`
	MACAddress string `json:"mac_address"`
	IPAddress  string `json:"ip_address"`
	VNCPort    int    `json:"vnc_port"`
}

// NodeStats represents node resource stats
type NodeStats struct {
	CPUCount       int   `json:"cpu_count"`
	MemoryTotalMB  int   `json:"memory_total_mb"`
	DiskTotalBytes int64 `json:"disk_total_bytes"`
	DiskUsedBytes  int64 `json:"disk_used_bytes"`
}

// SyncNetwork represents a libvirt network for sync
type SyncNetwork struct {
	Name       string `json:"name"`
	BridgeName string `json:"bridge_name"`
	Status     string `json:"status"`
	AutoStart  bool   `json:"auto_start"`
	Gateway    string `json:"gateway"`
	Netmask    string `json:"netmask"`
	DHCPStart  string `json:"dhcp_start"`
	DHCEnd     string `json:"dhcp_end"`
}

// NewSyncService creates a new sync service
func NewSyncService(cfg *Config, libvirt *LibvirtService, clock *ClockService, election *ElectionService) *SyncService {
	client := &http.Client{Timeout: 10 * time.Second}
	if cfg.Backend.CACert != "" || cfg.Backend.CertFile != "" {
		tlsConfig := &tls.Config{}
		if caCert, err := os.ReadFile(cfg.Backend.CACert); err == nil {
			pool := x509.NewCertPool()
			pool.AppendCertsFromPEM(caCert)
			tlsConfig.RootCAs = pool
		}
		if cfg.Backend.CertFile != "" && cfg.Backend.KeyFile != "" {
			if cert, err := tls.LoadX509KeyPair(cfg.Backend.CertFile, cfg.Backend.KeyFile); err == nil {
				tlsConfig.Certificates = []tls.Certificate{cert}
			}
		}
		client.Transport = &http.Transport{TLSClientConfig: tlsConfig}
	}
	return &SyncService{
		cfg:      cfg,
		libvirt:  libvirt,
		clock:    clock,
		election: election,
		client:   client,
	}
}

// Run starts the sync loop
func (s *SyncService) Run(done <-chan struct{}) {
	interval := time.Duration(s.cfg.Sync.Interval) * time.Second
	if interval < 1*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Initial sync
	s.syncOnce()

	for {
		select {
		case <-ticker.C:
			s.syncOnce()
		case <-done:
			return
		}
	}
}

func (s *SyncService) syncOnce() {
	vms, err := s.libvirt.ListVMs()
	if err != nil {
		log.Printf("Sync: failed to list VMs: %v", err)
		return
	}

	syncVMs := make([]SyncVM, 0, len(vms))
	for _, vm := range vms {
		svm := SyncVM{
			Name:       vm.Name,
			UUID:       vm.UUID,
			Status:     vm.Status,
			CPU:        vm.CPU,
			MemoryMB:   vm.MemoryMB,
			DiskPath:   vm.DiskPath,
			MACAddress: vm.MACAddress,
			IPAddress:  vm.IPAddress,
		}
		// Get VNC port for running VMs
		if vm.Status == "running" {
			if _, port, err := s.libvirt.GetVNCAddress(vm.Name); err == nil {
				svm.VNCPort = port
			}
		}
		syncVMs = append(syncVMs, svm)
	}

	// Get node stats
	nodeStats := s.getNodeStats()

	// Collect network info
	networks := s.collectNetworks()

	payload := SyncPayload{
		NodeName:  s.cfg.NodeName,
		Timestamp: s.clock.Now().UnixNano(),
		VMs:       syncVMs,
		NodeStats: nodeStats,
		Networks:  networks,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Sync: marshal failed: %v", err)
		return
	}

	url := s.cfg.Backend.URL + "/api/v1/agent/sync"
	req, err := http.NewRequest("POST", url, bytes.NewReader(data))
	if err != nil {
		log.Printf("Sync: create request failed: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Sync-Token", s.cfg.Backend.SyncToken)

	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("Sync: POST failed: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		var result struct {
			Synced  int `json:"synced"`
			Updated int `json:"updated"`
			Created int `json:"created"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err == nil {
			log.Printf("Sync OK: synced=%d updated=%d created=%d", result.Synced, result.Updated, result.Created)
		}
	} else {
		log.Printf("Sync failed: HTTP %d", resp.StatusCode)
	}
}

func (s *SyncService) getNodeStats() *NodeStats {
	stats := &NodeStats{}
	// CPU count
	if output, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		count := 0
		for _, line := range strings.Split(string(output), "\n") {
			if strings.HasPrefix(line, "processor") {
				count++
			}
		}
		stats.CPUCount = count
	}
	// Memory
	if output, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(output), "\n") {
			if strings.HasPrefix(line, "MemTotal:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if kb, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
						stats.MemoryTotalMB = int(kb / 1024)
					}
				}
			}
		}
	}
	// Disk (virt images dir)
	cmd := exec.Command("df", "-B1", "/opt/nomad/virt")
	if output, err := cmd.Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(output)), "\n")
		if len(lines) >= 2 {
			fields := strings.Fields(lines[1])
			if len(fields) >= 3 {
				stats.DiskTotalBytes, _ = strconv.ParseInt(fields[1], 10, 64)
				stats.DiskUsedBytes, _ = strconv.ParseInt(fields[2], 10, 64)
			}
		}
	}
	return stats
}

// collectNetworks gathers libvirt network information
func (s *SyncService) collectNetworks() []SyncNetwork {
	cmd := exec.Command("virsh", "net-list", "--all", "--name")
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	output, err := cmd.Output()
	if err != nil {
		return nil
	}

	var networks []SyncNetwork
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}

		sn := SyncNetwork{Name: name}

		// Get network info via virsh net-info
		infoCmd := exec.Command("virsh", "net-info", name)
		infoCmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
		infoOutput, err := infoCmd.Output()
		if err == nil {
			for _, infoLine := range strings.Split(string(infoOutput), "\n") {
				infoLine = strings.TrimSpace(infoLine)
				parts := strings.SplitN(infoLine, ":", 2)
				if len(parts) != 2 {
					continue
				}
				key := strings.TrimSpace(parts[0])
				val := strings.TrimSpace(parts[1])
				switch key {
				case "Bridge":
					sn.BridgeName = val
				case "Active":
					if val == "yes" {
						sn.Status = "active"
					} else {
						sn.Status = "inactive"
					}
				case "Autostart":
					sn.AutoStart = val == "yes"
				}
			}
		}

		// Get IP/DHCP from dumpxml
		xmlCmd := exec.Command("virsh", "net-dumpxml", name)
			xmlCmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
		xmlOutput, err := xmlCmd.Output()
		if err == nil {
			xmlStr := string(xmlOutput)
			// Extract gateway and netmask from <ip> element only
			// Must search within <ip> context because <mac address=...> appears first
			if ipIdx := strings.Index(xmlStr, "<ip "); ipIdx != -1 {
				ipPart := xmlStr[ipIdx:]
				if idx := strings.Index(ipPart, "address="); idx != -1 {
					sub := ipPart[idx+8:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							sn.Gateway = sub[1 : end+1]
						}
					}
				}
				if idx := strings.Index(ipPart, "netmask="); idx != -1 {
					sub := ipPart[idx+8:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							sn.Netmask = sub[1 : end+1]
						}
					}
				}
			}
			// Find DHCP range - handle both single and double quotes
			if dhcpIdx := strings.Index(xmlStr, "<range "); dhcpIdx != -1 {
				dhcpPart := xmlStr[dhcpIdx:]
				if idx := strings.Index(dhcpPart, "start="); idx != -1 {
					sub := dhcpPart[idx+6:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							sn.DHCPStart = sub[1 : end+1]
						}
					}
				}
				if idx := strings.Index(dhcpPart, "end="); idx != -1 {
					sub := dhcpPart[idx+4:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							sn.DHCEnd = sub[1 : end+1]
						}
					}
				}
			}
		}

		networks = append(networks, sn)
	}

	return networks
}
