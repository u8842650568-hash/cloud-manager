package service

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/config"
	"github.com/hashicorp/nomad/api"
)

// VMJobParams contains all parameters needed to build a Nomad job for VM creation
type VMJobParams struct {
	JobID       string
	LibvirtName string
	Hostname    string
	CPU         int // cores
	MemoryMB    int
	DiskSizeGB  int

	ImagePath string // base image path

	// Storage configuration
	StorageType string // "local" (qcow2) or "ceph-rbd" (RBD)

	NetworkMode       string // "bridge" or "nat"
	Bridge            string // bridge name, e.g. "virbr0"
	NetworkName       string // libvirt network name, e.g. "default" or "subnet-01"
	CloudInitUserData string
	CloudInitMetaData string
	RootPassword      string
	PreferNode        string // optional node preference

	// Project-based network isolation
	ProjectID  uint   // project ID for nwfilter
	MACAddress string // MAC address for VM's network interface
	Subnet     string // e.g., "192.168.150.1/255.255.255.0" or "192.168.122.0/24"
	Gateway    string // e.g., "192.168.150.1"

	// Restart mode
	IsRestart      bool   // true = disk already exists
	SkipDiskCreate bool   // true = skip disk creation (but may still generate cloud-init)

	// Network reconfiguration via cloud-init (for disaster recovery cross-network)
	CloudInitNetworkConfig string // network-config file content (v2 netplan YAML)

	// Data disks
	DataDisks []DataDiskParams
}

// DataDiskParams defines parameters for an additional data disk
type DataDiskParams struct {
	StorageType string // "local" or "ceph-rbd"
	SizeGB      int
	Device      string // "vdb", "vdc", "vdd"
	DiskPath    string // computed path
	AutoMount   bool
	MountPath   string
}

// BuildVMJob constructs a Nomad Job that creates a VM via raw_exec + virsh
func BuildVMJob(params *VMJobParams) (*api.Job, error) {
	jobType := "service"
	jobName := params.JobID
	job := &api.Job{
		ID:   &jobName,
		Name: &jobName,
		Type: &jobType,
	}
	var constraints []*api.Constraint
	if params.PreferNode != "" {
		constraints = append(constraints, &api.Constraint{
			LTarget: "${node.unique.name}",
			RTarget: params.PreferNode,
			Operand: "=",
		})
	}
	var tasks []*api.Task
	tasks = append(tasks, buildPrepareVMTask(params))
	tasks = append(tasks, buildStartVMTask(params))
	tasks = append(tasks, buildHealthCheckTask(params))
	restartPolicy := &api.RestartPolicy{
		Attempts: intPtr(0),
		Interval: timePtr(30 * time.Minute),
		Delay:    timePtr(15 * time.Second),
		Mode:     strPtr("fail"),
	}
	taskGroup := &api.TaskGroup{
		Name:          strPtr("vm-group"),
		Count:         intPtr(1),
		RestartPolicy: restartPolicy,
		Tasks:         tasks,
		Constraints:   constraints,
	}
	job.TaskGroups = []*api.TaskGroup{taskGroup}
	return job, nil
}

// buildPrepareVMTask creates a prestart task that:
// 1. Creates project nwfilter if not exists
// 2. Creates disk (local qcow2 or Ceph RBD)
// 3. Generates cloud-init ISO
// 4. Writes vm.env for the start task
func buildPrepareVMTask(params *VMJobParams) *api.Task {
	libvirtName := params.LibvirtName
	isoPath := fmt.Sprintf("/opt/nomad/virt/cloud-init-%s.iso", libvirtName)
	bridge := params.Bridge
	if bridge == "" {
		bridge = "virbr0"
	}

	// Determine disk path and creation command based on storage type
	var diskPath string
	var diskCreateSnippet string
	if params.StorageType == "ceph-rbd" {
		// Ceph RBD storage
		cephCfg := config.C.Ceph
		diskPath = fmt.Sprintf("%s/libvirt-%s", cephCfg.PoolName, libvirtName)
		if params.ImagePath != "" {
			if isRBDPath(params.ImagePath) {
				// Source is an RBD snapshot (e.g., rbdpool/base-ubuntu@v1) — use COW clone
				diskCreateSnippet = fmt.Sprintf(`# Remove stale RBD image if exists
	rbd rm %s 2>/dev/null || true
	# Clone from RBD snapshot (COW layering)
	rbd clone %s %s
		# Resize to target disk size (parent may be smaller)
		rbd resize %s --size %dG || true`, diskPath, params.ImagePath, diskPath, diskPath, params.DiskSizeGB)
			} else {
				// Source is a local file (qcow2/raw) — convert and import into RBD
				diskCreateSnippet = fmt.Sprintf(`# Remove stale RBD image if exists
	rbd rm %s 2>/dev/null || true
	# Convert local image to raw and import into RBD
	qemu-img convert -f qcow2 -O raw "%s" - | rbd import - %s --image-feature layering
	# Resize to target disk size if needed
	rbd resize %s --size %dG || true`, diskPath, params.ImagePath, diskPath, diskPath, params.DiskSizeGB)
			}
		} else {
			// Create empty RBD image
			diskCreateSnippet = fmt.Sprintf(`# Remove stale RBD image if exists
	rbd rm %s 2>/dev/null || true
	# Create new RBD image
	rbd create %s --size %dG --image-feature layering`, diskPath, diskPath, params.DiskSizeGB)
		}
	} else {
		// Local qcow2 storage
		diskPath = fmt.Sprintf("/opt/nomad/virt/%s.img", libvirtName)
		if params.ImagePath != "" {
			diskCreateSnippet = fmt.Sprintf(`# Remove stale disk if exists
	rm -f "%s"
	# Create qcow2 disk with backing file
	qemu-img create -f qcow2 -b "%s" -F qcow2 "%s" "%dG"`, diskPath, params.ImagePath, diskPath, params.DiskSizeGB)
		} else {
			diskCreateSnippet = fmt.Sprintf(`# Remove stale disk if exists
	rm -f "%s"
	# Create empty qcow2 disk
	qemu-img create -f qcow2 "%s" "%dG"`, diskPath, diskPath, params.DiskSizeGB)
		}
	}

	// Generate data disk creation snippets
	var dataDiskCreateSnippet string
	var dataDiskEnvLines string
	for i, dd := range params.DataDisks {
		var ddPath string
		var ddCreate string
		if dd.StorageType == "ceph-rbd" {
			cephCfg := config.C.Ceph
			ddPath = fmt.Sprintf("%s/libvirt-%s-%s", cephCfg.PoolName, libvirtName, dd.Device)
			ddCreate = fmt.Sprintf("rbd rm %s 2>/dev/null || true\nrbd create %s --size %dG --image-feature layering", ddPath, ddPath, dd.SizeGB)
		} else {
			ddPath = fmt.Sprintf("/opt/nomad/virt/%s-%s.img", libvirtName, dd.Device)
			ddCreate = fmt.Sprintf("rm -f \"%s\"\nqemu-img create -f qcow2 \"%s\" %dG", ddPath, ddPath, dd.SizeGB)
		}
		params.DataDisks[i].DiskPath = ddPath
		dataDiskCreateSnippet += fmt.Sprintf("\necho \"=== Creating data disk %s ===\"\n%s\n", dd.Device, ddCreate)
		dataDiskEnvLines += fmt.Sprintf("\nDATA_DISK_%d_PATH=%s\nDATA_DISK_%d_DEVICE=%s", i, ddPath, i, dd.Device)
	}

	// Build nwfilter XML
	nwfilterName, nwfilterXML := buildProjectNwfilterXML(params.ProjectID, params.Subnet, params.Gateway)

	skipFlag := "false"
	if params.SkipDiskCreate {
		skipFlag = "true"
	}

	skipCloudInit := "true"
	if params.CloudInitUserData != "" || params.CloudInitNetworkConfig != "" {
		skipCloudInit = "false"
	}

	// Cross-network recovery: clean cloud-init instance state from RBD disk
	// so cloud-init re-runs with the new network-config from the ISO
	cleanCloudInitState := "false"
	if params.CloudInitNetworkConfig != "" && params.StorageType == "ceph-rbd" {
		cleanCloudInitState = "true"
	}

	// Build network-config genisoimage arguments
	networkConfigSnippet := ""
	if params.CloudInitNetworkConfig != "" {
		networkConfigSnippet = `
		cat > "$CI_DIR/network-config" <<-'CI_NETWORK_CONFIG_EOF'
		` + params.CloudInitNetworkConfig + `
		CI_NETWORK_CONFIG_EOF
		genisoimage -output "$ISO_PATH" -volid cidata -joliet -rock "$CI_DIR/user-data" "$CI_DIR/meta-data" "$CI_DIR/network-config"`
	} else {
		networkConfigSnippet = `
		genisoimage -output "$ISO_PATH" -volid cidata -joliet -rock "$CI_DIR/user-data" "$CI_DIR/meta-data"`
	}

	script := fmt.Sprintf(`#!/bin/bash
		set -euo pipefail
		export LANG=C

		DISK_PATH="%s"
		ISO_PATH="%s"
		DISK_SIZE="%dG"
		BRIDGE="%s"
		VM_NAME="%s"
		LIBVIRT_NAME="%s"
		SKIP_DISK_CREATE="%s"
		SKIP_CLOUD_INIT="%s"
		CLEAN_CLOUD_INIT_STATE="%s"

		# Use NOMAD_ALLOC_DIR (shared across tasks in the same group) instead of NOMAD_TASK_DIR
		TASK_DIR="$${NOMAD_ALLOC_DIR}"

		echo "=== Prepare VM: $LIBVIRT_NAME ==="

		# Ensure project nwfilter exists (use || true for race safety)
		echo "=== Checking nwfilter %s ==="
		cat > /tmp/%s.xml <<-'NWFILTER_EOF'
		%s
		NWFILTER_EOF
		virsh -c qemu:///system nwfilter-define /tmp/%s.xml || true
		rm -f /tmp/%s.xml
		echo "nwfilter %s ensured"

		if [ "$SKIP_DISK_CREATE" = "false" ]; then
		# Create disk
		echo "=== Creating disk ==="
		%s
		%s
		else
		echo "=== SKIP disk creation (restart) ==="
		fi

		# Clean cloud-init instance state for cross-network recovery
		if [ "$CLEAN_CLOUD_INIT_STATE" = "true" ]; then
		echo "=== Cleaning cloud-init state from disk for cross-network recovery ==="
		RBD_DEV=$(rbd map "$DISK_PATH" 2>/dev/null) && {
			echo "RBD mapped to $RBD_DEV"
			virt-customize -a "$RBD_DEV" --run-command 'rm -rf /var/lib/cloud/instances/*' 2>&1 || true
			rbd unmap "$RBD_DEV" 2>/dev/null || true
			echo "Cloud-init state cleanup done"
		} || {
			echo "WARNING: rbd map failed, cloud-init may not reconfigure network"
		}
		fi

		# Cloud-init ISO generation (independent of disk creation)
		if [ "$SKIP_CLOUD_INIT" = "false" ]; then
		echo "=== Creating cloud-init ISO ==="
		CI_DIR=$(mktemp -d)
		cat > "$CI_DIR/user-data" <<-'CI_USER_DATA_EOF'
		%s
		CI_USER_DATA_EOF
		cat > "$CI_DIR/meta-data" <<-'CI_META_DATA_EOF'
		%s
		CI_META_DATA_EOF
		%s
		rm -rf "$CI_DIR"
		else
		echo "=== SKIP cloud-init ==="
		fi

		# Write env file for start-vm task
		echo "=== Writing env file ==="
		cat > "$TASK_DIR/vm.env" <<-ENVFILE
		DISK_PATH=$DISK_PATH
		ISO_PATH=$ISO_PATH
		BRIDGE=$BRIDGE
		VM_NAME=$VM_NAME
		LIBVIRT_NAME=$LIBVIRT_NAME
		SKIP_DISK_CREATE=$SKIP_DISK_CREATE
		SKIP_CLOUD_INIT=$SKIP_CLOUD_INIT
		DATA_DISK_COUNT=%d%s
		ENVFILE

		echo "=== Prepare done ==="`,
		diskPath,
		isoPath,
		params.DiskSizeGB,
		bridge,
		params.Hostname,
		libvirtName,
		skipFlag,
		skipCloudInit,
		cleanCloudInitState,
		// nwfilter section
		nwfilterName,
		nwfilterName,
		nwfilterXML,
		nwfilterName,
		nwfilterName,
		nwfilterName,
		// disk creation
		diskCreateSnippet,
		dataDiskCreateSnippet,
		// cloud-init data
		params.CloudInitUserData,
		params.CloudInitMetaData,
		// network-config ISO snippet
		networkConfigSnippet,
		// data disk env
		len(params.DataDisks),
		dataDiskEnvLines,
	)


	return &api.Task{
		Name:   "prepare-vm",
		Driver: "raw_exec",
		Config: map[string]interface{}{
			"command": "/bin/bash",
			"args":    []string{"-c", script},
		},
		Lifecycle: &api.TaskLifecycle{
			Hook:    "prestart",
			Sidecar: false,
		},
		Resources: &api.Resources{
			CPU:      intPtr(200),
			MemoryMB: intPtr(256),
		},
	}
}

// buildStartVMTask creates the main task that:
// 1. Reads vm.env from prepare task
// 2. Writes libvirt XML
// 3. Defines and starts VM via virsh
// 4. Monitors VM state in a loop
func buildStartVMTask(params *VMJobParams) *api.Task {
	libvirtName := params.LibvirtName
	isoPath := ""
	if !params.IsRestart || params.CloudInitUserData != "" || params.CloudInitNetworkConfig != "" {
		isoPath = fmt.Sprintf("/opt/nomad/virt/cloud-init-%s.iso", libvirtName)
	}

	// Compute disk path (must match prepare task)
	var diskPath string
	if params.StorageType == "ceph-rbd" {
		cephCfg := config.C.Ceph
		diskPath = fmt.Sprintf("%s/libvirt-%s", cephCfg.PoolName, libvirtName)
	} else {
		diskPath = fmt.Sprintf("/opt/nomad/virt/%s.img", libvirtName)
	}

	// Compute nwfilter name for this project+subnet (must match prepare task's nwfilter)
	nwfilterName, _ := buildProjectNwfilterXML(params.ProjectID, params.Subnet, params.Gateway)

	// Compute data disk paths (must match prepare task)
	var dataDisks []DataDiskParams
	for i, dd := range params.DataDisks {
		ddPath := dd.DiskPath
		if ddPath == "" {
			if dd.StorageType == "ceph-rbd" {
				cephCfg := config.C.Ceph
				ddPath = fmt.Sprintf("%s/libvirt-%s-%s", cephCfg.PoolName, libvirtName, dd.Device)
			} else {
				ddPath = fmt.Sprintf("/opt/nomad/virt/%s-%s.img", libvirtName, dd.Device)
			}
			params.DataDisks[i].DiskPath = ddPath
		}
		dataDisks = append(dataDisks, DataDiskParams{
			StorageType: dd.StorageType,
			SizeGB:      dd.SizeGB,
			Device:      dd.Device,
			DiskPath:    ddPath,
		})
	}

	// Generate libvirt XML in Go (with project nwfilter, storage type, and data disks)
	libvirtXML := buildX86LibvirtXML(libvirtName, params.MemoryMB, params.CPU, diskPath, isoPath, params.ProjectID, params.MACAddress, params.NetworkName, nwfilterName, params.StorageType, dataDisks)

	script := fmt.Sprintf(`#!/bin/bash
	set -euo pipefail
	export LANG=C

	LIBVIRT_NAME="%s"

	# Cleanup handler: destroy VM when Nomad stops the job
	cleanup() {
	    echo "=== Received signal, shutting down VM $LIBVIRT_NAME ==="
	    virsh -c qemu:///system shutdown "$LIBVIRT_NAME" 2>/dev/null || true
	    for i in $(seq 1 30); do
	        STATE=$(virsh -c qemu:///system domstate "$LIBVIRT_NAME" 2>/dev/null || echo "gone")
	        if [ "$STATE" = "shut off" ] || [ "$STATE" = "gone" ]; then
	            echo "=== VM $LIBVIRT_NAME stopped gracefully ==="
	            exit 0
	        fi
	        sleep 1
	    done
	    echo "=== Force destroying VM $LIBVIRT_NAME ==="
	    virsh -c qemu:///system destroy "$LIBVIRT_NAME" 2>/dev/null || true
	    exit 0
	}
	trap cleanup SIGTERM SIGINT SIGHUP

	# Use NOMAD_ALLOC_DIR (shared across tasks) for runtime vars
	TASK_DIR="$${NOMAD_ALLOC_DIR}"

	# Wait for env file from prepare task
	for i in $(seq 1 60); do
	    [ -f "$TASK_DIR/vm.env" ] && break
	    sleep 1
	done
	source "$TASK_DIR/vm.env"

	echo "=== Starting VM: $LIBVIRT_NAME ==="

	# Clean up stale VM if exists
	if virsh -c qemu:///system dominfo "$LIBVIRT_NAME" >/dev/null 2>&1; then
	    echo "=== Destroying existing VM ==="
	    virsh -c qemu:///system destroy "$LIBVIRT_NAME" 2>/dev/null || true
	    virsh -c qemu:///system undefine "$LIBVIRT_NAME" 2>/dev/null || true
	    sleep 2
	fi

	# Write libvirt XML
	XML_FILE="$TASK_DIR/vm.xml"
	cat > "$XML_FILE" <<'XMLEOF'
%s
XMLEOF

	# Define and start VM
	echo "=== Defining VM ==="
	virsh -c qemu:///system define "$XML_FILE"
	echo "=== Starting VM ==="
	virsh -c qemu:///system start "$LIBVIRT_NAME"
	echo "=== VM started, monitoring ==="

	# Monitor loop - keep task alive while VM runs
	while true; do
	    STATE=$(virsh -c qemu:///system domstate "$LIBVIRT_NAME" 2>/dev/null || echo "error")
	    if [ "$STATE" = "shut off" ] || [ "$STATE" = "error" ]; then
	        echo "VM $LIBVIRT_NAME is $STATE, exiting"
	        exit 1
	    fi
	    sleep 30
	done`,
		libvirtName,
		libvirtXML,
	)
	return &api.Task{
		Name:   "start-vm",
		Driver: "raw_exec",
		Config: map[string]interface{}{
			"command": "/bin/bash",
			"args":    []string{"-c", script},
		},
		Resources: &api.Resources{
			CPU:      intPtr(params.CPU * 1000),
			MemoryMB: intPtr(params.MemoryMB + 512),
		},
		KillTimeout: timePtr(60 * time.Second),
	}
}

// buildHealthCheckTask creates a poststart sidecar that monitors VM state
func buildHealthCheckTask(params *VMJobParams) *api.Task {
	libvirtName := params.LibvirtName
	script := fmt.Sprintf(`#!/bin/bash
	set -euo pipefail
	export LANG=C

	LIBVIRT_NAME="%s"

	# Wait for VM to be defined (up to 120 seconds)
	for i in $(seq 1 120); do
	    STATE=$(virsh -c qemu:///system domstate "$LIBVIRT_NAME" 2>/dev/null || echo "not_found")
	    [ "$STATE" != "not_found" ] && break
	    sleep 1
	done

	# Health check loop
	while true; do
	    STATE=$(virsh -c qemu:///system domstate "$LIBVIRT_NAME" 2>/dev/null || echo "not_found")
	    echo "$(date): VM $LIBVIRT_NAME state=$STATE"
	    if [ "$STATE" = "not_found" ]; then
	        echo "VM not found, exiting"
	        exit 1
	    fi
	    sleep 60
	done`,
		libvirtName,
	)
	return &api.Task{
		Name:   "vm-health-check",
		Driver: "raw_exec",
		Config: map[string]interface{}{
			"command": "/bin/bash",
			"args":    []string{"-c", script},
		},
		Lifecycle: &api.TaskLifecycle{
			Hook:    "poststart",
			Sidecar: true,
		},
		Resources: &api.Resources{
			CPU:      intPtr(100),
			MemoryMB: intPtr(64),
		},
	}
}

// parseSubnetForNwfilter converts "192.168.150.1/255.255.255.0" or "192.168.122.0/24"
// into network address and mask bits for nwfilter.
func parseSubnetForNwfilter(subnet string) (networkAddr string, maskBits int) {
	parts := strings.SplitN(subnet, "/", 2)
	if len(parts) != 2 {
		return "192.168.122.0", 24
	}
	ip := net.ParseIP(parts[0])
	if ip == nil {
		return "192.168.122.0", 24
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return "192.168.122.0", 24
	}
	var mask net.IPMask
	if strings.Contains(parts[1], ".") {
		maskIP := net.ParseIP(parts[1])
		if maskIP == nil {
			return "192.168.122.0", 24
		}
		m4 := maskIP.To4()
		mask = net.IPv4Mask(m4[0], m4[1], m4[2], m4[3])
	} else {
		bits, err := strconv.Atoi(parts[1])
		if err != nil {
			return "192.168.122.0", 24
		}
		mask = net.CIDRMask(bits, 32)
	}
	ones, _ := mask.Size()
	networkIP := ip4.Mask(mask)
	return networkIP.String(), ones
}

// buildProjectNwfilterXML generates nwfilter XML for project-based VM isolation.
// nwfilter name is unique per project-per-subnet to handle multi-network projects.
// Returns (nwfilterName, nwfilterXML).
func buildProjectNwfilterXML(projectID uint, subnet string, gateway string) (string, string) {
	macByte3 := (projectID >> 8) & 0xff
	macByte4 := projectID & 0xff

	networkAddr, maskBits := parseSubnetForNwfilter(subnet)

	// Unique nwfilter name: proj-{projectID}-{networkAddr with dots replaced}
	subnetTag := strings.ReplaceAll(networkAddr, ".", "-")
	filterName := fmt.Sprintf("proj-%d-%s", projectID, subnetTag)

	// Gateway allow rules (dynamic)
	var gatewayRules string
	if gateway != "" {
		gatewayRules = fmt.Sprintf(`  <rule action='accept' direction='out' priority='200'>
    <ip dstipaddr='%s'/>
  </rule>
  <rule action='accept' direction='in' priority='200'>
    <ip srcipaddr='%s'/>
  </rule>
`, gateway, gateway)
	}

	xml := fmt.Sprintf(`<filter name='%s' chain='ipv4' priority='-700'>
  <rule action='accept' direction='out' priority='100'>
    <udp srcporteq='68' dstporteq='67'/>
  </rule>
  <rule action='accept' direction='in' priority='100'>
    <udp srcporteq='67' dstporteq='68'/>
  </rule>
  <rule action='accept' direction='out' priority='150'>
    <udp dstporteq='53'/>
  </rule>
  <rule action='accept' direction='out' priority='150'>
    <tcp dstporteq='53'/>
  </rule>
%s  <rule action='accept' direction='in' priority='250'>
    <mac srcmacaddr='52:54:00:%02x:%02x:00' srcmacmask='ff:ff:ff:ff:ff:00'/>
  </rule>
  <rule action='accept' direction='out' priority='250'>
    <mac dstmacaddr='52:54:00:%02x:%02x:00' dstmacmask='ff:ff:ff:ff:ff:00'/>
  </rule>
  <rule action='drop' direction='out' priority='300'>
    <ip dstipaddr='%s' dstipmask='%d'/>
  </rule>
  <rule action='drop' direction='in' priority='300'>
    <ip srcipaddr='%s' srcipmask='%d'/>
  </rule>
  <rule action='accept' direction='out' priority='400'/>
  <rule action='accept' direction='in' priority='450'/>
</filter>`,
		filterName,
		gatewayRules,
		macByte3, macByte4,
		macByte3, macByte4,
		networkAddr, maskBits,
		networkAddr, maskBits,
	)

	return filterName, xml
}

// buildX86LibvirtXML generates libvirt XML for x86_64 KVM VMs
// with project-based nwfilter for network isolation and optional data disks
func buildX86LibvirtXML(name string, memoryMB int, cpu int, diskPath string, cloudInitISO string, projectID uint, macAddress string, networkName string, nwfilterName string, storageType string, dataDisks []DataDiskParams) string {
	memoryKiB := memoryMB * 1024

	// Always use libvirt network mode (not raw bridge), so libvirt manages the bridge
	if networkName == "" {
		networkName = "default"
	}
	sourceXML := fmt.Sprintf("<source network='%s'/>", networkName)

	// Build network interface with MAC address and project nwfilter
	var interfaceXML string
	if macAddress != "" && projectID > 0 {
		interfaceXML = fmt.Sprintf(`    <interface type='network'>
      %s
      <mac address='%s'/>
      <model type='virtio'/>
      <filterref filter='%s'/>
    </interface>`, sourceXML, macAddress, nwfilterName)
	} else {
		interfaceXML = fmt.Sprintf(`    <interface type='network'>
      %s
      <model type='virtio'/>
    </interface>`, sourceXML)
	}

	// Build system disk XML based on storage type
	var diskXML string
	if storageType == "ceph-rbd" {
		// Ceph RBD: network block device
		cephCfg := config.C.Ceph
		monHostList := strings.Split(cephCfg.MonHost, ",")
		var hostEntries strings.Builder
		for _, h := range monHostList {
			h = strings.TrimSpace(h)
			if h != "" {
				hostEntries.WriteString(fmt.Sprintf("\n        <host name='%s' port='6789'/>", h))
			}
		}
		diskXML = fmt.Sprintf(`    <disk type='network' device='disk'>
      <driver name='qemu' type='raw' cache='writeback' discard='unmap'/>
      <source protocol='rbd' name='%s'>%s
      </source>
      <auth username='%s'>
        <secret type='ceph' uuid='%s'/>
      </auth>
      <target dev='vda' bus='virtio'/>
    </disk>`, diskPath, hostEntries.String(), cephCfg.UserID, cephCfg.SecretUUID)
	} else {
		// Local qcow2 file
		diskXML = fmt.Sprintf(`    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' cache='writeback'/>
      <source file='%s'/>
      <target dev='vda' bus='virtio'/>
    </disk>`, diskPath)
	}

	// Build data disk XML elements
	var dataDiskXML string
	for _, dd := range dataDisks {
		if dd.StorageType == "ceph-rbd" {
			cephCfg := config.C.Ceph
			monHostList := strings.Split(cephCfg.MonHost, ",")
			var hostEntries strings.Builder
			for _, h := range monHostList {
				h = strings.TrimSpace(h)
				if h != "" {
					hostEntries.WriteString(fmt.Sprintf("\n        <host name='%s' port='6789'/>", h))
				}
			}
			dataDiskXML += fmt.Sprintf(`    <disk type='network' device='disk'>
      <driver name='qemu' type='raw' cache='writeback' discard='unmap'/>
      <source protocol='rbd' name='%s'>%s
      </source>
      <auth username='%s'>
        <secret type='ceph' uuid='%s'/>
      </auth>
      <target dev='%s' bus='virtio'/>
    </disk>
`, dd.DiskPath, hostEntries.String(), cephCfg.UserID, cephCfg.SecretUUID, dd.Device)
		} else {
			dataDiskXML += fmt.Sprintf(`    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' cache='writeback'/>
      <source file='%s'/>
      <target dev='%s' bus='virtio'/>
    </disk>
`, dd.DiskPath, dd.Device)
		}
	}

	// Build cloud-init cdrom XML (only if cloud-init ISO path is provided)
	var cloudInitCDROMXML string
	if cloudInitISO != "" {
		cloudInitCDROMXML = fmt.Sprintf(`    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='sda' bus='sata'/>
      <readonly/>
    </disk>
`, cloudInitISO)
	}

	return fmt.Sprintf(`<domain type='kvm'>
  <name>%s</name>
  <memory unit='KiB'>%d</memory>
  <currentMemory unit='KiB'>%d</currentMemory>
  <vcpu placement='static'>%d</vcpu>
  <os>
    <type arch='x86_64' machine='pc-i440fx-8.2'>hvm</type>
    <boot dev='hd'/>
  </os>
  <features>
    <acpi/>
    <apic/>
    <vmport state='off'/>
  </features>
  <cpu mode='host-passthrough'/>
  <clock offset='utc'/>
  <on_poweroff>destroy</on_poweroff>
  <on_reboot>restart</on_reboot>
  <on_crash>destroy</on_crash>
  <pm>
    <suspend-to-mem enabled='no'/>
    <suspend-to-disk enabled='no'/>
  </pm>
  <devices>
    <emulator>/usr/libexec/qemu-kvm</emulator>
%s
%s
%s
%s
    <serial type='pty'>
      <target type='isa-serial' port='0'/>
    </serial>
    <console type='pty'>
      <target type='serial' port='0'/>
    </console>
    <input type='keyboard' bus='virtio'/>
    <input type='tablet' bus='virtio'/>
    <video>
      <model type='virtio'/>
    </video>
    <sound model='ich6'/>
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0'/>
    <channel type='unix'>
      <source mode='bind' path='/var/lib/libvirt/qemu/channel/target/%s.agent'/>
      <target type='virtio' name='org.qemu.guest_agent.0'/>
    </channel>
    <memballoon model='virtio'/>
    <rng model='virtio'>
      <backend model='random'>/dev/urandom</backend>
    </rng>
  </devices>
</domain>`,
		name, memoryKiB, memoryKiB, cpu,
		diskXML,
		dataDiskXML,
		cloudInitCDROMXML,
		interfaceXML,
		name,
	)
}

// isRBDPath checks if the given path is an RBD identifier (pool/image or pool/image@snap)
// rather than a local file path.
func isRBDPath(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasPrefix(path, "/") {
		return false
	}
	if strings.Contains(path, "@") {
		return true
	}
	if strings.Contains(path, "/") && !strings.Contains(path, ".") {
		return true
	}
	return false
}

// Helper functions for Nomad API pointer types
func intPtr(i int) *int                    { return &i }
func strPtr(s string) *string              { return &s }
func timePtr(d time.Duration) *time.Duration { return &d }

// boolToStr converts bool to shell string
func boolToStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// RebuildVMJob creates a Nomad job for an existing stopped VM (restart with current specs).
// Unlike initial creation, it skips disk creation and cloud-init since they already exist on the node.
func RebuildVMJob(vm *models.VM, subnet, gateway, networkName string) (*api.Job, error) {
	nomadNodeName := vm.NodeName

	params := &VMJobParams{
		JobID:       vm.NomadJobID,
		LibvirtName: vm.LibvirtName,
		Hostname:    vm.Hostname,
		CPU:         vm.CPU,
		MemoryMB:    vm.Memory,
		DiskSizeGB:  vm.DiskSize / 1024, // MB to GB
		StorageType: vm.StorageType,
		NetworkMode: vm.NetworkMode,
		Bridge:      vm.Bridge,
		NetworkName: networkName,
		PreferNode:  nomadNodeName,
		ProjectID:   vm.ProjectID,
		MACAddress:  vm.MACAddress,
		Subnet:      subnet,
		Gateway:     gateway,
		IsRestart:      true,
		SkipDiskCreate: true,
	}

	return BuildVMJob(params)
}
