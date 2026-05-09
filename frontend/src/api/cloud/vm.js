import request from '@/utils/request'

// VM API
export function getVMList(params) {
  return getVMs(params)
}

export function getVMs(params) {
  return request({
    url: '/vms',
    method: 'get',
    params
  })
}

export function getVM(id) {
  return request({
    url: `/vms/${id}`,
    method: 'get'
  })
}

export function createVM(data) {
  return request({
    url: '/vms',
    method: 'post',
    data
  })
}

export function updateVM(id, data) {
  return request({
    url: `/vms/${id}`,
    method: 'put',
    data
  })
}

export function deleteVM(id) {
  return request({
    url: `/vms/${id}`,
    method: 'delete'
  })
}

export function forceDeleteVM(id) {
  return request({
    url: `/vms/${id}/force`,
    method: 'delete'
  })
}

export function startVM(id) {
  return request({
    url: `/vms/${id}/start`,
    method: 'post'
  })
}

export function stopVM(id) {
  return request({
    url: `/vms/${id}/stop`,
    method: 'post'
  })
}

export function forceStopVM(id) {
  return request({
    url: `/vms/${id}/force-stop`,
    method: 'post'
  })
}

export function restartVM(id) {
  return request({
    url: `/vms/${id}/restart`,
    method: 'post'
  })
}

export function restoreVM(id) {
  return request({
    url: `/vms/${id}/restore`,
    method: 'post'
  })
}

export function getVMSnapshots(id) {
  return request({
    url: `/vms/${id}/snapshots`,
    method: 'get'
  })
}

export function createVMSnapshot(id, data) {
  return request({
    url: `/vms/${id}/snapshots`,
    method: 'post',
    data
  })
}

export function deleteVMSnapshot(id, snapshotId) {
  return request({
    url: `/vms/${id}/snapshots/${snapshotId}`,
    method: 'delete'
  })
}

export function revertVMSnapshot(id, snapshotId) {
  return request({
    url: `/vms/${id}/snapshots/${snapshotId}/revert`,
    method: 'post'
  })
}

export function syncVMStatus(id) {
  return request({
    url: `/vms/${id}/sync`,
    method: 'post'
  })
}

export function syncLibvirtVMs(projectId) {
  return request({
    url: '/vms/sync/libvirt',
    method: 'post',
    data: { project_id: projectId }
  })
}

export function getVMConsole(id) {
  return request({
    url: `/vms/${id}/console`,
    method: 'get'
  })
}

export function enableVMVNC(id) {
  return request({
    url: `/vms/${id}/enable-vnc`,
    method: 'post'
  })
}

// Get available base images for VM creation
export function getBaseImages() {
  return request({
    url: '/vms/images/base',
    method: 'get'
  })
}

// Get available ISO images for VM creation
export function getISOImages() {
  return request({
    url: '/vms/images/iso',
    method: 'get'
  })
}

// --- Batch operations ---
export function batchStartVMs(ids) {
  return request({ url: '/vms/batch/start', method: 'post', data: { ids } })
}
export function batchRestoreVMs(ids) {
  return request({ url: '/vms/batch/restore', method: 'post', data: { ids } })
}
export function batchStopVMs(ids) {
  return request({ url: '/vms/batch/stop', method: 'post', data: { ids } })
}
export function batchForceStopVMs(ids) {
  return request({ url: '/vms/batch/force-stop', method: 'post', data: { ids } })
}
export function batchRestartVMs(ids) {
  return request({ url: '/vms/batch/restart', method: 'post', data: { ids } })
}
export function batchDeleteVMs(ids, reason) {
  return request({ url: '/vms/batch/delete', method: 'post', data: { ids, reason } })
}
export function batchForceDeleteVMs(ids) {
  return request({ url: '/vms/batch/force-delete', method: 'post', data: { ids } })
}

// Update VM description
export function updateVMDescription(id, data) {
  return request({
    url: `/vms/${id}/description`,
    method: 'put',
    data
  })
}

// Make image from VM
export function makeImageFromVM(id, data) {
  return request({
    url: `/vms/${id}/make-image`,
    method: 'post',
    data,
    timeout: 600000 // 10 minutes (image making takes time)
  })
}

// Disk operations
export function addVMDataDisk(vmId, data) {
  return request({ url: `/vms/${vmId}/disks`, method: 'post', data })
}

export function resizeVMDisk(vmId, diskId, data) {
  return request({ url: `/vms/${vmId}/disks/${diskId}`, method: 'put', data })
}

// Batch create VMs
export function batchValidateVMs(data) {
  return request({ url: '/vms/batch/validate', method: 'post', data })
}
export function batchCreateVMs(data) {
  return request({ url: '/vms/batch/create', method: 'post', data, timeout: 600000 })
}

// Disaster Recovery
export function getVMRecoveryOptions(id) {
  return request({ url: `/vms/${id}/recovery-options`, method: 'get' })
}
export function disasterRecoverVM(id, data) {
  return request({ url: `/vms/${id}/disaster-recover`, method: 'post', data })
}
