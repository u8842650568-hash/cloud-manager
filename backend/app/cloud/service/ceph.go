package service

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// CephService provides Ceph cluster information via ceph CLI
type CephService struct{}

// NewCephService creates a new CephService
func NewCephService() *CephService {
	return &CephService{}
}

// CephClusterInfo represents the overall Ceph cluster status
type CephClusterInfo struct {
	FSID              string         `json:"fsid"`
	HealthStatus      string         `json:"health_status"`
	HealthDetail      string         `json:"health_detail"`
	TotalCapacity     string         `json:"total_capacity"`
	UsedCapacity      string         `json:"used_capacity"`
	UsedPercent       float64        `json:"used_percent"`
	AvailableCapacity string         `json:"available_capacity"`
	MonNodes          []CephMonNode  `json:"mon_nodes"`
	OsdSummary        CephOsdSummary `json:"osd_summary"`
	Pools             []CephPoolInfo `json:"pools"`
	OSDTree           []CephOSDNode  `json:"osd_tree"`
}

// CephMonNode represents a Ceph monitor node
type CephMonNode struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
	Rank int    `json:"rank"`
}

// CephOsdSummary represents OSD counts
type CephOsdSummary struct {
	Total int `json:"total"`
	Up    int `json:"up"`
	In    int `json:"in"`
	Down  int `json:"down"`
}

// CephPoolInfo represents a Ceph storage pool
type CephPoolInfo struct {
	Name        string  `json:"name"`
	ID          int     `json:"id"`
	PGNum       int     `json:"pg_num"`
	Stored      string  `json:"stored"`
	Objects     int     `json:"objects"`
	Used        string  `json:"used"`
	UsedPercent float64 `json:"used_percent"`
	MaxAvail    string  `json:"max_avail"`
	Application string  `json:"application"`
}

// CephOSDNode represents a node/host in the OSD tree
type CephOSDNode struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Status   string  `json:"status"`
	Class    string  `json:"class"`
	Weight   float64 `json:"weight"`
	OSDCount int     `json:"osd_count,omitempty"`
}

// GetClusterInfo returns comprehensive Ceph cluster information
func (s *CephService) GetClusterInfo() (*CephClusterInfo, error) {
	info := &CephClusterInfo{}

	// 1. ceph status --format json
	statusData, err := s.runCephCommand("status", "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("ceph status failed: %w", err)
	}
	s.parseStatus(statusData, info)

	// 2. ceph df --format json
	dfData, err := s.runCephCommand("df", "--format", "json")
	if err == nil {
		s.parseDF(dfData, info)
	}

	// 3. ceph osd tree --format json
	treeData, err := s.runCephCommand("osd", "tree", "--format", "json")
	if err == nil {
		s.parseOSDTree(treeData, info)
	}

	// 4. ceph osd pool ls detail --format json
	poolData, err := s.runCephCommand("osd", "pool", "ls", "detail", "--format", "json")
	if err == nil {
		s.parsePools(poolData, info)
	}

	return info, nil
}

// runCephCommand executes a ceph CLI command and returns raw JSON output
func (s *CephService) runCephCommand(args ...string) ([]byte, error) {
	cmd := exec.Command("ceph", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %s", err, string(output))
	}
	return output, nil
}

// parseStatus parses ceph status JSON output
func (s *CephService) parseStatus(data []byte, info *CephClusterInfo) {
	var raw struct {
		FSID   string `json:"fsid"`
		Health struct {
			Status string `json:"status"`
			Checks map[string]struct {
				Summary struct {
					Message string `json:"message"`
				} `json:"summary"`
			} `json:"checks"`
		} `json:"health"`
		QuorumNames []string `json:"quorum_names"`
		OSDMap      struct {
			NumOSDs   int `json:"num_osds"`
			NumUpOSDs int `json:"num_up_osds"`
			NumInOSDs int `json:"num_in_osds"`
		} `json:"osdmap"`
		PGMap struct {
			BytesUsed  int64 `json:"bytes_used"`
			BytesAvail int64 `json:"bytes_avail"`
			BytesTotal int64 `json:"bytes_total"`
		} `json:"pgmap"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}

	info.FSID = raw.FSID
	info.HealthStatus = raw.Health.Status

	// Collect health check messages
	details := ""
	for _, check := range raw.Health.Checks {
		if details != "" {
			details += "; "
		}
		details += check.Summary.Message
	}
	info.HealthDetail = details

	// Monitor nodes from quorum_names
	info.MonNodes = make([]CephMonNode, 0)
	// monIPs should be configured via config.C.Ceph.MonHost or settings;
	// the values below are example placeholders — replace with your actual Ceph MON IPs.
	monIPs := map[string]string{
		"ceph-node1": "10.0.0.11",
		"ceph-node2": "10.0.0.12",
		"ceph-node3": "10.0.0.13",
	}
	for i, name := range raw.QuorumNames {
		ip := monIPs[name]
		info.MonNodes = append(info.MonNodes, CephMonNode{
			Name: name,
			IP:   ip,
			Rank: i,
		})
	}

	// OSD summary
	info.OsdSummary = CephOsdSummary{
		Total: raw.OSDMap.NumOSDs,
		Up:    raw.OSDMap.NumUpOSDs,
		In:    raw.OSDMap.NumInOSDs,
		Down:  raw.OSDMap.NumOSDs - raw.OSDMap.NumUpOSDs,
	}

	// Storage from pgmap
	if raw.PGMap.BytesTotal > 0 {
		info.TotalCapacity = formatBytes(float64(raw.PGMap.BytesTotal))
		info.UsedCapacity = formatBytes(float64(raw.PGMap.BytesUsed))
		info.AvailableCapacity = formatBytes(float64(raw.PGMap.BytesAvail))
		info.UsedPercent = float64(raw.PGMap.BytesUsed) / float64(raw.PGMap.BytesTotal) * 100
	}
}

// parseDF parses ceph df JSON output
func (s *CephService) parseDF(data []byte, info *CephClusterInfo) {
	var raw struct {
		Stats struct {
			TotalBytes      json.Number `json:"total_bytes"`
			TotalUsedBytes  json.Number `json:"total_used_bytes"`
			TotalAvailBytes json.Number `json:"total_avail_bytes"`
		} `json:"stats"`
		Pools []struct {
			Name  string `json:"name"`
			ID    int    `json:"id"`
			Stats struct {
				Stored      json.Number `json:"stored"`
				Objects     json.Number `json:"objects"`
				BytesUsed   json.Number `json:"bytes_used"`
				PercentUsed json.Number `json:"percent_used"`
				MaxAvail    json.Number `json:"max_avail"`
			} `json:"stats"`
		} `json:"pools"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}

	// Only fill capacity from df if pgmap didn't provide it
	totalBytes, _ := raw.Stats.TotalBytes.Int64()
	if totalBytes > 0 && info.TotalCapacity == "" {
		usedBytes, _ := raw.Stats.TotalUsedBytes.Int64()
		availBytes, _ := raw.Stats.TotalAvailBytes.Int64()
		info.TotalCapacity = formatBytes(float64(totalBytes))
		info.UsedCapacity = formatBytes(float64(usedBytes))
		info.AvailableCapacity = formatBytes(float64(availBytes))
		info.UsedPercent = float64(usedBytes) / float64(totalBytes) * 100
	}

	// Pool info
	info.Pools = make([]CephPoolInfo, 0)
	for _, pool := range raw.Pools {
		stored, _ := pool.Stats.Stored.Int64()
		objects, _ := pool.Stats.Objects.Int64()
		used, _ := pool.Stats.BytesUsed.Int64()
		pctUsed, _ := pool.Stats.PercentUsed.Float64()
		maxAvail, _ := pool.Stats.MaxAvail.Int64()

		info.Pools = append(info.Pools, CephPoolInfo{
			Name:        pool.Name,
			ID:          pool.ID,
			Stored:      formatBytes(float64(stored)),
			Objects:     int(objects),
			Used:        formatBytes(float64(used)),
			UsedPercent: pctUsed * 100, // convert ratio to percentage
			MaxAvail:    formatBytes(float64(maxAvail)),
		})
	}
}

// parseOSDTree parses ceph osd tree JSON output
func (s *CephService) parseOSDTree(data []byte, info *CephClusterInfo) {
	var raw struct {
		Nodes []struct {
			ID       int     `json:"id"`
			Name     string  `json:"name"`
			Type     string  `json:"type"`
			Status   string  `json:"status"`
			Class    string  `json:"device_class"`
			Weight   float64 `json:"crush_weight"`
			Children []int   `json:"children"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}

	// Count OSDs per host
	hostOSDCount := map[string]int{}
	for _, node := range raw.Nodes {
		if node.Type == "host" {
			count := 0
			for _, childID := range node.Children {
				for _, n2 := range raw.Nodes {
					if n2.ID == childID && n2.Type == "osd" {
						count++
					}
				}
			}
			hostOSDCount[node.Name] = count
		}
	}

	info.OSDTree = make([]CephOSDNode, 0)
	for _, node := range raw.Nodes {
		if node.Type == "root" {
			continue
		}
		entry := CephOSDNode{
			ID:     node.ID,
			Name:   node.Name,
			Type:   node.Type,
			Status: node.Status,
			Class:  node.Class,
			Weight: node.Weight,
		}
		if node.Type == "host" {
			entry.OSDCount = hostOSDCount[node.Name]
		}
		info.OSDTree = append(info.OSDTree, entry)
	}
}

// parsePools parses ceph osd pool ls detail JSON output
func (s *CephService) parsePools(data []byte, info *CephClusterInfo) {
	var raw []struct {
		PoolName           string                 `json:"pool_name"`
		PoolID             int                    `json:"pool_id"`
		PGNum              int                    `json:"pg_num"`
		ApplicationMetadata map[string]interface{} `json:"application_metadata"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}

	for _, p := range raw {
		for i := range info.Pools {
			if info.Pools[i].ID == p.PoolID {
				// application_metadata is a dict like {"rbd": {}} or {"cephfs": {"data": ...}}
				if len(p.ApplicationMetadata) > 0 {
					// Take the first key as the application name
					for app := range p.ApplicationMetadata {
						info.Pools[i].Application = app
						break
					}
				}
				info.Pools[i].PGNum = p.PGNum
				break
			}
		}
	}
}

// extractIPFromCephAddr extracts IP from Ceph mon address
func extractIPFromCephAddr(addr string) string {
	addr = strings.Trim(addr, "[]")
	parts := strings.Split(addr, ",")
	if len(parts) > 0 {
		part := parts[0]
		if strings.HasPrefix(part, "v2:") || strings.HasPrefix(part, "v1:") {
			part = part[3:]
		}
		ipPort := strings.Split(part, ":")
		if len(ipPort) > 0 {
			return ipPort[0]
		}
	}
	return addr
}

// formatBytes formats bytes into human-readable sizes
func formatBytes(bytes float64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)
	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.1f TiB", bytes/TB)
	case bytes >= GB:
		return fmt.Sprintf("%.1f GiB", bytes/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.1f MiB", bytes/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.1f KiB", bytes/KB)
	default:
		return fmt.Sprintf("%.0f B", bytes)
	}
}
