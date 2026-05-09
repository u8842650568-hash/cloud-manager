import request from '@/utils/request'

// Flavor API

export function getFlavors(params) {
  return request({
    url: '/flavors',
    method: 'get',
    params
  })
}

export function getEnabledFlavors() {
  return request({
    url: '/flavors/enabled',
    method: 'get'
  })
}

export function getFlavor(id) {
  return request({
    url: `/flavors/${id}`,
    method: 'get'
  })
}

export function createFlavor(data) {
  return request({
    url: '/flavors',
    method: 'post',
    data
  })
}

export function updateFlavor(id, data) {
  return request({
    url: `/flavors/${id}`,
    method: 'put',
    data
  })
}

export function deleteFlavor(id) {
  return request({
    url: `/flavors/${id}`,
    method: 'delete'
  })
}
