import request from '@/utils/request'

// Network API

export function getNetworkList(params) {
  return request({
    url: '/networks',
    method: 'get',
    params
  })
}

export function getNetwork(id) {
  return request({
    url: `/networks/${id}`,
    method: 'get'
  })
}

export function createNetwork(data) {
  return request({
    url: '/networks',
    method: 'post',
    data
  })
}

export function deleteNetwork(id) {
  return request({
    url: `/networks/${id}`,
    method: 'delete'
  })
}

export function syncNetworks() {
  return request({
    url: '/networks/sync',
    method: 'post'
  })
}

export function updateNetwork(id, data) {
  return request({
    url: `/networks/${id}`,
    method: 'put',
    data
  })
}
