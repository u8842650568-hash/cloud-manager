package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Handler holds dependencies for HTTP handlers
type Handler struct {
	config  *Config
	libvirt *LibvirtService
}

// JSON response helpers

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeOK(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, data)
}

// Health check
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	// Check libvirt connectivity
	libvirtOK := true
	if _, err := h.libvirt.runCommand("list", "--name"); err != nil {
		libvirtOK = false
	}
	writeOK(w, map[string]interface{}{
		"node_name":     h.config.NodeName,
		"libvirt_status": libvirtOK,
		"status":        "ok",
	})
}

// VM operations

func (h *Handler) VMDefine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		XML string `json:"xml"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.XML == "" {
		writeError(w, http.StatusBadRequest, "xml is required")
		return
	}
	if err := h.libvirt.DefineVM(req.XML); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "defined"})
}

func (h *Handler) VMStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.StartVM(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "started"})
}

func (h *Handler) VMStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.StopVM(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "stopped"})
}

func (h *Handler) VMForceStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.ForceStopVM(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "force_stopped"})
}

func (h *Handler) VMRestart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.RestartVM(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "restarted"})
}

func (h *Handler) VMUndefine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.DeleteVM(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "undefined"})
}


// VMDeleteDisk deletes a disk file on the node
func (h *Handler) VMDeleteDisk(w http.ResponseWriter, r *http.Request) {
	req := struct {
		Path string `json:"path"`
	}{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		writeError(w, http.StatusBadRequest, "missing path")
		return
	}
	if err := os.Remove(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, "delete disk failed: "+err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "deleted", "path": req.Path})
}

func (h *Handler) VMList(w http.ResponseWriter, r *http.Request) {
	vms, err := h.libvirt.ListVMs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"vms": vms})
}

func (h *Handler) VMInfo(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "name parameter required")
		return
	}
	info, err := h.libvirt.GetVMInfo(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeOK(w, info)
}

func (h *Handler) VNCAddress(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "name parameter required")
		return
	}
	host, port, err := h.libvirt.GetVNCAddress(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"host": host, "port": port})
}

func (h *Handler) VMIPAddress(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "name parameter required")
		return
	}
	ip, err := h.libvirt.GetVMIPAddress(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"ip": ip})
}

func (h *Handler) VNCEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.EnableVNC(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "vnc_enabled"})
}

func (h *Handler) VNCCheck(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "name parameter required")
		return
	}
	hasVNC, err := h.libvirt.HasVNC(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]bool{"has_vnc": hasVNC})
}

// Snapshot operations

func (h *Handler) SnapshotCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName      string `json:"vm_name"`
		SnapName    string `json:"snap_name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.CreateSnapshot(req.VMName, req.SnapName, req.Description); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "created"})
}

func (h *Handler) SnapshotList(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "name parameter required")
		return
	}
	snapshots, err := h.libvirt.ListSnapshots(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"snapshots": snapshots})
}

func (h *Handler) SnapshotDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName   string `json:"vm_name"`
		SnapName string `json:"snap_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.DeleteSnapshot(req.VMName, req.SnapName); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "deleted"})
}

func (h *Handler) SnapshotRevert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName   string `json:"vm_name"`
		SnapName string `json:"snap_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.RevertSnapshot(req.VMName, req.SnapName); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "reverted"})
}

// RBD Snapshot operations

func (h *Handler) RBDSnapCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDPath  string `json:"rbd_path"`
		SnapName string `json:"snap_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDPath == "" || req.SnapName == "" {
		writeError(w, http.StatusBadRequest, "rbd_path and snap_name required")
		return
	}
	snapSpec := fmt.Sprintf("%s@%s", req.RBDPath, req.SnapName)
	// rbd snap create
	cmd := exec.Command("rbd", "snap", "create", snapSpec)
	if output, err := cmd.CombinedOutput(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("rbd snap create failed: %s: %s", string(output), err))
		return
	}
	// rbd snap protect (best-effort)
	cmd = exec.Command("rbd", "snap", "protect", snapSpec)
	cmd.CombinedOutput()
	writeOK(w, map[string]string{"status": "created"})
}

func (h *Handler) RBDSnapDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDPath  string `json:"rbd_path"`
		SnapName string `json:"snap_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDPath == "" || req.SnapName == "" {
		writeError(w, http.StatusBadRequest, "rbd_path and snap_name required")
		return
	}
	snapSpec := fmt.Sprintf("%s@%s", req.RBDPath, req.SnapName)
	// unprotect (ignore error if not protected)
	exec.Command("rbd", "snap", "unprotect", snapSpec).CombinedOutput()
	// rbd snap rm
	cmd := exec.Command("rbd", "snap", "rm", snapSpec)
	if output, err := cmd.CombinedOutput(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("rbd snap rm failed: %s: %s", string(output), err))
		return
	}
	writeOK(w, map[string]string{"status": "deleted"})
}

func (h *Handler) RBDSnapRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDPath  string `json:"rbd_path"`
		SnapName string `json:"snap_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDPath == "" || req.SnapName == "" {
		writeError(w, http.StatusBadRequest, "rbd_path and snap_name required")
		return
	}
	snapSpec := fmt.Sprintf("%s@%s", req.RBDPath, req.SnapName)
	cmd := exec.Command("rbd", "snap", "rollback", snapSpec)
	if output, err := cmd.CombinedOutput(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("rbd snap rollback failed: %s: %s", string(output), err))
		return
	}
	writeOK(w, map[string]string{"status": "rolled back"})
}

// --- VM Suspend/Resume ---

func (h *Handler) VMSuspend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName string `json:"vm_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.SuspendVM(req.VMName); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "suspended"})
}

func (h *Handler) VMResume(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName string `json:"vm_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.libvirt.ResumeVM(req.VMName); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "resumed"})
}

// --- Local Snapshot → Ceph Backup ---

func (h *Handler) LocalSnapCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LibvirtName  string `json:"libvirt_name"`
		DiskPath     string `json:"disk_path"`
		RBDImagePath string `json:"rbd_image_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.DiskPath == "" || req.RBDImagePath == "" {
		writeError(w, http.StatusBadRequest, "disk_path and rbd_image_path required")
		return
	}

	// Suspend VM for data consistency
	if req.LibvirtName != "" {
		if err := h.libvirt.SuspendVM(req.LibvirtName); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("suspend VM failed: %s", err))
			return
		}
	}

	// qemu-img convert qcow2 → raw (-U allows reading while QEMU holds the lock)
	tmpRaw := fmt.Sprintf("/tmp/localsnap-%d.raw", time.Now().UnixNano())
	cmd := exec.Command("qemu-img", "convert", "-U", "-f", "qcow2", "-O", "raw", req.DiskPath, tmpRaw)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmpRaw)
		if req.LibvirtName != "" {
			h.libvirt.ResumeVM(req.LibvirtName)
		}
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("qemu-img convert failed: %s: %s", string(output), err))
		return
	}

	// rbd import raw → Ceph
	cmd = exec.Command("rbd", "import", tmpRaw, req.RBDImagePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmpRaw)
		if req.LibvirtName != "" {
			h.libvirt.ResumeVM(req.LibvirtName)
		}
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("rbd import failed: %s: %s", string(output), err))
		return
	}
	os.Remove(tmpRaw)

	// Resume VM
	if req.LibvirtName != "" {
		h.libvirt.ResumeVM(req.LibvirtName)
	}

	writeOK(w, map[string]string{"status": "created"})
}

func (h *Handler) LocalSnapDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDImagePath string `json:"rbd_image_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDImagePath == "" {
		writeError(w, http.StatusBadRequest, "rbd_image_path required")
		return
	}
	cmd := exec.Command("rbd", "rm", req.RBDImagePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("rbd rm failed: %s: %s", string(output), err))
		return
	}
	writeOK(w, map[string]string{"status": "deleted"})
}

func (h *Handler) LocalSnapRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDImagePath string `json:"rbd_image_path"`
		DiskPath     string `json:"disk_path"`
		LibvirtName  string `json:"libvirt_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDImagePath == "" || req.DiskPath == "" {
		writeError(w, http.StatusBadRequest, "rbd_image_path and disk_path required")
		return
	}

	// rbd export Ceph → raw
	tmpRaw := fmt.Sprintf("/tmp/localsnap-restore-%d.raw", time.Now().UnixNano())
	cmd := exec.Command("rbd", "export", req.RBDImagePath, tmpRaw)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmpRaw)
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("rbd export failed: %s: %s", string(output), err))
		return
	}

	// qemu-img convert raw → qcow2
	newDisk := req.DiskPath + ".new"
	cmd = exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", tmpRaw, newDisk)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmpRaw)
		os.Remove(newDisk)
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("qemu-img convert failed: %s: %s", string(output), err))
		return
	}
	os.Remove(tmpRaw)

	// Replace original disk
	if err := os.Rename(newDisk, req.DiskPath); err != nil {
		os.Remove(newDisk)
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("replace disk failed: %s", err))
		return
	}

	writeOK(w, map[string]string{"status": "rolled back"})
}

// Disk operations

func (h *Handler) DiskCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path        string `json:"path"`
		BackingFile string `json:"backing_file"`
		SizeGB      int    `json:"size_gb"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Path == "" || req.SizeGB <= 0 {
		writeError(w, http.StatusBadRequest, "path and size_gb required")
		return
	}
	if err := createDisk(req.Path, req.BackingFile, req.SizeGB); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "created", "path": req.Path})
}

func (h *Handler) DiskDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := deleteDisk(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "deleted"})
}

func (h *Handler) DiskInfo(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "path parameter required")
		return
	}
	info, err := getDiskInfoJSON(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, info)
}

// RBDDiskDelete deletes a Ceph RBD image
func (h *Handler) RBDDiskDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PoolImage string `json:"pool_image"` // e.g. "rbdpool/libvirt-vm01"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.PoolImage == "" {
		writeError(w, http.StatusBadRequest, "pool_image required")
		return
	}
	if err := deleteRBDDisk(req.PoolImage); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "deleted"})
}

// DiskHotAttach hot-attaches a disk to a running VM
func (h *Handler) DiskHotAttach(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName        string `json:"vm_name"`
		DiskPath      string `json:"disk_path"`       // local disk path
		Device        string `json:"device"`           // vdb, vdc, vdd
		StorageType   string `json:"storage_type"`     // local or ceph-rbd
		CephPoolImage string `json:"ceph_pool_image"`  // e.g. rbdpool/libvirt-xxx
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.VMName == "" || req.Device == "" {
		writeError(w, http.StatusBadRequest, "vm_name and device required")
		return
	}
	if err := hotAttachDisk(req.VMName, req.DiskPath, req.Device, req.StorageType, req.CephPoolImage); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "attached", "device": req.Device})
}

// DiskHotDetach hot-detaches a disk from a running VM
func (h *Handler) DiskHotDetach(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName string `json:"vm_name"`
		Device string `json:"device"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.VMName == "" || req.Device == "" {
		writeError(w, http.StatusBadRequest, "vm_name and device required")
		return
	}
	if err := hotDetachDisk(req.VMName, req.Device); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "detached", "device": req.Device})
}

// DiskResize resizes a disk and notifies the VM
func (h *Handler) DiskResize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName        string `json:"vm_name"`
		DiskPath      string `json:"disk_path"`
		SizeGB        int    `json:"size_gb"`
		StorageType   string `json:"storage_type"`
		CephPoolImage string `json:"ceph_pool_image"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.VMName == "" || req.SizeGB <= 0 {
		writeError(w, http.StatusBadRequest, "vm_name and size_gb required")
		return
	}
	// Resize underlying storage
	if req.StorageType == "ceph-rbd" && req.CephPoolImage != "" {
		if err := resizeRBDDisk(req.CephPoolImage, req.SizeGB); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if req.DiskPath != "" {
		if err := resizeLocalDisk(req.DiskPath, req.SizeGB); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	// Notify running VM of size change (skip if VM is stopped)
	if req.VMName != "" {
		blockPath := req.DiskPath
		if req.StorageType == "ceph-rbd" {
			blockPath = fmt.Sprintf("rbd:%s", req.CephPoolImage)
		}
		if blockPath != "" {
			if err := blockResizeVM(req.VMName, blockPath, req.SizeGB); err != nil {
				// blockresize failure is non-fatal - VM will see new size on next boot
				fmt.Fprintf(os.Stderr, "Warning: blockresize failed (VM may be stopped): %v\n", err)
			}
		}
	}
	writeOK(w, map[string]interface{}{"status": "resized", "size_gb": req.SizeGB})
}

// DiskRBDCreate creates a Ceph RBD image
func (h *Handler) DiskRBDCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PoolImage string `json:"pool_image"` // e.g. "rbdpool/libvirt-xxx"
		SizeGB    int    `json:"size_gb"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.PoolImage == "" || req.SizeGB <= 0 {
		writeError(w, http.StatusBadRequest, "pool_image and size_gb required")
		return
	}
	if err := createRBDDisk(req.PoolImage, req.SizeGB); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "created", "pool_image": req.PoolImage})
}

// Cloud-init

func (h *Handler) CloudInitGenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LibvirtName string `json:"libvirt_name"`
		UserData    string `json:"user_data"`
		MetaData    string `json:"meta_data"`
		OutputPath  string `json:"output_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.OutputPath == "" {
		req.OutputPath = fmt.Sprintf("/var/lib/libvirt/images/cloud-init-%s.iso", req.LibvirtName)
	}
	if err := generateCloudInitISO(req.LibvirtName, req.UserData, req.MetaData, req.OutputPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "generated", "path": req.OutputPath})
}

// Images

func (h *Handler) ImagesList(w http.ResponseWriter, r *http.Request) {
	images, err := listImages()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"images": images})
}

// Node info

func (h *Handler) NodeInfo(w http.ResponseWriter, r *http.Request) {
	hostname, _ := os.Hostname()
	info := map[string]interface{}{
		"node_name": h.config.NodeName,
		"hostname":  hostname,
	}

	// Get CPU count
	if output, err := exec.Command("nproc").Output(); err == nil {
		info["cpu_count"] = strings.TrimSpace(string(output))
	}

	// Get memory info
	if output, err := exec.Command("free", "-m").Output(); err == nil {
		lines := strings.Split(string(output), "\n")
		if len(lines) >= 2 {
			fields := strings.Fields(lines[1])
			if len(fields) >= 2 {
				info["memory_total_mb"] = fields[1]
			}
		}
	}

	// Get disk info for images directory
	if stat, err := exec.Command("df", "-h", "/var/lib/libvirt/images").Output(); err == nil {
		lines := strings.Split(string(stat), "\n")
		if len(lines) >= 2 {
			info["disk_info"] = strings.TrimSpace(lines[1])
		}
	}

	writeOK(w, info)
}

// VNC WebSocket stream - delegates to VNCStreamProxy in vnc.go
func (h *Handler) VNCStream(w http.ResponseWriter, r *http.Request) {
	VNCStreamProxy(w, r, h.libvirt)
}

// --- Network Management ---

// NetworkList returns all libvirt networks on this node
func (h *Handler) NetworkList(w http.ResponseWriter, r *http.Request) {
	cmd := exec.Command("virsh", "net-list", "--all", "--name")
	output, err := cmd.Output()
	if err != nil {
		writeError(w, 500, "failed to list networks: "+err.Error())
		return
	}

	type NetDetail struct {
		Name       string `json:"name"`
		BridgeName string `json:"bridge_name"`
		Status     string `json:"status"`
		AutoStart  bool   `json:"auto_start"`
		Gateway    string `json:"gateway"`
		Netmask    string `json:"netmask"`
		DHCPStart  string `json:"dhcp_start"`
		DHCEnd     string `json:"dhcp_end"`
	}

	var networks []NetDetail
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}

		detail := NetDetail{Name: name}

		// Get network info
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
					detail.BridgeName = val
				case "Active":
					if val == "yes" {
						detail.Status = "active"
					} else {
						detail.Status = "inactive"
					}
				case "Autostart":
					detail.AutoStart = val == "yes"
				}
			}
		}

		// Get DHCP info from dumpxml
		xmlCmd := exec.Command("virsh", "net-dumpxml", name)
			xmlCmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
		xmlOutput, err := xmlCmd.Output()
		if err == nil {
			// Extract gateway and netmask from <ip> element only
			// Must search within <ip> context because <mac address=...> appears first
			xmlStr := string(xmlOutput)
			if ipIdx := strings.Index(xmlStr, "<ip "); ipIdx != -1 {
				ipPart := xmlStr[ipIdx:]
				if idx := strings.Index(ipPart, "address="); idx != -1 {
					sub := ipPart[idx+8:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							detail.Gateway = sub[1 : end+1]
						}
					}
				}
				if idx := strings.Index(ipPart, "netmask="); idx != -1 {
					sub := ipPart[idx+8:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							detail.Netmask = sub[1 : end+1]
						}
					}
				}
			}
			// Extract DHCP range from <range> element
			if dhcpIdx := strings.Index(xmlStr, "<range "); dhcpIdx != -1 {
				dhcpPart := xmlStr[dhcpIdx:]
				if idx := strings.Index(dhcpPart, "start="); idx != -1 {
					sub := dhcpPart[idx+6:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							detail.DHCPStart = sub[1 : end+1]
						}
					}
				}
				if idx := strings.Index(dhcpPart, "end="); idx != -1 {
					sub := dhcpPart[idx+4:]
					if len(sub) > 0 {
						quote := string(sub[0])
						if end := strings.Index(sub[1:], quote); end != -1 {
							detail.DHCEnd = sub[1 : end+1]
						}
					}
				}
			}
		}

		networks = append(networks, detail)
	}

	if networks == nil {
		networks = []NetDetail{}
	}
	writeOK(w, networks)
}

// NetworkCreate creates a libvirt network from XML
func (h *Handler) NetworkCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		XML  string `json:"xml"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "invalid request: "+err.Error())
		return
	}

	if req.XML == "" || req.Name == "" {
		writeError(w, 400, "xml and name are required")
		return
	}

	// Write XML to temp file
	tmpFile := fmt.Sprintf("/tmp/network-%s.xml", req.Name)
	if err := os.WriteFile(tmpFile, []byte(req.XML), 0644); err != nil {
		writeError(w, 500, "failed to write temp file: "+err.Error())
		return
	}
	defer os.Remove(tmpFile)

	// Define network
	cmd := exec.Command("virsh", "net-define", tmpFile)
	if output, err := cmd.CombinedOutput(); err != nil {
		writeError(w, 500, "virsh net-define failed: "+strings.TrimSpace(string(output)))
		return
	}

	// Start network
	cmd = exec.Command("virsh", "net-start", req.Name)
	cmd.CombinedOutput() // best effort

	// Set autostart
	cmd = exec.Command("virsh", "net-autostart", req.Name)
	cmd.CombinedOutput() // best effort

	writeOK(w, map[string]string{"message": "network created successfully"})
}

// NetworkDelete deletes a libvirt network
func (h *Handler) NetworkDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "invalid request: "+err.Error())
		return
	}

	if req.Name == "" {
		writeError(w, 400, "name is required")
		return
	}

	// Stop network (ignore error if already stopped)
	exec.Command("virsh", "net-destroy", req.Name).CombinedOutput()

	// Undefine network
	cmd := exec.Command("virsh", "net-undefine", req.Name)
	if output, err := cmd.CombinedOutput(); err != nil {
		writeError(w, 500, "virsh net-undefine failed: "+strings.TrimSpace(string(output)))
		return
	}

	writeOK(w, map[string]string{"message": "network deleted successfully"})
}

// --- Port Forwarding (iptables-nft DNAT) ---
// Uses the existing iptables-nft nat/filter tables instead of a separate
// nft table, to avoid hook priority conflicts with firewalld + libvirt + Docker.

type portForwardRequest struct {
	Protocol     string `json:"protocol"`      // "tcp" or "udp"
	ExternalPort int    `json:"external_port"` // host port
	TargetIP     string `json:"target_ip"`     // VM IP
	InternalPort int    `json:"internal_port"` // VM port
}

// runCmd executes a command and ignores errors (best-effort for idempotent ops)
func runCmd(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	cmd.CombinedOutput()
}

func runCmdChecked(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s (%s)", name, strings.Join(args, " "), strings.TrimSpace(string(output)), err)
	}
	return nil
}

// iptListChain lists rules in an iptables chain
func iptListChain(table, chain string) string {
	cmd := exec.Command("iptables", "-t", table, "-L", chain, "-n", "--line-numbers")
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	output, _ := cmd.Output()
	return string(output)
}

// iptDeleteRuleByMatch finds and deletes iptables rules matching the substring.
// Deletes from highest line number to lowest to avoid renumbering issues.
func iptDeleteRuleByMatch(table, chain, matchStr string) {
	output := iptListChain(table, chain)
	type ruleEntry struct {
		num int
		str string
	}
	var matches []ruleEntry
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, matchStr) {
			fields := strings.Fields(line)
			if len(fields) > 0 {
				if n, err := strconv.Atoi(fields[0]); err == nil {
					matches = append(matches, ruleEntry{n, line})
				}
			}
		}
	}
	// Sort descending by line number so deletions don't shift remaining rules
	sort.Slice(matches, func(i, j int) bool { return matches[i].num > matches[j].num })
	for _, m := range matches {
		runCmd("iptables", "-t", table, "-D", chain, strconv.Itoa(m.num))
	}
}

// isPortInUse checks if a port is already in use on the host via ss
func isPortInUse(port int, protocol string) bool {
	protoFlag := "-tlnp"
	if protocol == "udp" {
		protoFlag = "-ulnp"
	}
	cmd := exec.Command("ss", protoFlag)
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	output, _ := cmd.Output()
	portStr := fmt.Sprintf(":%d ", port)
	portStrEOL := fmt.Sprintf(":%d\n", port)
	s := string(output)
	return strings.Contains(s, portStr) || strings.Contains(s, portStrEOL)
}

// hasOtherDNATForIP checks if there are other DNAT rules pointing to the same target IP
func hasOtherDNATForIP(targetIP string) bool {
	output := iptListChain("nat", "PREROUTING")
	return strings.Contains(output, "to:"+targetIP)
}

// PortForwardAdd adds an iptables DNAT rule for port forwarding
func (h *Handler) PortForwardAdd(w http.ResponseWriter, r *http.Request) {
	var req portForwardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Protocol == "" {
		req.Protocol = "tcp"
	}
	if req.ExternalPort <= 0 || req.InternalPort <= 0 || req.TargetIP == "" {
		writeError(w, http.StatusBadRequest, "external_port, internal_port and target_ip are required")
		return
	}

	// Check if external port is already in use on this host
	if isPortInUse(req.ExternalPort, req.Protocol) {
		writeError(w, http.StatusConflict,
			fmt.Sprintf("port %d/%s is already in use on this host", req.ExternalPort, req.Protocol))
		return
	}

	dest := fmt.Sprintf("%s:%d", req.TargetIP, req.InternalPort)

	// Clean up any stale DNAT rules for the same external port (different target).
	// This handles cases where a previous port forward was removed from the database
	// but the iptables rule was not cleaned up, causing duplicate rules.
	portMatch := fmt.Sprintf("dpt:%d ", req.ExternalPort)
	iptDeleteRuleByMatch("nat", "PREROUTING", portMatch)

	// Add DNAT rule (idempotent: check first)
	prerouting := iptListChain("nat", "PREROUTING")
	dnatMatch := fmt.Sprintf("dpt:%d to:%s", req.ExternalPort, dest)
	if !strings.Contains(prerouting, dnatMatch) {
		if err := runCmdChecked("iptables", "-t", "nat", "-A", "PREROUTING",
			"-p", req.Protocol, "--dport", fmt.Sprintf("%d", req.ExternalPort),
			"-j", "DNAT", "--to-destination", dest); err != nil {
			writeError(w, http.StatusInternalServerError, "iptables DNAT failed: "+err.Error())
			return
		}
	}

	// Add MASQUERADE for return traffic (idempotent)
	postrouting := iptListChain("nat", "POSTROUTING")
	masqMatch := fmt.Sprintf("to:%s", req.TargetIP)
	if !strings.Contains(postrouting, masqMatch) {
		runCmd("iptables", "-t", "nat", "-A", "POSTROUTING",
			"-d", req.TargetIP, "-j", "MASQUERADE")
	}

	// Open firewall port
	portSpec := fmt.Sprintf("%d/%s", req.ExternalPort, req.Protocol)
	runCmd("firewall-cmd", "--add-port", portSpec)
	runCmd("firewall-cmd", "--add-port", portSpec, "--permanent")

	// Accept forwarded traffic to/from target VM
	forward := iptListChain("filter", "FORWARD")
	fwdDstMatch := fmt.Sprintf("Destination:%s", req.TargetIP)
	if !strings.Contains(forward, fwdDstMatch) {
		runCmd("iptables", "-I", "FORWARD", "-d", req.TargetIP, "-j", "ACCEPT")
	}
	fwdSrcMatch := fmt.Sprintf("Source:%s", req.TargetIP)
	if !strings.Contains(forward, fwdSrcMatch) {
		runCmd("iptables", "-I", "FORWARD", "-s", req.TargetIP, "-j", "ACCEPT")
	}

	// Enable IP forwarding
	runCmd("sysctl", "-w", "net.ipv4.ip_forward=1")

	writeOK(w, map[string]string{"status": "ok"})
}

// PortForwardRemove removes an iptables DNAT rule
func (h *Handler) PortForwardRemove(w http.ResponseWriter, r *http.Request) {
	var req portForwardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Protocol == "" {
		req.Protocol = "tcp"
	}
	if req.ExternalPort <= 0 || req.InternalPort <= 0 || req.TargetIP == "" {
		writeError(w, http.StatusBadRequest, "external_port, internal_port and target_ip are required")
		return
	}

	dest := fmt.Sprintf("%s:%d", req.TargetIP, req.InternalPort)
	dnatMatch := fmt.Sprintf("dpt:%d to:%s", req.ExternalPort, dest)

	// Remove DNAT rule
	iptDeleteRuleByMatch("nat", "PREROUTING", dnatMatch)

	// Close firewall port
	portSpec := fmt.Sprintf("%d/%s", req.ExternalPort, req.Protocol)
	runCmd("firewall-cmd", "--remove-port", portSpec)
	runCmd("firewall-cmd", "--remove-port", portSpec, "--permanent")

	// Only remove MASQUERADE and FORWARD rules if no other DNAT still references this IP
	if !hasOtherDNATForIP(req.TargetIP) {
		iptDeleteRuleByMatch("nat", "POSTROUTING", fmt.Sprintf("to:%s", req.TargetIP))
		iptDeleteRuleByMatch("filter", "FORWARD", fmt.Sprintf("%s ", req.TargetIP))
	}

	writeOK(w, map[string]string{"status": "ok"})
}

// GuestExec executes a command inside a VM via qemu-guest-agent
func (h *Handler) GuestExec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VMName       string `json:"vm_name"`
		Command      string `json:"command"`
		Timeout      int    `json:"timeout"` // seconds, default 30
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.VMName == "" || req.Command == "" {
		writeError(w, http.StatusBadRequest, "vm_name and command required")
		return
	}
	if req.Timeout <= 0 {
		req.Timeout = 30
	}

	// Build qemu-guest-agent command
	guestCmd := map[string]interface{}{
		"execute": "guest-exec",
		"arguments": map[string]interface{}{
			"path":          "/bin/bash",
			"arg":          []string{"-c", req.Command},
			"capture-output": true,
		},
	}
	cmdJSON, _ := json.Marshal(guestCmd)

	// Execute via virsh qemu-agent-command
	timeout := fmt.Sprintf("%d", req.Timeout)
	cmd := exec.Command("virsh", "-c", "qemu:///system", "qemu-agent-command",
		req.VMName, string(cmdJSON), "--timeout", timeout)
	output, err := cmd.CombinedOutput()
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("guest-exec failed: %s: %s", string(output), err))
		return
	}

	// Parse the PID from response
	var resp struct {
		Return struct {
			Pid int `json:"pid"`
		} `json:"return"`
	}
	if err := json.Unmarshal(output, &resp); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("parse guest-exec response failed: %s", err))
		return
	}
	pid := resp.Return.Pid

	// Poll for result
	deadline := time.Now().Add(time.Duration(req.Timeout) * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		statusCmd := map[string]interface{}{
			"execute": "guest-exec-status",
			"arguments": map[string]interface{}{
				"pid": pid,
			},
		}
		statusJSON, _ := json.Marshal(statusCmd)
		cmd2 := exec.Command("virsh", "-c", "qemu:///system", "qemu-agent-command",
			req.VMName, string(statusJSON), "--timeout", "5")
		output2, err2 := cmd2.CombinedOutput()
		if err2 != nil {
			continue
		}
		var statusResp struct {
			Return struct {
				Exited   bool   `json:"exited"`
				ExitCode int    `json:"exitcode"`
				OutData  string `json:"out-data"`
				ErrData  string `json:"err-data"`
				Signal   int    `json:"signal"`
			} `json:"return"`
		}
		if err := json.Unmarshal(output2, &statusResp); err != nil {
			continue
		}
		if !statusResp.Return.Exited {
			continue
		}
		// Command finished
		result := map[string]interface{}{
			"exit_code": statusResp.Return.ExitCode,
		}
		if statusResp.Return.OutData != "" {
			stdout, err := base64.StdEncoding.DecodeString(statusResp.Return.OutData)
			if err == nil {
				result["stdout"] = string(stdout)
			}
		}
		if statusResp.Return.ErrData != "" {
			stderr, err := base64.StdEncoding.DecodeString(statusResp.Return.ErrData)
			if err == nil {
				result["stderr"] = string(stderr)
			}
		}
		writeOK(w, result)
		return
	}

	writeError(w, http.StatusGatewayTimeout, "guest-exec timed out")
}

// --- Image Operations ---

// ImageFlattenRBD flattens a Ceph RBD COW clone
func (h *Handler) ImageFlattenRBD(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDPath string `json:"rbd_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDPath == "" {
		writeError(w, http.StatusBadRequest, "rbd_path is required")
		return
	}
	if err := imageFlattenRBD(req.RBDPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "flattened"})
}

// ImageExportRBD exports an RBD image to local qcow2
func (h *Handler) ImageExportRBD(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RBDPath    string `json:"rbd_path"`
		TargetPath string `json:"target_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RBDPath == "" || req.TargetPath == "" {
		writeError(w, http.StatusBadRequest, "rbd_path and target_path are required")
		return
	}
	if err := imageExportRBD(req.RBDPath, req.TargetPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "exported", "path": req.TargetPath})
}

// ImageFlattenLocal converts a local qcow2 with backing file to standalone
func (h *Handler) ImageFlattenLocal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourcePath string `json:"source_path"`
		TargetPath string `json:"target_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.SourcePath == "" || req.TargetPath == "" {
		writeError(w, http.StatusBadRequest, "source_path and target_path are required")
		return
	}
	if err := imageFlattenLocal(req.SourcePath, req.TargetPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "flattened", "path": req.TargetPath})
}

// ImageCleanPersonalization cleans personalization data from an image
func (h *Handler) ImageCleanPersonalization(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ImagePath string `json:"image_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ImagePath == "" {
		writeError(w, http.StatusBadRequest, "image_path is required")
		return
	}
	if err := imageCleanPersonalization(req.ImagePath); err != nil {
		log.Printf("[Image] WARNING: clean personalization failed (non-fatal): %v", err)
		writeOK(w, map[string]string{"status": "warning", "message": err.Error()})
		return
	}
	writeOK(w, map[string]string{"status": "cleaned"})
}

// ImageImportRBD imports a local qcow2 to Ceph RBD with protected snapshot
func (h *Handler) ImageImportRBD(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LocalPath string `json:"local_path"`
		PoolName  string `json:"pool_name"`
		BaseName  string `json:"base_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.LocalPath == "" || req.PoolName == "" || req.BaseName == "" {
		writeError(w, http.StatusBadRequest, "local_path, pool_name, and base_name are required")
		return
	}
	rbdPath, err := imageImportRBD(req.LocalPath, req.PoolName, req.BaseName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "imported", "rbd_path": rbdPath})
}

// ImageDistribute copies an image file to other agent nodes
func (h *Handler) ImageDistribute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath    string   `json:"file_path"`
		TargetNodes []string `json:"target_nodes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FilePath == "" || len(req.TargetNodes) == 0 {
		writeError(w, http.StatusBadRequest, "file_path and target_nodes are required")
		return
	}
	if err := imageDistribute(req.FilePath, req.TargetNodes); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, map[string]string{"status": "distributed"})
}

// ImageInfo returns qemu-img info for a given image path
func (h *Handler) ImageInfo(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "path parameter required")
		return
	}
	info, err := imageGetQemuInfo(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w, info)
}

// DHCPHostAdd adds a DHCP host binding to a libvirt network (static IP for MAC)
func (h *Handler) DHCPHostAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NetworkName string `json:"network_name"`
		MAC         string `json:"mac"`
		IP          string `json:"ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}
	if req.NetworkName == "" || req.MAC == "" || req.IP == "" {
		writeError(w, http.StatusBadRequest, "network_name, mac, and ip are required")
		return
	}

	hostXML := fmt.Sprintf("<host mac='%s' ip='%s'/>", req.MAC, req.IP)
	out, err := h.libvirt.runCommand("net-update", req.NetworkName, "add", "ip-dhcp-host",
		"--xml", hostXML, "--live", "--config")
	if err != nil {
		// "already exists" is not fatal
		if strings.Contains(string(out), "already exists") || strings.Contains(err.Error(), "already exists") {
			writeOK(w, map[string]string{"status": "already_exists"})
			return
		}
		writeError(w, http.StatusInternalServerError, "virsh net-update failed: "+err.Error()+": "+string(out))
		return
	}
	writeOK(w, map[string]string{"status": "added"})
}

// DHCPHostRemove removes a DHCP host binding from a libvirt network
func (h *Handler) DHCPHostRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NetworkName string `json:"network_name"`
		MAC         string `json:"mac"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}
	if req.NetworkName == "" || req.MAC == "" {
		writeError(w, http.StatusBadRequest, "network_name and mac are required")
		return
	}

	hostXML := fmt.Sprintf("<host mac='%s'/>", req.MAC)
	out, err := h.libvirt.runCommand("net-update", req.NetworkName, "delete", "ip-dhcp-host",
		"--xml", hostXML, "--live", "--config")
	if err != nil {
		// "not found" is not fatal
		if strings.Contains(string(out), "not found") || strings.Contains(err.Error(), "not found") {
			writeOK(w, map[string]string{"status": "not_found"})
			return
		}
		writeError(w, http.StatusInternalServerError, "virsh net-update failed: "+err.Error()+": "+string(out))
		return
	}
	writeOK(w, map[string]string{"status": "removed"})
}
