package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

// imageFlattenRBD flattens a Ceph RBD COW clone (removes parent dependency).
func imageFlattenRBD(rbdPath string) error {
	cmd := exec.Command("rbd", "flatten", rbdPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		outStr := string(output)
		if strings.Contains(outStr, "has no parent") {
			log.Printf("[Image] RBD %s already independent (no parent), skipping flatten", rbdPath)
			return nil
		}
		return fmt.Errorf("%s: %w", outStr, err)
	}
	log.Printf("[Image] RBD %s flattened successfully", rbdPath)
	return nil
}

// imageExportRBD exports an RBD image to a local qcow2 file.
// Uses disk path (NOT /tmp which is tmpfs) for large temp files.
func imageExportRBD(rbdPath, targetPath string) error {
	tempRaw := fmt.Sprintf("/opt/nomad/virt/images/.make-image-%d.raw", time.Now().Unix())
	defer os.Remove(tempRaw)

	log.Printf("[Image] Exporting RBD %s to raw %s", rbdPath, tempRaw)
	cmd := exec.Command("rbd", "export", rbdPath, tempRaw)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tempRaw)
		return fmt.Errorf("rbd export failed: %s: %w", string(output), err)
	}

	log.Printf("[Image] Converting raw %s to qcow2 %s", tempRaw, targetPath)
	cmd = exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", tempRaw, targetPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tempRaw)
		return fmt.Errorf("qemu-img convert failed: %s: %w", string(output), err)
	}

	os.Remove(tempRaw)
	log.Printf("[Image] RBD exported to %s", targetPath)
	return nil
}

// imageFlattenLocal converts a qcow2 disk (with backing file) to a standalone qcow2.
func imageFlattenLocal(sourcePath, targetPath string) error {
	log.Printf("[Image] Flattening local disk %s -> %s", sourcePath, targetPath)
	cmd := exec.Command("qemu-img", "convert", "-f", "qcow2", "-O", "qcow2", "-U", sourcePath, targetPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img convert failed: %s: %w", string(output), err)
	}
	log.Printf("[Image] Local disk flattened to %s", targetPath)
	return nil
}

// imageCleanPersonalization removes machine-specific data from the image.
// Uses virt-sysprep (preferred) or falls back to manual qemu-nbd approach.
func imageCleanPersonalization(imagePath string) error {
	if _, err := exec.LookPath("virt-sysprep"); err == nil {
		return imageCleanWithSysprep(imagePath)
	}
	if _, err := exec.LookPath("qemu-nbd"); err == nil {
		return imageCleanWithNBD(imagePath)
	}
	log.Printf("[Image] WARNING: neither virt-sysprep nor qemu-nbd available, skipping cleanup")
	return nil
}

// imageCleanWithSysprep uses virt-sysprep to clean machine-specific data (60+ items).
func imageCleanWithSysprep(imagePath string) error {
	log.Printf("[Image] Running virt-sysprep on %s", imagePath)

	cmd := exec.Command("virt-sysprep", "-a", imagePath,
		"--enable", strings.Join([]string{
			"machine-id",
			"ssh-hostkeys",
			"ssh-userdir",
			"net-hostname",
			"net-hwaddr",
			"net-nmconn",
			"udev-persistent-net",
			"crash-data",
			"logfiles",
			"tmp-files",
			"bash-history",
			"package-manager-cache",
			"rpm-db",
			"pam-data",
			"user-account",
			"dhcp-client-state",
			"utmp",
			"blkid-tab",
			"lvm-system-devices",
		}, ","),
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("virt-sysprep failed: %s: %w", string(output), err)
	}
	log.Printf("[Image] virt-sysprep completed for %s", imagePath)

	// Sparsify in-place — zero free blocks to shrink image
	if _, err := exec.LookPath("virt-sparsify"); err == nil {
		log.Printf("[Image] Running virt-sparsify --in-place on %s", imagePath)
		cmd = exec.Command("virt-sparsify", "--in-place", imagePath)
		if output, err := cmd.CombinedOutput(); err != nil {
			log.Printf("[Image] WARNING: virt-sparsify failed (non-fatal): %s: %v", string(output), err)
		} else {
			log.Printf("[Image] virt-sparsify completed for %s", imagePath)
		}
	}

	return nil
}

// imageCleanWithNBD is the fallback approach using qemu-nbd + mount.
func imageCleanWithNBD(imagePath string) error {
	exec.Command("modprobe", "nbd", "max_part=8").Run()

	nbdDevice := "/dev/nbd0"
	mountPoint := fmt.Sprintf("/opt/nomad/virt/images/.mount-%d", time.Now().Unix())

	cleanup := func() {
		exec.Command("umount", mountPoint).Run()
		exec.Command("qemu-nbd", "--disconnect", nbdDevice).Run()
		os.Remove(mountPoint)
	}

	cmd := exec.Command("qemu-nbd", "--connect", nbdDevice, imagePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-nbd connect failed: %s: %w", string(output), err)
	}
	time.Sleep(2 * time.Second)

	os.MkdirAll(mountPoint, 0755)
	mountErr := exec.Command("mount", "-o", "noatime", nbdDevice+"p1", mountPoint).Run()
	if mountErr != nil {
		mountErr = exec.Command("mount", "-o", "noatime", nbdDevice, mountPoint).Run()
	}
	if mountErr != nil {
		cleanup()
		return fmt.Errorf("mount failed: %v", mountErr)
	}

	cleanCommands := []string{
		fmt.Sprintf("rm -f %s/etc/machine-id && touch %s/etc/machine-id", mountPoint, mountPoint),
		fmt.Sprintf("rm -f %s/etc/ssh/ssh_host_*", mountPoint),
		fmt.Sprintf("rm -rf %s/var/lib/cloud/instances/*", mountPoint),
		fmt.Sprintf("rm -rf %s/var/lib/dhcp/*", mountPoint),
		fmt.Sprintf("rm -rf %s/var/lib/NetworkManager/*.lease", mountPoint),
		fmt.Sprintf("rm -rf %s/var/lib/dhclient/*", mountPoint),
		fmt.Sprintf("rm -f %s/root/.bash_history", mountPoint),
		fmt.Sprintf("find %s/home -name '.bash_history' -delete 2>/dev/null || true", mountPoint),
		fmt.Sprintf("find %s/var/log -type f -name '*.log' -truncate -s 0 2>/dev/null || true", mountPoint),
		fmt.Sprintf("find %s/var/log -type f -name '*.gz' -delete 2>/dev/null || true", mountPoint),
		fmt.Sprintf("rm -rf %s/tmp/* %s/var/tmp/*", mountPoint, mountPoint),
	}
	for _, c := range cleanCommands {
		exec.Command("bash", "-c", c).Run()
	}

	// Zero unused blocks
	log.Printf("[Image] Zeroing unused disk blocks on %s", mountPoint)
	exec.Command("bash", "-c",
		fmt.Sprintf("dd if=/dev/zero of=%s/zero.file bs=1M status=none 2>/dev/null; rm -f %s/zero.file", mountPoint, mountPoint),
	).Run()

	cleanup()
	log.Printf("[Image] NBD cleanup completed for %s", imagePath)
	return nil
}

// imageImportRBD imports a local qcow2 file to Ceph RBD with protected snapshot.
// Returns the RBD snapshot path (e.g., "rbdpool/openclaw-base@v1").
func imageImportRBD(localPath, poolName, baseName string) (string, error) {
	rbdImage := fmt.Sprintf("%s/%s", poolName, baseName)
	rbdSnapPath := fmt.Sprintf("%s@v1", rbdImage)

	exec.Command("rbd", "snap", "unprotect", rbdSnapPath).Run()
	exec.Command("rbd", "snap", "rm", rbdSnapPath).Run()
	exec.Command("rbd", "rm", rbdImage).Run()

	tempRaw := fmt.Sprintf("/opt/nomad/virt/images/.rbd-import-%d.raw", time.Now().Unix())
	defer os.Remove(tempRaw)

	log.Printf("[Image] Converting qcow2 to raw: %s -> %s", localPath, tempRaw)
	convertCmd := exec.Command("qemu-img", "convert", "-f", "qcow2", "-O", "raw", localPath, tempRaw)
	if output, err := convertCmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("qcow2 to raw failed: %s: %w", string(output), err)
	}

	log.Printf("[Image] Importing raw to RBD: %s -> %s", tempRaw, rbdImage)
	importCmd := exec.Command("rbd", "import", tempRaw, rbdImage, "--image-feature", "layering")
	if output, err := importCmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("rbd import failed: %s: %w", string(output), err)
	}

	if output, err := exec.Command("rbd", "snap", "create", rbdSnapPath).CombinedOutput(); err != nil {
		exec.Command("rbd", "rm", rbdImage).Run()
		return "", fmt.Errorf("snap create failed: %s: %w", string(output), err)
	}

	if output, err := exec.Command("rbd", "snap", "protect", rbdSnapPath).CombinedOutput(); err != nil {
		exec.Command("rbd", "snap", "rm", rbdSnapPath).Run()
		exec.Command("rbd", "rm", rbdImage).Run()
		return "", fmt.Errorf("snap protect failed: %s: %w", string(output), err)
	}

	log.Printf("[Image] RBD image created: %s", rbdSnapPath)
	return rbdSnapPath, nil
}

// imageDistribute copies an image file from this agent node to other agent nodes via SCP.
func imageDistribute(filePath string, targetNodes []string) error {
	for _, target := range targetNodes {
		log.Printf("[Image] Distributing %s to %s", filePath, target)
		cmd := exec.Command("scp", "-o", "StrictHostKeyChecking=no", "-o", "ConnectTimeout=30",
			filePath, fmt.Sprintf("%s:%s", target, filePath))
		if output, err := cmd.CombinedOutput(); err != nil {
			log.Printf("[Image] WARNING: failed to distribute to %s: %s: %v", target, string(output), err)
		}
	}
	return nil
}

// imageGetQemuInfo returns qemu-img info for an image file.
func imageGetQemuInfo(imagePath string) (map[string]interface{}, error) {
	cmd := exec.Command("qemu-img", "info", "--output=json", imagePath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("qemu-img info failed: %s: %w", string(output), err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(output, &raw); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"format":       raw["format"],
		"virtual_size": raw["virtual-size"],
		"actual_size":  raw["actual-size"],
	}, nil
}
