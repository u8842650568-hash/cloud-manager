import request from '@/utils/request'

// Cluster API
export function getClusterOverview() {
  return request({
    url: '/cluster/overview',
    method: 'get'
  })
}

export function getNodeList() {
  return request({
    url: '/cluster/nodes',
    method: 'get'
  })
}

export function getNodes(params) {
  return request({
    url: '/cluster/nodes',
    method: 'get',
    params
  })
}

export function getNode(id) {
  return request({
    url: `/cluster/nodes/${id}`,
    method: 'get'
  })
}

export function getNodeResources(id) {
  return request({
    url: `/cluster/nodes/${id}/resources`,
    method: 'get'
  })
}

export function getClusterHealth() {
  return request({
    url: '/cluster/health',
    method: 'get'
  })
}

// Ceph cluster API
export function getCephOverview() {
  return request({
    url: '/cluster/ceph/overview',
    method: 'get'
  })
}

export function getCephOSDs() {
  return request({
    url: '/cluster/ceph/osds',
    method: 'get'
  })
}

export function getCephPools() {
  return request({
    url: '/cluster/ceph/pools',
    method: 'get'
  })
}
