package service

import (
	"fmt"
	"regexp"

	"bdc/cloud-manager/config"

	"github.com/hashicorp/nomad/api"
)

// NomadService Nomad 服务
type NomadService struct {
	client *api.Client
}

// NewNomadService 创建 Nomad 服务
func NewNomadService() (*NomadService, error) {
	cfg := api.DefaultConfig()
	cfg.Address = config.C.Nomad.Addr
	cfg.Region = config.C.Nomad.Region
	cfg.SecretID = config.C.Nomad.Token

	client, err := api.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create Nomad client: %w", err)
	}

	return &NomadService{client: client}, nil
}

// GetClusterInfo 获取集群信息（含资源汇总）
func (s *NomadService) GetClusterInfo() (*ClusterInfo, error) {
	nodes, _, err := s.client.Nodes().List(&api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	jobs, _, err := s.client.Jobs().List(&api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	info := &ClusterInfo{
		Region:      config.C.Nomad.Region,
		NodeCount:   len(nodes),
		JobCount:    len(jobs),
		Datacenters: make([]string, 0),
	}

	dcMap := make(map[string]bool)
	for _, nodeStub := range nodes {
		dcMap[nodeStub.Datacenter] = true
		if nodeStub.Status == "ready" {
			info.HealthyNodes++
		}
		if nodeStub.SchedulingEligibility == "eligible" {
			info.EligibleNodes++
		}

		// 获取节点详细信息以汇总资源
		nodeDetail, _, err := s.client.Nodes().Info(nodeStub.ID, &api.QueryOptions{})
		if err != nil {
			continue
		}

		// 累加总资源
		if nodeDetail.NodeResources != nil {
			info.TotalCPU += int(nodeDetail.NodeResources.Cpu.CpuShares)
			info.TotalCores += int(nodeDetail.NodeResources.Cpu.TotalCpuCores)
			info.TotalMemory += int(nodeDetail.NodeResources.Memory.MemoryMB)
			info.TotalDisk += int(nodeDetail.NodeResources.Disk.DiskMB)
		}
	}

	// 计算已分配资源
	allocs, _, err := s.client.Allocations().List(&api.QueryOptions{})
	if err == nil {
		for _, alloc := range allocs {
			if alloc.ClientStatus == "running" && alloc.AllocatedResources != nil {
				for _, taskRes := range alloc.AllocatedResources.Tasks {
					info.UsedCPU += int(taskRes.Cpu.CpuShares)
					info.UsedMemory += int(taskRes.Memory.MemoryMB)
				}
			}
		}
	}

	for dc := range dcMap {
		info.Datacenters = append(info.Datacenters, dc)
	}

	return info, nil
}

// GetNodes 获取节点列表（含完整资源信息）
func (s *NomadService) GetNodes() ([]*NodeInfo, error) {
	nodeStubs, _, err := s.client.Nodes().List(&api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	result := make([]*NodeInfo, 0, len(nodeStubs))
	for _, stub := range nodeStubs {
		// 获取节点详细信息
		detail, _, err := s.client.Nodes().Info(stub.ID, &api.QueryOptions{})
		if err != nil {
			// 降级：返回基础信息
			result = append(result, &NodeInfo{
				ID:                    stub.ID,
				Name:                  stub.Name,
				Datacenter:            stub.Datacenter,
				Status:                stub.Status,
				SchedulingEligibility: stub.SchedulingEligibility,
				Drain:                 stub.Drain,
				Address:               stub.Address,
			})
			continue
		}

		info := &NodeInfo{
			ID:                    detail.ID,
			Name:                  detail.Name,
			Datacenter:            detail.Datacenter,
			Status:                detail.Status,
			SchedulingEligibility: detail.SchedulingEligibility,
			Drain:                 detail.Drain,
			Address:               detail.Attributes["unique.network.ip-address"],
			OS:                    detail.Attributes["os.name"],
			KernelVersion:         detail.Attributes["os.version"],
			Uptime:                detail.StatusUpdatedAt,
		}

		// 资源信息
		if detail.NodeResources != nil {
			info.Resources = &ResourceInfo{
				CPU:      int(detail.NodeResources.Cpu.CpuShares),
				Cores:    int(detail.NodeResources.Cpu.TotalCpuCores),
				MemoryMB: int(detail.NodeResources.Memory.MemoryMB),
				DiskMB:   int(detail.NodeResources.Disk.DiskMB),
			}
		}

		// 驱动状态
		drivers := make(map[string]bool)
		for name, drv := range detail.Drivers {
			if drv.Detected {
				drivers[name] = drv.Healthy
			}
		}
		info.Drivers = drivers

		// 节点元数据
		info.NodeMeta = detail.Meta

		// 获取该节点的分配以计算已用资源
		nodeAllocs, _, err := s.client.Nodes().Allocations(detail.ID, &api.QueryOptions{})
		if err == nil {
			allocatedCPU := 0
			allocatedMem := 0
			for _, alloc := range nodeAllocs {
				if alloc.ClientStatus == "running" && alloc.AllocatedResources != nil {
					for _, taskRes := range alloc.AllocatedResources.Tasks {
						allocatedCPU += int(taskRes.Cpu.CpuShares)
						allocatedMem += int(taskRes.Memory.MemoryMB)
					}
				}
			}
			if info.Resources != nil {
				info.Resources.AllocatedCPU = allocatedCPU
				info.Resources.AllocatedMem = allocatedMem
			}
		}

		result = append(result, info)
	}

	return result, nil
}

// GetNode 获取节点详情
func (s *NomadService) GetNode(nodeID string) (*NodeInfo, error) {
	node, _, err := s.client.Nodes().Info(nodeID, &api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	info := &NodeInfo{
		ID:                    node.ID,
		Name:                  node.Name,
		Datacenter:            node.Datacenter,
		Status:                node.Status,
		SchedulingEligibility: node.SchedulingEligibility,
		Drain:                 node.Drain,
		Address:               node.Attributes["unique.network.ip-address"],
		Attributes:            node.Attributes,
		Meta:                  node.Meta,
		OS:                    node.Attributes["os.name"],
		KernelVersion:         node.Attributes["os.version"],
	}

	if node.NodeResources != nil {
		info.Resources = &ResourceInfo{
			CPU:      int(node.NodeResources.Cpu.CpuShares),
			Cores:    int(node.NodeResources.Cpu.TotalCpuCores),
			MemoryMB: int(node.NodeResources.Memory.MemoryMB),
			DiskMB:   int(node.NodeResources.Disk.DiskMB),
		}
	}

	// 驱动状态
	drivers := make(map[string]bool)
	for name, drv := range node.Drivers {
		if drv.Detected {
			drivers[name] = drv.Healthy
		}
	}
	info.Drivers = drivers
	info.NodeMeta = node.Meta

	// 已分配资源
	nodeAllocs, _, err := s.client.Nodes().Allocations(node.ID, &api.QueryOptions{})
	if err == nil {
		allocatedCPU := 0
		allocatedMem := 0
		for _, alloc := range nodeAllocs {
			if alloc.ClientStatus == "running" && alloc.AllocatedResources != nil {
				for _, taskRes := range alloc.AllocatedResources.Tasks {
					allocatedCPU += int(taskRes.Cpu.CpuShares)
					allocatedMem += int(taskRes.Memory.MemoryMB)
				}
			}
		}
		if info.Resources != nil {
			info.Resources.AllocatedCPU = allocatedCPU
			info.Resources.AllocatedMem = allocatedMem
		}
	}

	return info, nil
}

// GetNodeAllocations 获取节点上的分配
func (s *NomadService) GetNodeAllocations(nodeID string) ([]*AllocationInfo, error) {
	allocs, _, err := s.client.Nodes().Allocations(nodeID, &api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	result := make([]*AllocationInfo, len(allocs))
	for i, alloc := range allocs {
		result[i] = &AllocationInfo{
			ID:            alloc.ID,
			EvalID:        alloc.EvalID,
			Name:          alloc.Name,
			JobID:         alloc.JobID,
			NodeID:        alloc.NodeID,
			TaskGroup:     alloc.TaskGroup,
			ClientStatus:  alloc.ClientStatus,
			DesiredStatus: alloc.DesiredStatus,
		}
	}

	return result, nil
}

// GetJobs 获取作业列表
func (s *NomadService) GetJobs() ([]*JobSummary, error) {
	jobs, _, err := s.client.Jobs().List(&api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	result := make([]*JobSummary, len(jobs))
	for i, job := range jobs {
		result[i] = &JobSummary{
			ID:          job.ID,
			Name:        job.Name,
			Type:        job.Type,
			Priority:    job.Priority,
			Status:      job.Status,
			Datacenters: job.Datacenters,
		}
	}

	return result, nil
}

// GetJob 获取作业详情
func (s *NomadService) GetJob(jobID string) (*api.Job, error) {
	job, _, err := s.client.Jobs().Info(jobID, &api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	return job, nil
}

// GetJobAllocations 获取作业的分配
func (s *NomadService) GetJobAllocations(jobID string) ([]*AllocationInfo, error) {
	allocs, _, err := s.client.Jobs().Allocations(jobID, false, &api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	result := make([]*AllocationInfo, len(allocs))
	for i, alloc := range allocs {
		result[i] = &AllocationInfo{
			ID:            alloc.ID,
			EvalID:        alloc.EvalID,
			Name:          alloc.Name,
			JobID:         alloc.JobID,
			NodeID:        alloc.NodeID,
			TaskGroup:     alloc.TaskGroup,
			ClientStatus:  alloc.ClientStatus,
			DesiredStatus: alloc.DesiredStatus,
		}
	}

	return result, nil
}

// RegisterJob 注册作业
func (s *NomadService) RegisterJob(job *api.Job) (*api.JobRegisterResponse, error) {
	resp, _, err := s.client.Jobs().Register(job, nil)
	return resp, err
}

// StopJob 停止作业
func (s *NomadService) StopJob(jobID string, purge bool) error {
	_, _, err := s.client.Jobs().Deregister(jobID, purge, nil)
	return err
}

// ResumeJob resumes a stopped job by re-registering it (fetches current job spec and re-submits)
func (s *NomadService) ResumeJob(jobID string) error {
	job, _, err := s.client.Jobs().Info(jobID, &api.QueryOptions{})
	if err != nil {
		return fmt.Errorf("failed to get job %s: %w", jobID, err)
	}
	_, _, err = s.client.Jobs().Register(job, nil)
	return err
}

// IsJobRunning checks if a job has at least one running allocation
func (s *NomadService) IsJobRunning(jobID string) (bool, error) {
	allocs, _, err := s.client.Jobs().Allocations(jobID, false, &api.QueryOptions{})
	if err != nil {
		return false, err
	}
	for _, alloc := range allocs {
		if alloc.ClientStatus == "running" {
			return true, nil
		}
	}
	return false, nil
}

// GetJobStatus returns the status of a Nomad job
func (s *NomadService) GetJobStatus(jobID string) (string, error) {
	job, _, err := s.client.Jobs().Info(jobID, &api.QueryOptions{})
	if err != nil {
		return "", err
	}
	if job.Status != nil {
		return *job.Status, nil
	}
	return "unknown", nil
}

// --- 数据结构定义 ---

type ClusterInfo struct {
	Region        string   `json:"region"`
	NodeCount     int      `json:"node_count"`
	HealthyNodes  int      `json:"healthy_nodes"`
	EligibleNodes int      `json:"eligible_nodes"`
	JobCount      int      `json:"job_count"`
	Datacenters   []string `json:"datacenters"`

	// 资源汇总
	TotalCPU    int `json:"total_cpu"`
	TotalCores  int `json:"total_cores"`
	TotalMemory int `json:"total_memory"` // MB
	TotalDisk   int `json:"total_disk"`   // MB
	UsedCPU     int `json:"used_cpu"`
	UsedMemory  int `json:"used_memory"` // MB
}

type NodeInfo struct {
	ID                    string            `json:"id"`
	Name                  string            `json:"name"`
	Datacenter            string            `json:"datacenter"`
	Status                string            `json:"status"`
	SchedulingEligibility string            `json:"scheduling_eligibility"`
	Drain                 bool              `json:"drain"`
	Address               string            `json:"address"`
	OS                    string            `json:"os"`
	KernelVersion         string            `json:"kernel_version"`
	Uptime                int64             `json:"uptime"`
	Resources             *ResourceInfo     `json:"resources,omitempty"`
	Attributes            map[string]string `json:"attributes,omitempty"`
	Meta                  map[string]string `json:"meta,omitempty"`
	Drivers               map[string]bool   `json:"drivers,omitempty"`
	NodeMeta              map[string]string `json:"node_meta,omitempty"`
}

type ResourceInfo struct {
	CPU          int `json:"cpu"`            // CPU shares (total)
	Cores        int `json:"cores"`          // CPU 核心数
	MemoryMB     int `json:"memory_mb"`      // 总内存 MB
	DiskMB       int `json:"disk_mb"`        // 总磁盘 MB
	AllocatedCPU int `json:"cpu_allocated"`  // 已分配 CPU shares
	AllocatedMem int `json:"mem_allocated"`  // 已分配内存 MB
}

type JobSummary struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Priority    int      `json:"priority"`
	Status      string   `json:"status"`
	Datacenters []string `json:"datacenters"`
	Description string   `json:"description,omitempty"`
}

type AllocationInfo struct {
	ID            string `json:"id"`
	EvalID        string `json:"eval_id"`
	Name          string `json:"name"`
	JobID         string `json:"job_id"`
	NodeID        string `json:"node_id"`
	TaskGroup     string `json:"task_group"`
	ClientStatus  string `json:"client_status"`
	DesiredStatus string `json:"desired_status"`
	IPAddress     string `json:"ip_address,omitempty"`
	Healthy       *bool  `json:"healthy,omitempty"`
}

// ResolveNodeName 将 agent/前端节点名（如 consul-204）映射为 Nomad 节点名（如 nomad-204）
// 通过数字后缀模糊匹配，不依赖硬编码前缀
func (s *NomadService) ResolveNodeName(name string) string {
	if name == "" || s.client == nil {
		return name
	}

	nodes, _, err := s.client.Nodes().List(&api.QueryOptions{})
	if err != nil {
		return name
	}

	// 提取数字后缀
	re := regexp.MustCompile(`(\d+)$`)
	matches := re.FindStringSubmatch(name)
	if len(matches) < 2 {
		return name
	}
	suffix := matches[1]

	// 在 Nomad 节点列表中查找同后缀的节点
	for _, node := range nodes {
		nodeMatches := re.FindStringSubmatch(node.Name)
		if len(nodeMatches) >= 2 && nodeMatches[1] == suffix {
			return node.Name
		}
	}

	return name
}
