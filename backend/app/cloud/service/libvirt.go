package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bdc/cloud-manager/config"
)

// LibvirtService libvirt 服务
type LibvirtService struct {
	virshPath string
	uri       string // libvirt connection URI
	useSudo   bool   // 是否使用 sudo 执行命令
	vncHost   string // VNC 代理主机地址
}

// NewLibvirtService 创建 libvirt 服务
func NewLibvirtService() *LibvirtService {
	// 优先使用环境变量指定的 URI
	uri := os.Getenv("LIBVIRT_DEFAULT_URI")
	if uri == "" {
		// 默认使用本地 socket
		uri = "qemu:///system"
	}

	// 获取 VNC 主机配置，默认为 127.0.0.1
	vncHost := "127.0.0.1"
	if config.C != nil && config.C.Libvirt.VNCHost != "" {
		vncHost = config.C.Libvirt.VNCHost
	}

	return &LibvirtService{
		virshPath: "/usr/bin/virsh",
		uri:       uri,
		useSudo:   false, // 容器以 root 运行，不需要 sudo
		vncHost:   vncHost,
	}
}

// ListVMs 列出所有虚拟机
func (s *LibvirtService) ListVMs() ([]*VMInfo, error) {
	args := []string{"list", "--all", "--name"}
	output, err := s.runCommand(args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list VMs: %w", err)
	}

	names := strings.Split(strings.TrimSpace(output), "\n")
	if len(names) == 1 && names[0] == "" {
		return []*VMInfo{}, nil
	}

	vms := make([]*VMInfo, 0, len(names))
	for _, name := range names {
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

// GetVMInfo 获取虚拟机信息
func (s *LibvirtService) GetVMInfo(name string) (*VMInfo, error) {
	// 获取 UUID
	uuid, err := s.getVMUUID(name)
	if err != nil {
		return nil, err
	}

	// 获取状态
	state, err := s.getVMState(name)
	if err != nil {
		return nil, err
	}

	// 获取 XML 配置
	xmlConfig, err := s.getVMXML(name)
	if err != nil {
		return nil, err
	}

	info := &VMInfo{
		Name:   name,
		UUID:   uuid,
		Status: state,
	}

	// 解析 XML 获取配置
	if err := s.parseVMXML(xmlConfig, info); err != nil {
		return nil, err
	}

	// 如果虚拟机正在运行，获取 IP 地址
	if state == "running" {
		ip, _ := s.GetVMIPAddress(name)
		info.IPAddress = ip
	}

	return info, nil
}

// DefineVM 定义虚拟机（从 XML）
func (s *LibvirtService) DefineVM(xmlConfig string) error {
	// 写入临时文件
	tmpFile := fmt.Sprintf("/tmp/cloudmanager-vm-%d.xml", time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, []byte(xmlConfig), 0644); err != nil {
		return fmt.Errorf("failed to write temp XML file: %w", err)
	}
	defer os.Remove(tmpFile)

	_, err := s.runCommand("define", tmpFile)
	return err
}

// StartVM 启动虚拟机
func (s *LibvirtService) StartVM(name string) error {
	_, err := s.runCommand("start", name)
	return err
}

// StopVM 停止虚拟机
func (s *LibvirtService) StopVM(name string) error {
	_, err := s.runCommand("shutdown", name)
	return err
}

// ForceStopVM 强制停止虚拟机
func (s *LibvirtService) ForceStopVM(name string) error {
	_, err := s.runCommand("destroy", name)
	return err
}

// SuspendVM 暂停虚拟机
func (s *LibvirtService) SuspendVM(name string) error {
	_, err := s.runCommand("suspend", name)
	return err
}

// ResumeVM 恢复暂停的虚拟机
func (s *LibvirtService) ResumeVM(name string) error {
	_, err := s.runCommand("resume", name)
	return err
}

// RestartVM 重启虚拟机
func (s *LibvirtService) RestartVM(name string) error {
	_, err := s.runCommand("reboot", name)
	return err
}

// DeleteVM 删除虚拟机定义（Undefine），同时清理 nvram
func (s *LibvirtService) DeleteVM(name string) error {
	_, err := s.runCommand("undefine", name, "--nvram")
	return err
}

// GetVNCAddress 获取 VNC 地址
func (s *LibvirtService) GetVNCAddress(name string) (string, int, error) {
	output, err := s.runCommand("vncdisplay", name)
	if err != nil {
		return "", 0, err
	}

parts := strings.Split(strings.TrimSpace(output), ":")
	if len(parts) != 2 {
		return "", 0, errors.New("invalid VNC display format")
	}

	port, _ := strconv.Atoi(parts[1])
	return s.vncHost, port + 5900, nil
}

// GetVMIPAddress 获取虚拟机 IP 地址
func (s *LibvirtService) GetVMIPAddress(name string) (string, error) {
	// 1. 尝试通过 QEMU Guest Agent 获取（最准确）
	output, err := s.runCommand("domifaddr", name, "--source", "agent")
	if err != nil {
		// 2. 尝试通过 ARP 表获取
		output, err = s.runCommand("domifaddr", name, "--source", "arp")
		if err != nil {
			// 3. 最后尝试通过 DHCP 租约获取
			ip := s.getIPFromDHCPLeases(name)
			if ip != "" {
				return ip, nil
			}
			return "", err
		}
	}

	// 解析输出，格式类似：
	// Name       MAC address          Protocol     Address
	// -------------------------------------------------------------------
	// enp1s0     52:54:00:xx:xx:xx    ipv4         192.168.122.xxx/24
	lines := strings.Split(strings.TrimSpace(output), "\n")

	// 用于存储找到的 IP 地址，优先返回非回环地址
	var foundIP string

	for _, line := range lines {
		// 跳过表头行
		if strings.Contains(line, "名称") || strings.Contains(line, "Name") || strings.Contains(line, "---") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) >= 4 {
			ifaceName := fields[0]

			// 跳过回环接口
			if ifaceName == "lo" || strings.HasPrefix(ifaceName, "lo") {
				continue
			}

			// 跳过 docker 和 bridge 接口
			if strings.HasPrefix(ifaceName, "docker") ||
			   strings.HasPrefix(ifaceName, "br-") ||
			   strings.HasPrefix(ifaceName, "veth") {
				continue
			}

			// 查找 ipv4 地址
			for i, field := range fields {
				if field == "ipv4" && i+1 < len(fields) {
					addr := fields[i+1]
					// 提取 IP 地址（去掉 CIDR 后缀）
					if idx := strings.Index(addr, "/"); idx != -1 {
						addr = addr[:idx]
					}
					// 确保不是回环地址
					if !strings.HasPrefix(addr, "127.") {
						return addr, nil
					}
				}
			}
		}
	}

	return foundIP, nil
}

// getIPFromDHCPLeases 从 libvirt DHCP 租约文件获取 VM 的 IP 地址
func (s *LibvirtService) getIPFromDHCPLeases(name string) string {
	// 获取 VM 的 MAC 地址
	output, err := s.runCommand("domiflist", name)
	if err != nil {
		return ""
	}

	var macAddr string
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		// 查找 bridge 类型的接口（通常有 5+ 列）
		if len(fields) >= 4 {
			mac := fields[4]
			if strings.Contains(mac, ":") && len(mac) == 17 {
				macAddr = mac
				break
			}
		}
	}

	if macAddr == "" {
		return ""
	}

	// 读取 dnsmasq 租约文件
	leaseFile := "/var/lib/libvirt/dnsmasq/virbr0.status"
	data, err := os.ReadFile(leaseFile)
	if err != nil {
		return ""
	}

	// 解析 JSON 数组
	var leases []struct {
		MACAddress string `json:"mac-address"`
		IPAddress  string `json:"ip-address"`
		Hostname   string `json:"hostname"`
	}
	if err := json.Unmarshal(data, &leases); err != nil {
		return ""
	}

	for _, lease := range leases {
		if strings.EqualFold(lease.MACAddress, macAddr) {
			return lease.IPAddress
		}
	}

	return ""
}

// EnableVNC 为虚拟机启用 VNC 图形设备和输入设备
func (s *LibvirtService) EnableVNC(name string) error {
	// 获取当前 XML 配置
	xmlOutput, err := s.runCommand("dumpxml", name)
	if err != nil {
		return fmt.Errorf("获取虚拟机 XML 失败: %w", err)
	}

	// 检查是否已有 VNC 配置
	hasVNC := strings.Contains(xmlOutput, "<graphics type='vnc'") || strings.Contains(xmlOutput, "<graphics type=\"vnc\"")

	// 检查是否已有输入设备
	hasKeyboard := strings.Contains(xmlOutput, "<input type='keyboard'") || strings.Contains(xmlOutput, "<input type=\"keyboard\"")
	hasTablet := strings.Contains(xmlOutput, "<input type='tablet'") || strings.Contains(xmlOutput, "<input type=\"tablet\"")

	// 如果已经有完整的 VNC 配置和输入设备，直接返回
	if hasVNC && hasKeyboard && hasTablet {
		return nil // 已经有完整的 VNC 配置
	}

	// 构建需要添加的配置
	var configToAdd strings.Builder

	// 添加 VNC 图形设备（如果不存在）
	if !hasVNC {
		configToAdd.WriteString(`
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0'>
      <listen type='address' address='0.0.0.0'/>
    </graphics>`)
	}

	// 添加键盘输入设备（如果不存在）
	if !hasKeyboard {
		configToAdd.WriteString(`
    <input type='keyboard' bus='virtio'/>`)
	}

	// 添加平板输入设备（用于鼠标，如果不存在）
	if !hasTablet {
		configToAdd.WriteString(`
    <input type='tablet' bus='virtio'/>`)
	}

	// 如果没有需要添加的配置，直接返回
	if configToAdd.Len() == 0 {
		return nil
	}

	// 在 </devices> 前插入配置
	if strings.Contains(xmlOutput, "</devices>") {
		xmlOutput = strings.Replace(xmlOutput, "</devices>", configToAdd.String()+"\n  </devices>", 1)
	} else if strings.Contains(xmlOutput, "</domain>") {
		// 如果没有 devices 标签，在整个 domain 结束前添加
		xmlOutput = strings.Replace(xmlOutput, "</domain>", "  <devices>"+configToAdd.String()+"\n  </devices>\n</domain>", 1)
	} else {
		return fmt.Errorf("无法解析虚拟机 XML 配置")
	}

	// 定义更新后的虚拟机
	tmpFile := fmt.Sprintf("/tmp/vm-xml-%d.xml", time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, []byte(xmlOutput), 0644); err != nil {
		return fmt.Errorf("写入临时 XML 文件失败: %w", err)
	}
	defer os.Remove(tmpFile)

	// 使用 virsh define 更新虚拟机配置
	_, err = s.runCommand("define", tmpFile)
	if err != nil {
		return fmt.Errorf("更新虚拟机配置失败: %w", err)
	}

	return nil
}

// HasVNC 检查虚拟机是否有 VNC 配置（通过 XML）
func (s *LibvirtService) HasVNC(name string) (bool, error) {
	xmlOutput, err := s.runCommand("dumpxml", "--inactive", name)
	if err != nil {
		return false, err
	}
	return strings.Contains(xmlOutput, "<graphics type='vnc'") || strings.Contains(xmlOutput, "<graphics type=\"vnc\""), nil
}

// CreateSnapshot 创建快照
func (s *LibvirtService) CreateSnapshot(vmName, snapshotName, description string) error {
	args := []string{"snapshot-create-as", vmName, snapshotName}
	if description != "" {
		args = append(args, "--description", description)
	}
	_, err := s.runCommand(args...)
	return err
}

// ListSnapshots 列出快照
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
		if name == "" {
			continue
		}
		snapshots = append(snapshots, &SnapshotInfo{
			Name:        name,
			Description: s.getSnapshotDescription(vmName, name),
		})
	}

	return snapshots, nil
}

// DeleteSnapshot 删除快照
func (s *LibvirtService) DeleteSnapshot(vmName, snapshotName string) error {
	_, err := s.runCommand("snapshot-delete", vmName, snapshotName)
	return err
}

// RevertSnapshot 恢复快照
func (s *LibvirtService) RevertSnapshot(vmName, snapshotName string) error {
	_, err := s.runCommand("snapshot-revert", vmName, snapshotName)
	return err
}

// 辅助方法

func (s *LibvirtService) runCommand(args ...string) (string, error) {
	// 添加连接 URI 和 quiet 参数
	cmdArgs := append([]string{"-c", s.uri, "--quiet"}, args...)

	var cmd *exec.Cmd
	if s.useSudo {
		// 使用 sudo 执行 virsh 命令
		sudoArgs := append([]string{"virsh"}, cmdArgs...)
		cmd = exec.Command("sudo", sudoArgs...)
	} else {
		cmd = exec.Command(s.virshPath, cmdArgs...)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("virsh %v failed: %s", strings.Join(cmdArgs, " "), string(output))
	}
	return string(output), nil
}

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

	// 映射状态
	stateMap := map[string]string{
		"running":   "running",
		"shut off":  "stopped",
		"paused":    "suspended",
		"crashed":   "error",
		"in shutdown": "stopping",
	}

	if mappedState, ok := stateMap[state]; ok {
		return mappedState, nil
	}
	return state, nil
}

func (s *LibvirtService) getVMXML(name string) (string, error) {
	output, err := s.runCommand("dumpxml", name)
	if err != nil {
		return "", err
	}
	return output, nil
}

func (s *LibvirtService) getSnapshotDescription(vmName, snapshotName string) string {
	output, err := s.runCommand("snapshot-info", vmName, snapshotName, "--xpath", "//snapshot/description")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(output, "<>"))
}

func (s *LibvirtService) parseVMXML(xml string, info *VMInfo) error {
	// 使用正则表达式解析 XML

	// 提取内存 (<memory unit='KiB'>4194304</memory>)
	memoryRegex := regexp.MustCompile(`<memory[^>]*>(\d+)</memory>`)
	if matches := memoryRegex.FindStringSubmatch(xml); len(matches) > 1 {
		if val, err := strconv.ParseInt(matches[1], 10, 64); err == nil {
			// 检查单位，默认是 KiB，转换为 MB
			if strings.Contains(xml, "unit='KiB'") || strings.Contains(xml, `unit="KiB"`) || !strings.Contains(xml, "unit=") {
				info.MemoryMB = int(val / 1024)
			} else {
				info.MemoryMB = int(val)
			}
		}
	}

	// 提取 vCPU (<vcpu placement='static'>2</vcpu>)
	vcpuRegex := regexp.MustCompile(`<vcpu[^>]*>(\d+)</vcpu>`)
	if matches := vcpuRegex.FindStringSubmatch(xml); len(matches) > 1 {
		if val, err := strconv.Atoi(matches[1]); err == nil {
			info.CPU = val
		}
	}

	// 提取磁盘路径 (<source file='/path/to/disk.qcow2'/>)
	diskRegex := regexp.MustCompile(`<source\s+file=['"]([^'"]+)['"]`)
	if matches := diskRegex.FindStringSubmatch(xml); len(matches) > 1 {
		info.DiskPath = matches[1]
	}

	// 提取网络信息 (<mac address='52:54:00:xx:xx:xx'/>)
	macRegex := regexp.MustCompile(`<mac\s+address=['"]([^'"]+)['"]`)
	if matches := macRegex.FindStringSubmatch(xml); len(matches) > 1 {
		info.MACAddress = matches[1]
	}

	return nil
}

// 数据结构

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

type SnapshotInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
}

// VMConfig 虚拟机配置
type VMConfig struct {
	Name          string   `json:"name"`
	MemoryMB      int      `json:"memory_mb"`
	CPU           int      `json:"cpu"`
	DiskPath      string   `json:"disk_path"`
	DiskSizeGB    int      `json:"disk_size_gb"`
	DataDiskPaths []string `json:"data_disk_paths,omitempty"` // 数据盘路径列表
	DataDiskSizes []int    `json:"data_disk_sizes,omitempty"` // 数据盘大小(GB)列表
	NetworkMode   string   `json:"network_mode"`
	Bridge        string   `json:"bridge"`
	UEFI          bool     `json:"uefi"`
	CDROMPath     string   `json:"cdrom_path,omitempty"`      // ISO path for installation CDROM
	CloudInitPath string   `json:"cloud_init_path,omitempty"` // cloud-init ISO path
	BootOrder     string   `json:"boot_order,omitempty"`      // "cdrom" or "disk"
}

// GenerateXML 生成虚拟机 XML 配置
func (s *LibvirtService) GenerateXML(config *VMConfig) string {
	uefiLoader := ""
	if config.UEFI {
		// ARM64 UEFI 固件路径（使用系统标准 edk2 路径，libvirt 可自动创建 nvram）
		uefiLoader = `    <loader readonly='yes' type='pflash'>/usr/share/qemu/edk2-aarch64-code.fd</loader>
    <nvram template='/usr/share/qemu/edk2-arm-vars.fd'/>`
	}

	// 启动顺序通过 per-device <boot order='N'/> 控制，不在 os 级别使用 <boot dev>
	// （libvirt 不允许两种方式混用）
	bootOrder := s.generateBootOrder(config)

	xml := fmt.Sprintf(`<domain type='kvm'>
  <name>%s</name>
  <memory unit='KiB'>%d</memory>
  <currentMemory unit='KiB'>%d</currentMemory>
  <vcpu placement='static'>%d</vcpu>
  <os>
    <type arch='aarch64' machine='virt'>hvm</type>
%s
%s
  </os>
  <features>
    <acpi/>
    <gic version='3'/>
  </features>
  <cpu mode='host-passthrough'/>
  <clock offset='utc'/>
  <on_poweroff>destroy</on_poweroff>
  <on_reboot>restart</on_reboot>
  <on_crash>destroy</on_crash>
  <devices>
    <emulator>/usr/bin/qemu-system-aarch64</emulator>
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' cache='writeback'/>
      <source file='%s'/>
      <target dev='vda' bus='virtio'/>
      <boot order='1'/>
    </disk>%s%s%s
    <interface type='%s'>
      <source %s/>
      <model type='virtio'/>
    </interface>
    <console type='pty'>
      <target type='serial' port='0'/>
    </console>
    <input type='keyboard' bus='virtio'/>
    <input type='tablet' bus='virtio'/>
    <video>
      <model type='virtio'/>
    </video>
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0'/>
    <channel type='unix'>
      <source mode='bind' path='/var/lib/libvirt/qemu/channel/target/%s.agent'/>
      <target type='virtio' name='org.qemu.guest_agent.0'/>
    </channel>
  </devices>
</domain>`,
		config.Name,
		config.MemoryMB*1024,
		config.MemoryMB*1024,
		config.CPU,
		uefiLoader,
		bootOrder,
		config.DiskPath,
		s.generateDataDiskXML(config),
		s.generateCDROMDevice(config),
		s.generateCloudInitDevice(config),
		config.NetworkMode,
		s.getNetworkSource(config.NetworkMode, config.Bridge),
		config.Name,
	)

	return xml
}

// generateBootOrder 生成 os 级别的启动配置
// 注意：per-device boot order（<boot order='1'/>）和 os 级别的 <boot dev> 不能混用
// 使用 per-device boot order 时，这里返回空
func (s *LibvirtService) generateBootOrder(config *VMConfig) string {
	return ""
}

// generateDataDiskXML 生成数据盘 XML（vdb, vdc, vdd）
func (s *LibvirtService) generateDataDiskXML(config *VMConfig) string {
	if len(config.DataDiskPaths) == 0 {
		return ""
	}

	var disks strings.Builder
	// vda is system disk, data disks start from vdb
	for i, diskPath := range config.DataDiskPaths {
		device := fmt.Sprintf("vd%c", 'b'+byte(i))
		disks.WriteString(fmt.Sprintf(`
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' cache='writeback'/>
      <source file='%s'/>
      <target dev='%s' bus='virtio'/>
    </disk>`, diskPath, device))
	}

	return disks.String()
}

// generateCDROMDevice 生成 CDROM 设备配置（用于 ISO 安装盘）
func (s *LibvirtService) generateCDROMDevice(config *VMConfig) string {
	if config.CDROMPath == "" {
		return ""
	}

	return fmt.Sprintf(`
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='sda' bus='scsi'/>
      <boot order='2'/>
      <readonly/>
    </disk>`, config.CDROMPath)
}

// generateCloudInitDevice 生成 cloud-init CDROM 设备配置
func (s *LibvirtService) generateCloudInitDevice(config *VMConfig) string {
	if config.CloudInitPath == "" {
		return ""
	}

	return fmt.Sprintf(`
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='sdb' bus='scsi'/>
      <readonly/>
    </disk>`, config.CloudInitPath)
}

func (s *LibvirtService) getNetworkSource(networkMode, bridge string) string {
	switch networkMode {
	case "bridge":
		return fmt.Sprintf("bridge='%s'", bridge)
	default:
		return "network='default'"
	}
}
