package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// LibvirtService wraps virsh command execution
type LibvirtService struct {
	virshPath string
	uri       string
}

// VMInfo represents VM information
type VMInfo struct {
	Name       string `json:"name"`
	UUID       string `json:"uuid"`
	Status     string `json:"status"`
	CPU        int    `json:"cpu"`
	MemoryMB   int    `json:"memory_mb"`
	DiskPath   string `json:"disk_path"`
	MACAddress string `json:"mac_address"`
	IPAddress  string `json:"ip_address"`
}

// SnapshotInfo represents snapshot information
type SnapshotInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// NewLibvirtService creates a new LibvirtService
func NewLibvirtService(uri string) (*LibvirtService, error) {
	virshPath := "/usr/bin/virsh"
	if _, err := os.Stat(virshPath); err != nil {
		return nil, fmt.Errorf("virsh not found at %s: %w", virshPath, err)
	}
	return &LibvirtService{
		virshPath: virshPath,
		uri:       uri,
	}, nil
}

func (s *LibvirtService) runCommand(args ...string) (string, error) {
	cmdArgs := append([]string{"-c", s.uri, "--quiet"}, args...)
	cmd := exec.Command(s.virshPath, cmdArgs...)
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("virsh %v failed: %s", strings.Join(cmdArgs, " "), string(output))
	}
	return string(output), nil
}

// ListVMs lists all VMs
func (s *LibvirtService) ListVMs() ([]*VMInfo, error) {
	output, err := s.runCommand("list", "--all", "--name")
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimSpace(output), "\n")
	if len(names) == 1 && names[0] == "" {
		return []*VMInfo{}, nil
	}
	vms := make([]*VMInfo, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		info, err := s.GetVMInfo(name)
		if err != nil {
			continue
		}
		vms = append(vms, info)
	}
	return vms, nil
}

// GetVMInfo gets detailed VM information
func (s *LibvirtService) GetVMInfo(name string) (*VMInfo, error) {
	uuid, err := s.getVMUUID(name)
	if err != nil {
		return nil, err
	}
	state, err := s.getVMState(name)
	if err != nil {
		return nil, err
	}
	xmlConfig, err := s.getVMXML(name)
	if err != nil {
		return nil, err
	}
	info := &VMInfo{
		Name:   name,
		UUID:   uuid,
		Status: state,
	}
	if err := s.parseVMXML(xmlConfig, info); err != nil {
		return nil, err
	}
	if state == "running" {
		ip, _ := s.GetVMIPAddress(name)
		info.IPAddress = ip
	}
	return info, nil
}

// DefineVM defines a VM from XML
func (s *LibvirtService) DefineVM(xmlConfig string) error {
	tmpFile := fmt.Sprintf("/tmp/agent-vm-%d.xml", time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, []byte(xmlConfig), 0644); err != nil {
		return fmt.Errorf("failed to write temp XML: %w", err)
	}
	defer os.Remove(tmpFile)
	_, err := s.runCommand("define", tmpFile)
	return err
}

// StartVM starts a VM
func (s *LibvirtService) StartVM(name string) error {
	_, err := s.runCommand("start", name)
	return err
}

// StopVM gracefully stops a VM
func (s *LibvirtService) StopVM(name string) error {
	_, err := s.runCommand("shutdown", name)
	return err
}

// ForceStopVM forcefully stops a VM
func (s *LibvirtService) ForceStopVM(name string) error {
	_, err := s.runCommand("destroy", name)
	return err
}

// RestartVM restarts a VM
func (s *LibvirtService) RestartVM(name string) error {
	_, err := s.runCommand("reboot", name)
	return err
}

// SuspendVM suspends a running VM
func (s *LibvirtService) SuspendVM(name string) error {
	_, err := s.runCommand("suspend", name)
	return err
}

// ResumeVM resumes a suspended VM
func (s *LibvirtService) ResumeVM(name string) error {
	_, err := s.runCommand("resume", name)
	return err
}

// DeleteVM undefines a VM (with nvram cleanup)
func (s *LibvirtService) DeleteVM(name string) error {
	_, err := s.runCommand("undefine", name, "--nvram")
	return err
}

// GetVNCAddress returns VNC host and port
func (s *LibvirtService) GetVNCAddress(name string) (string, int, error) {
	output, err := s.runCommand("vncdisplay", name)
	if err != nil {
		return "", 0, err
	}
	parts := strings.Split(strings.TrimSpace(output), ":")
	if len(parts) != 2 {
		return "", 0, fmt.Errorf("invalid VNC display format: %s", output)
	}
	port, _ := strconv.Atoi(parts[1])
	// VNC port = display number + 5900
	return "0.0.0.0", port + 5900, nil
}

// GetVMIPAddress gets VM IP address
func (s *LibvirtService) GetVMIPAddress(name string) (string, error) {
	// Try QEMU Guest Agent
	output, err := s.runCommand("domifaddr", name, "--source", "agent")
	if err != nil {
		// Try ARP
		output, err = s.runCommand("domifaddr", name, "--source", "arp")
		if err != nil {
			return "", err
		}
	}

	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "Name") || strings.Contains(line, "名称") || strings.Contains(line, "---") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 4 {
			ifaceName := fields[0]
			if ifaceName == "lo" || strings.HasPrefix(ifaceName, "lo") {
				continue
			}
			if strings.HasPrefix(ifaceName, "docker") || strings.HasPrefix(ifaceName, "br-") || strings.HasPrefix(ifaceName, "veth") {
				continue
			}
			for i, field := range fields {
				if field == "ipv4" && i+1 < len(fields) {
					addr := fields[i+1]
					if idx := strings.Index(addr, "/"); idx != -1 {
						addr = addr[:idx]
					}
					if !strings.HasPrefix(addr, "127.") {
						return addr, nil
					}
				}
			}
		}
	}
	return "", nil
}

// EnableVNC enables VNC for a VM
func (s *LibvirtService) EnableVNC(name string) error {
	xmlOutput, err := s.runCommand("dumpxml", name)
	if err != nil {
		return fmt.Errorf("获取虚拟机 XML 失败: %w", err)
	}

	hasVNC := strings.Contains(xmlOutput, "<graphics type='vnc'") || strings.Contains(xmlOutput, `<graphics type="vnc"`)
	hasKeyboard := strings.Contains(xmlOutput, "<input type='keyboard'") || strings.Contains(xmlOutput, `<input type="keyboard"`)
	hasTablet := strings.Contains(xmlOutput, "<input type='tablet'") || strings.Contains(xmlOutput, `<input type="tablet"`)

	if hasVNC && hasKeyboard && hasTablet {
		return nil
	}

	var configToAdd strings.Builder
	if !hasVNC {
		configToAdd.WriteString(`
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0'>
      <listen type='address' address='0.0.0.0'/>
    </graphics>`)
	}
	if !hasKeyboard {
		configToAdd.WriteString(`
    <input type='keyboard' bus='virtio'/>`)
	}
	if !hasTablet {
		configToAdd.WriteString(`
    <input type='tablet' bus='virtio'/>`)
	}

	if configToAdd.Len() == 0 {
		return nil
	}

	if strings.Contains(xmlOutput, "</devices>") {
		xmlOutput = strings.Replace(xmlOutput, "</devices>", configToAdd.String()+"\n  </devices>", 1)
	} else {
		return fmt.Errorf("无法解析虚拟机 XML 配置")
	}

	tmpFile := fmt.Sprintf("/tmp/vm-xml-%d.xml", time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, []byte(xmlOutput), 0644); err != nil {
		return fmt.Errorf("写入临时 XML 文件失败: %w", err)
	}
	defer os.Remove(tmpFile)

	_, err = s.runCommand("define", tmpFile)
	return err
}

// HasVNC checks if VM has VNC configured
func (s *LibvirtService) HasVNC(name string) (bool, error) {
	xmlOutput, err := s.runCommand("dumpxml", "--inactive", name)
	if err != nil {
		return false, err
	}
	return strings.Contains(xmlOutput, "<graphics type='vnc'") || strings.Contains(xmlOutput, `<graphics type="vnc"`), nil
}

// CreateSnapshot creates a VM snapshot
func (s *LibvirtService) CreateSnapshot(vmName, snapshotName, description string) error {
	args := []string{"snapshot-create-as", vmName, snapshotName}
	if description != "" {
		args = append(args, "--description", description)
	}
	_, err := s.runCommand(args...)
	return err
}

// ListSnapshots lists VM snapshots
func (s *LibvirtService) ListSnapshots(vmName string) ([]*SnapshotInfo, error) {
	output, err := s.runCommand("snapshot-list", vmName, "--name")
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimSpace(output), "\n")
	if len(names) == 1 && names[0] == "" {
		return []*SnapshotInfo{}, nil
	}
	snapshots := make([]*SnapshotInfo, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		snapshots = append(snapshots, &SnapshotInfo{Name: name})
	}
	return snapshots, nil
}

// DeleteSnapshot deletes a VM snapshot
func (s *LibvirtService) DeleteSnapshot(vmName, snapshotName string) error {
	_, err := s.runCommand("snapshot-delete", vmName, snapshotName)
	return err
}

// RevertSnapshot reverts VM to a snapshot
func (s *LibvirtService) RevertSnapshot(vmName, snapshotName string) error {
	_, err := s.runCommand("snapshot-revert", vmName, snapshotName)
	return err
}

// Helper methods

func (s *LibvirtService) getVMUUID(name string) (string, error) {
	output, err := s.runCommand("domuuid", name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

func (s *LibvirtService) getVMState(name string) (string, error) {
	output, err := s.runCommand("domstate", name)
	if err != nil {
		return "", err
	}
	state := strings.TrimSpace(output)
	stateMap := map[string]string{
		"running":      "running",
		"shut off":     "stopped",
		"paused":       "suspended",
		"crashed":      "error",
		"in shutdown":  "stopping",
	}
	if mapped, ok := stateMap[state]; ok {
		return mapped, nil
	}
	return state, nil
}

func (s *LibvirtService) getVMXML(name string) (string, error) {
	return s.runCommand("dumpxml", name)
}

func (s *LibvirtService) parseVMXML(xml string, info *VMInfo) error {
	memoryRegex := regexp.MustCompile(`<memory[^>]*>(\d+)</memory>`)
	if matches := memoryRegex.FindStringSubmatch(xml); len(matches) > 1 {
		if val, err := strconv.ParseInt(matches[1], 10, 64); err == nil {
			if strings.Contains(xml, "unit='KiB'") || strings.Contains(xml, `unit="KiB"`) || !strings.Contains(xml, "unit=") {
				info.MemoryMB = int(val / 1024)
			} else {
				info.MemoryMB = int(val)
			}
		}
	}

	vcpuRegex := regexp.MustCompile(`<vcpu[^>]*>(\d+)</vcpu>`)
	if matches := vcpuRegex.FindStringSubmatch(xml); len(matches) > 1 {
		if val, err := strconv.Atoi(matches[1]); err == nil {
			info.CPU = val
		}
	}

	diskRegex := regexp.MustCompile(`<source\s+file=['"]([^'"]+)['"]`)
	if matches := diskRegex.FindStringSubmatch(xml); len(matches) > 1 {
		info.DiskPath = matches[1]
	}

	macRegex := regexp.MustCompile(`<mac\s+address=['"]([^'"]+)['"]`)
	if matches := macRegex.FindStringSubmatch(xml); len(matches) > 1 {
		info.MACAddress = matches[1]
	}

	return nil
}

// Disk operations

func createDisk(path, backingFile string, sizeGB int) error {
	var cmd *exec.Cmd
	if backingFile != "" {
		cmd = exec.Command("qemu-img", "create", "-f", "qcow2", "-b", backingFile, "-F", "qcow2", path, fmt.Sprintf("%dG", sizeGB))
	} else {
		cmd = exec.Command("qemu-img", "create", "-f", "qcow2", path, fmt.Sprintf("%dG", sizeGB))
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("qemu-img create failed: %s: %w", string(output), err)
	}
	return nil
}

func deleteDisk(path string) error {
	return os.Remove(path)
}

func deleteRBDDisk(poolImage string) error {
	cmd := exec.Command("rbd", "rm", poolImage)
	cmd.Env = append(os.Environ(), "LANG=C")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("rbd rm %s failed: %s: %w", poolImage, string(output), err)
	}
	return nil
}

func hotAttachDisk(vmName, diskPath, device, storageType, cephPoolImage string) error {
	if storageType == "ceph-rbd" {
		// Use attach-device with XML for RBD (virsh attach-disk doesn't handle RBD well)
		xml := fmt.Sprintf(`<disk type='network' device='disk'>
  <driver name='qemu' type='raw' cache='writeback' discard='unmap'/>
  <auth username='admin'>
    <secret type='ceph' uuid='f6c06b5e-8e51-4a9f-a906-d60d656722b0'/>
  </auth>
  <source protocol='rbd' name='%s'/>
  <target dev='%s' bus='virtio'/>
</disk>`, cephPoolImage, device)
		xmlFile := fmt.Sprintf("/tmp/attach-%s-%s.xml", vmName, device)
		if err := os.WriteFile(xmlFile, []byte(xml), 0644); err != nil {
			return fmt.Errorf("write xml file failed: %w", err)
		}
		defer os.Remove(xmlFile)
		cmd := exec.Command("virsh", "-c", "qemu:///system", "attach-device", vmName, xmlFile, "--persistent")
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("virsh attach-device failed: %s: %w", string(output), err)
		}
	} else {
		cmd := exec.Command("virsh", "-c", "qemu:///system", "attach-disk", vmName,
			diskPath, device,
			"--driver", "qemu", "--subdriver", "qcow2", "--targetbus", "virtio", "--persistent")
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("virsh attach-disk failed: %s: %w", string(output), err)
		}
	}
	return nil
}

func hotDetachDisk(vmName, device string) error {
	cmd := exec.Command("virsh", "-c", "qemu:///system", "detach-disk", vmName, device, "--persistent")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("virsh detach-disk failed: %s: %w", string(output), err)
	}
	return nil
}

func resizeLocalDisk(path string, sizeGB int) error {
	cmd := exec.Command("qemu-img", "resize", path, fmt.Sprintf("%dG", sizeGB))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("qemu-img resize failed: %s: %w", string(output), err)
	}
	return nil
}

func resizeRBDDisk(poolImage string, sizeGB int) error {
	cmd := exec.Command("rbd", "resize", poolImage, "--size", fmt.Sprintf("%dG", sizeGB))
	cmd.Env = append(os.Environ(), "LANG=C")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("rbd resize failed: %s: %w", string(output), err)
	}
	return nil
}

func blockResizeVM(vmName, diskPath string, sizeGB int) error {
	sizeBytes := int64(sizeGB) * 1024 * 1024 * 1024
	cmd := exec.Command("virsh", "-c", "qemu:///system", "blockresize", vmName, diskPath, fmt.Sprintf("%d", sizeBytes))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("virsh blockresize failed: %s: %w", string(output), err)
	}
	return nil
}

func createRBDDisk(poolImage string, sizeGB int) error {
	cmd := exec.Command("rbd", "create", poolImage, "--size", fmt.Sprintf("%dG", sizeGB))
	cmd.Env = append(os.Environ(), "LANG=C")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("rbd create %s failed: %s: %w", poolImage, string(output), err)
	}
	return nil
}

func getDiskInfoJSON(path string) (map[string]interface{}, error) {
	cmd := exec.Command("qemu-img", "info", "-U", "--output=json", path)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("qemu-img info failed: %w", err)
	}
	var info map[string]interface{}
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, err
	}
	return info, nil
}

// Image listing

func listImages() ([]map[string]interface{}, error) {
	dir := "/var/lib/libvirt/images"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var images []map[string]interface{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".qcow2") && !strings.HasSuffix(name, ".img") && !strings.HasSuffix(name, ".iso") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		images = append(images, map[string]interface{}{
			"name": name,
			"path": dir + "/" + name,
			"size": info.Size(),
		})
	}
	return images, nil
}

// Cloud-init ISO generation

func generateCloudInitISO(libvirtName, userData, metaData, outputPath string) error {
	tmpDir, err := os.MkdirTemp("", "cloud-init-*")
	if err != nil {
		return fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := os.WriteFile(tmpDir+"/user-data", []byte(userData), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(tmpDir+"/meta-data", []byte(metaData), 0644); err != nil {
		return err
	}

	cmd := exec.Command("genisoimage", "-output", outputPath, "-volid", "cidata",
		"-joliet", "-rock",
		tmpDir+"/user-data", tmpDir+"/meta-data")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("genisoimage failed: %s: %w", string(output), err)
	}
	return nil
}

func generatePasswordHash(password string) (string, error) {
	cmd := exec.Command("python3", "-c",
		"import crypt; print(crypt.crypt('"+password+"', crypt.mksalt(crypt.METHOD_SHA512)))")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("生成密码哈希失败: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}
