package service

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"bdc/cloud-manager/config"
)

// AgentClient communicates with remote agent services over mTLS
type AgentClient struct {
	nodes     map[string]string // node_name -> https://host:port
	httpClient *http.Client
}

// NewAgentClient creates a new AgentClient from config
func NewAgentClient() (*AgentClient, error) {
	cfg := config.C.Agent
	if len(cfg.Nodes) == 0 {
		return nil, fmt.Errorf("no agent nodes configured")
	}

	// Load client certificate
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load agent client cert: %w", err)
	}

	// Load CA
	caCert, err := os.ReadFile(cfg.CACert)
	if err != nil {
		return nil, fmt.Errorf("failed to read CA cert: %w", err)
	}
	caCertPool := x509.NewCertPool()
	if !caCertPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to append CA cert")
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caCertPool,
		MinVersion:   tls.VersionTLS12,
	}

	timeout := time.Duration(cfg.Timeout) * time.Second
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	transport := &http.Transport{
		TLSClientConfig:     tlsConfig,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		IdleConnTimeout:     60 * time.Second,
		MaxIdleConnsPerHost: 10,
	}

	return &AgentClient{
		nodes: cfg.Nodes,
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
	}, nil
}

// GetNodes returns the configured node names
func (c *AgentClient) GetNodes() []string {
	nodes := make([]string, 0, len(c.nodes))
	for name := range c.nodes {
		nodes = append(nodes, name)
	}
	return nodes
}

// HasNode checks if a node is configured (supports fuzzy match by suffix)
func (c *AgentClient) HasNode(nodeName string) bool {
	_, err := c.baseURL(nodeName)
	return err == nil
}

// ResolveNodeName resolves a node name to the canonical agent node name.
// If exact match fails, tries matching by numeric suffix (e.g. "nomad-204" -> "consul-204").
func (c *AgentClient) ResolveNodeName(nodeName string) string {
	if _, ok := c.nodes[nodeName]; ok {
		return nodeName
	}
	suffix := nodeSuffix(nodeName)
	for name := range c.nodes {
		if nodeSuffix(name) == suffix {
			return name
		}
	}
	return nodeName
}

// --- VM Operations ---

// DefineVM defines a VM on the target node
func (c *AgentClient) DefineVM(nodeName, xml string) error {
	_, err := c.post(nodeName, "/vm/define", map[string]string{"xml": xml})
	return err
}

// StartVM starts a VM on the target node
func (c *AgentClient) StartVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/start", map[string]string{"name": vmName})
	return err
}

// StopVM stops a VM on the target node
func (c *AgentClient) StopVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/stop", map[string]string{"name": vmName})
	return err
}

// ForceStopVM force stops a VM on the target node
func (c *AgentClient) ForceStopVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/force-stop", map[string]string{"name": vmName})
	return err
}

// RestartVM restarts a VM on the target node
func (c *AgentClient) RestartVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/restart", map[string]string{"name": vmName})
	return err
}

// DeleteVM undefines a VM on the target node
func (c *AgentClient) DeleteVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/undefine", map[string]string{"name": vmName})
	return err
}

// DeleteDisk deletes a disk file on the target node
func (c *AgentClient) DeleteDisk(nodeName, diskPath string) error {
	_, err := c.post(nodeName, "/vm/delete-disk", map[string]string{"path": diskPath})
	return err
}

// ListVMs lists all VMs on the target node
func (c *AgentClient) ListVMs(nodeName string) ([]*VMInfo, error) {
	resp, err := c.get(nodeName, "/vm/list")
	if err != nil {
		return nil, err
	}
	var result struct {
		VMs []*VMInfo `json:"vms"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to parse VM list: %w", err)
	}
	return result.VMs, nil
}

// GetVMInfo gets VM info from the target node
func (c *AgentClient) GetVMInfo(nodeName, vmName string) (*VMInfo, error) {
	resp, err := c.get(nodeName, "/vm/info?name="+vmName)
	if err != nil {
		return nil, err
	}
	var info VMInfo
	if err := json.Unmarshal(resp, &info); err != nil {
		return nil, fmt.Errorf("failed to parse VM info: %w", err)
	}
	return &info, nil
}

// GetVNCAddress gets VNC address for a VM on the target node
func (c *AgentClient) GetVNCAddress(nodeName, vmName string) (string, int, error) {
	resp, err := c.get(nodeName, "/vm/vnc?name="+vmName)
	if err != nil {
		return "", 0, err
	}
	var result struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return "", 0, fmt.Errorf("failed to parse VNC address: %w", err)
	}
	return result.Host, result.Port, nil
}

// GetVMIPAddress gets IP for a VM on the target node
func (c *AgentClient) GetVMIPAddress(nodeName, vmName string) (string, error) {
	resp, err := c.get(nodeName, "/vm/ip?name="+vmName)
	if err != nil {
		return "", err
	}
	var result struct {
		IP string `json:"ip"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return "", fmt.Errorf("failed to parse VM IP: %w", err)
	}
	return result.IP, nil
}

// EnableVNC enables VNC for a VM on the target node
func (c *AgentClient) EnableVNC(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/vnc/enable", map[string]string{"name": vmName})
	return err
}

// HasVNC checks if a VM has VNC on the target node
func (c *AgentClient) HasVNC(nodeName, vmName string) (bool, error) {
	resp, err := c.get(nodeName, "/vm/vnc/check?name="+vmName)
	if err != nil {
		return false, err
	}
	var result struct {
		HasVNC bool `json:"has_vnc"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return false, err
	}
	return result.HasVNC, nil
}

// --- Snapshot Operations ---

// CreateSnapshot creates a snapshot on the target node
func (c *AgentClient) CreateSnapshot(nodeName, vmName, snapName, description string) error {
	_, err := c.post(nodeName, "/vm/snapshot/create", map[string]string{
		"vm_name":     vmName,
		"snap_name":   snapName,
		"description": description,
	})
	return err
}

// ListSnapshots lists snapshots on the target node
func (c *AgentClient) ListSnapshots(nodeName, vmName string) ([]*SnapshotInfo, error) {
	resp, err := c.get(nodeName, "/vm/snapshot/list?name="+vmName)
	if err != nil {
		return nil, err
	}
	var result struct {
		Snapshots []*SnapshotInfo `json:"snapshots"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return result.Snapshots, nil
}

// DeleteSnapshot deletes a snapshot on the target node
func (c *AgentClient) DeleteSnapshot(nodeName, vmName, snapName string) error {
	_, err := c.post(nodeName, "/vm/snapshot/delete", map[string]string{
		"vm_name":   vmName,
		"snap_name": snapName,
	})
	return err
}

// RevertSnapshot reverts a snapshot on the target node
func (c *AgentClient) RevertSnapshot(nodeName, vmName, snapName string) error {
	_, err := c.post(nodeName, "/vm/snapshot/revert", map[string]string{
		"vm_name":   vmName,
		"snap_name": snapName,
	})
	return err
}

// --- RBD Snapshot Operations ---

// RBDSnapCreate creates an RBD snapshot on the target node
func (c *AgentClient) RBDSnapCreate(nodeName, rbdPath, snapName string) error {
	_, err := c.post(nodeName, "/vm/rbd-snapshot/create", map[string]string{
		"rbd_path":  rbdPath,
		"snap_name": snapName,
	})
	return err
}

// RBDSnapDelete deletes an RBD snapshot on the target node
func (c *AgentClient) RBDSnapDelete(nodeName, rbdPath, snapName string) error {
	_, err := c.post(nodeName, "/vm/rbd-snapshot/delete", map[string]string{
		"rbd_path":  rbdPath,
		"snap_name": snapName,
	})
	return err
}

// RBDSnapRollback rolls back an RBD snapshot on the target node
func (c *AgentClient) RBDSnapRollback(nodeName, rbdPath, snapName string) error {
	_, err := c.post(nodeName, "/vm/rbd-snapshot/rollback", map[string]string{
		"rbd_path":  rbdPath,
		"snap_name": snapName,
	})
	return err
}

// SuspendVM suspends a VM on the target node
func (c *AgentClient) SuspendVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/suspend", map[string]string{"vm_name": vmName})
	return err
}

// ResumeVM resumes a suspended VM on the target node
func (c *AgentClient) ResumeVM(nodeName, vmName string) error {
	_, err := c.post(nodeName, "/vm/resume", map[string]string{"vm_name": vmName})
	return err
}

// LocalSnapToCeph backs up a local VM disk to Ceph (suspend → convert → import → resume)
func (c *AgentClient) LocalSnapToCeph(nodeName, libvirtName, diskPath, rbdImagePath string) error {
	_, err := c.post(nodeName, "/vm/local-snapshot/create", map[string]string{
		"libvirt_name":   libvirtName,
		"disk_path":      diskPath,
		"rbd_image_path": rbdImagePath,
	})
	return err
}

// LocalSnapDeleteFromCeph removes the Ceph backup image for a local VM snapshot
func (c *AgentClient) LocalSnapDeleteFromCeph(nodeName, rbdImagePath string) error {
	_, err := c.post(nodeName, "/vm/local-snapshot/delete", map[string]string{
		"rbd_image_path": rbdImagePath,
	})
	return err
}

// LocalSnapRestoreFromCeph restores a local VM disk from Ceph backup
func (c *AgentClient) LocalSnapRestoreFromCeph(nodeName, rbdImagePath, diskPath, libvirtName string) error {
	_, err := c.post(nodeName, "/vm/local-snapshot/rollback", map[string]string{
		"rbd_image_path": rbdImagePath,
		"disk_path":      diskPath,
		"libvirt_name":   libvirtName,
	})
	return err
}

// --- Disk Operations ---

// DiskCreate creates a disk on the target node
func (c *AgentClient) DiskCreate(nodeName, path, backingFile string, sizeGB int) error {
	_, err := c.post(nodeName, "/disk/create", map[string]interface{}{
		"path":         path,
		"backing_file": backingFile,
		"size_gb":      sizeGB,
	})
	return err
}

// DiskDelete deletes a disk on the target node
func (c *AgentClient) DiskDelete(nodeName, path string) error {
	_, err := c.post(nodeName, "/disk/delete", map[string]string{"path": path})
	return err
}

// RBDDiskDelete deletes a Ceph RBD image on the target node
func (c *AgentClient) RBDDiskDelete(nodeName, poolAndImage string) error {
	_, err := c.post(nodeName, "/disk/rbd-delete", map[string]string{"pool_image": poolAndImage})
	return err
}

// DiskHotAttach hot-attaches a disk to a running VM
func (c *AgentClient) DiskHotAttach(nodeName, vmName, diskPath, device, storageType, cephPoolImage string) error {
	_, err := c.post(nodeName, "/disk/hotattach", map[string]interface{}{
		"vm_name":         vmName,
		"disk_path":       diskPath,
		"device":          device,
		"storage_type":    storageType,
		"ceph_pool_image": cephPoolImage,
	})
	return err
}

// DiskHotDetach hot-detaches a disk from a running VM
func (c *AgentClient) DiskHotDetach(nodeName, vmName, device string) error {
	_, err := c.post(nodeName, "/disk/hotdetach", map[string]string{
		"vm_name": vmName,
		"device":  device,
	})
	return err
}

// DiskResize resizes a disk on the target node and notifies the VM
func (c *AgentClient) DiskResize(nodeName, vmName, diskPath string, sizeGB int, storageType, cephPoolImage string) error {
	_, err := c.post(nodeName, "/disk/resize", map[string]interface{}{
		"vm_name":         vmName,
		"disk_path":       diskPath,
		"size_gb":         sizeGB,
		"storage_type":    storageType,
		"ceph_pool_image": cephPoolImage,
	})
	return err
}

// DiskRBDCreate creates a Ceph RBD image on the target node
func (c *AgentClient) DiskRBDCreate(nodeName, poolImage string, sizeGB int) error {
	_, err := c.post(nodeName, "/disk/rbd-create", map[string]interface{}{
		"pool_image": poolImage,
		"size_gb":    sizeGB,
	})
	return err
}

// --- Network Operations ---

// CreateNetwork creates a libvirt network on the target node
func (c *AgentClient) CreateNetwork(nodeName, xmlContent, name string) error {
	_, err := c.post(nodeName, "/network/create", map[string]string{
		"xml":  xmlContent,
		"name": name,
	})
	return err
}

// DeleteNetwork deletes a libvirt network on the target node
func (c *AgentClient) DeleteNetwork(nodeName, name string) error {
	_, err := c.post(nodeName, "/network/delete", map[string]string{"name": name})
	return err
}

// DHCPHostAdd adds a DHCP host binding (MAC→IP) to a libvirt network on the target node
func (c *AgentClient) DHCPHostAdd(nodeName, networkName, mac, ip string) error {
	_, err := c.post(nodeName, "/network/dhcp-host/add", map[string]string{
		"network_name": networkName,
		"mac":          mac,
		"ip":           ip,
	})
	return err
}

// DHCPHostRemove removes a DHCP host binding from a libvirt network on the target node
func (c *AgentClient) DHCPHostRemove(nodeName, networkName, mac string) error {
	_, err := c.post(nodeName, "/network/dhcp-host/remove", map[string]string{
		"network_name": networkName,
		"mac":          mac,
	})
	return err
}

// ListNetworks lists all libvirt networks on the target node
func (c *AgentClient) ListNetworks(nodeName string) ([]NetworkDetail, error) {
	resp, err := c.get(nodeName, "/network/list")
	if err != nil {
		return nil, err
	}
	var networks []NetworkDetail
	if err := json.Unmarshal(resp, &networks); err != nil {
		return nil, err
	}
	return networks, nil
}

// --- Cloud-init ---

// CloudInitGenerate generates a cloud-init ISO on the target node
func (c *AgentClient) CloudInitGenerate(nodeName, libvirtName, userData, metaData, outputPath string) (string, error) {
	resp, err := c.post(nodeName, "/cloud-init/generate", map[string]string{
		"libvirt_name": libvirtName,
		"user_data":    userData,
		"meta_data":    metaData,
		"output_path":  outputPath,
	})
	if err != nil {
		return "", err
	}
	var result struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return "", err
	}
	return result.Path, nil
}

// --- Node Operations ---

// NodeHealth checks the health of an agent node
func (c *AgentClient) NodeHealth(nodeName string) (map[string]interface{}, error) {
	resp, err := c.get(nodeName, "/health")
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// --- HTTP helpers ---

func (c *AgentClient) baseURL(nodeName string) (string, error) {
	// Direct match
	if addr, ok := c.nodes[nodeName]; ok {
		return addr, nil
	}
	// Fuzzy match: try matching by numeric suffix (e.g., "nomad-204" matches "consul-204")
	suffix := nodeSuffix(nodeName)
	for name, addr := range c.nodes {
		if nodeSuffix(name) == suffix {
			return addr, nil
		}
	}
	return "", fmt.Errorf("unknown node: %s", nodeName)
}

// nodeSuffix extracts the numeric suffix from a node name (e.g., "consul-204" -> "204")
func nodeSuffix(name string) string {
	parts := strings.Split(name, "-")
	return parts[len(parts)-1]
}

func (c *AgentClient) get(nodeName, path string) (json.RawMessage, error) {
	base, err := c.baseURL(nodeName)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Get(base + path)
	if err != nil {
		return nil, fmt.Errorf("agent %s: %w", nodeName, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("agent %s: read body: %w", nodeName, err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("agent %s: HTTP %d: %s", nodeName, resp.StatusCode, string(body))
	}
	return body, nil
}

func (c *AgentClient) post(nodeName, path string, payload interface{}) (json.RawMessage, error) {
	base, err := c.baseURL(nodeName)
	if err != nil {
		return nil, err
	}

	var bodyReader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal payload: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	resp, err := c.httpClient.Post(base+path, "application/json", bodyReader)
	if err != nil {
		return nil, fmt.Errorf("agent %s: %w", nodeName, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("agent %s: read body: %w", nodeName, err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("agent %s: HTTP %d: %s", nodeName, resp.StatusCode, string(body))
	}
	return body, nil
}

// --- Port Forwarding (iptables DNAT via agent) ---

// PortForwardAdd tells the agent to add an iptables DNAT rule
func (c *AgentClient) PortForwardAdd(nodeName, protocol string, externalPort int, targetIP string, internalPort int) error {
	_, err := c.post(nodeName, "/port/forward/add", map[string]interface{}{
		"protocol":      protocol,
		"external_port": externalPort,
		"target_ip":     targetIP,
		"internal_port": internalPort,
	})
	return err
}

// PortForwardRemove tells the agent to remove an iptables DNAT rule
func (c *AgentClient) PortForwardRemove(nodeName, protocol string, externalPort int, targetIP string, internalPort int) error {
	_, err := c.post(nodeName, "/port/forward/remove", map[string]interface{}{
		"protocol":      protocol,
		"external_port": externalPort,
		"target_ip":     targetIP,
		"internal_port": internalPort,
	})
	return err
}

// GuestExecResult holds the result of a guest-exec command
type GuestExecResult struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

// GuestExec executes a command inside a VM via qemu-guest-agent on the target node
func (c *AgentClient) GuestExec(nodeName, vmName, command string, timeout int) (*GuestExecResult, error) {
	if timeout <= 0 {
		timeout = 30
	}
	resp, err := c.post(nodeName, "/vm/guest-exec", map[string]interface{}{
		"vm_name": vmName,
		"command": command,
		"timeout": timeout,
	})
	if err != nil {
		return nil, err
	}
	var wrapper struct {
		Data GuestExecResult `json:"data"`
	}
	if err := json.Unmarshal(resp, &wrapper); err != nil {
		return nil, fmt.Errorf("failed to parse guest-exec result: %w", err)
	}
	return &wrapper.Data, nil
}

// --- Image Operations ---

// ImageFlattenRBD flattens a Ceph RBD COW clone on the target node
func (c *AgentClient) ImageFlattenRBD(nodeName, rbdPath string) error {
	_, err := c.postWithTimeout(nodeName, "/image/flatten-rbd", map[string]string{
		"rbd_path": rbdPath,
	}, 30*time.Minute)
	return err
}

// ImageExportRBD exports an RBD image to a local qcow2 file on the target node
func (c *AgentClient) ImageExportRBD(nodeName, rbdPath, targetPath string) error {
	_, err := c.postWithTimeout(nodeName, "/image/export-rbd", map[string]string{
		"rbd_path":    rbdPath,
		"target_path": targetPath,
	}, 30*time.Minute)
	return err
}

// ImageFlattenLocal converts a local qcow2 with backing file to standalone on the target node
func (c *AgentClient) ImageFlattenLocal(nodeName, sourcePath, targetPath string) error {
	_, err := c.postWithTimeout(nodeName, "/image/flatten-local", map[string]string{
		"source_path": sourcePath,
		"target_path": targetPath,
	}, 30*time.Minute)
	return err
}

// ImageCleanPersonalization cleans personalization data from an image on the target node
func (c *AgentClient) ImageCleanPersonalization(nodeName, imagePath string) error {
	_, err := c.postWithTimeout(nodeName, "/image/clean-personalization", map[string]string{
		"image_path": imagePath,
	}, 30*time.Minute)
	return err
}

// ImageImportRBD imports a local qcow2 to Ceph RBD with protected snapshot.
// Returns the RBD snapshot path (e.g., "rbdpool/openclaw-base@v1").
func (c *AgentClient) ImageImportRBD(nodeName, localPath, poolName, baseName string) (string, error) {
	resp, err := c.postWithTimeout(nodeName, "/image/import-rbd", map[string]string{
		"local_path": localPath,
		"pool_name":  poolName,
		"base_name":  baseName,
	}, 30*time.Minute)
	if err != nil {
		return "", err
	}
	var result struct {
		RBDPath string `json:"rbd_path"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return "", fmt.Errorf("failed to parse import result: %w", err)
	}
	return result.RBDPath, nil
}

// ImageDistribute distributes an image file to other agent nodes via SCP.
func (c *AgentClient) ImageDistribute(nodeName, filePath string, targetNodes []string) error {
	_, err := c.postWithTimeout(nodeName, "/image/distribute", map[string]interface{}{
		"file_path":     filePath,
		"target_nodes":  targetNodes,
	}, 30*time.Minute)
	return err
}

// ImageInfo returns qemu-img info for an image file on the target node.
func (c *AgentClient) ImageInfo(nodeName, imagePath string) (map[string]interface{}, error) {
	resp, err := c.get(nodeName, "/image/info?path="+imagePath)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to parse image info: %w", err)
	}
	return result, nil
}

// postWithTimeout is like post but with a custom timeout for long-running operations.
func (c *AgentClient) postWithTimeout(nodeName, path string, payload interface{}, timeout time.Duration) (json.RawMessage, error) {
	base, err := c.baseURL(nodeName)
	if err != nil {
		return nil, err
	}

	var bodyReader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal payload: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	// Create a new client with custom timeout for this request
	client := &http.Client{
		Timeout:   timeout,
		Transport: c.httpClient.Transport,
	}

	resp, err := client.Post(base+path, "application/json", bodyReader)
	if err != nil {
		return nil, fmt.Errorf("agent %s: %w", nodeName, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("agent %s: read body: %w", nodeName, err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("agent %s: HTTP %d: %s", nodeName, resp.StatusCode, string(body))
	}
	return body, nil
}
