import request from '@/utils/request'

// Image API
export function getImages(params) {
  return request({
    url: '/images',
    method: 'get',
    params
  })
}

export function getImage(id) {
  return request({
    url: `/images/${id}`,
    method: 'get'
  })
}

export function syncImages() {
  return request({
    url: '/images/sync',
    method: 'post'
  })
}

export function deleteImage(id) {
  return request({
    url: `/images/${id}`,
    method: 'delete'
  })
}

export function getImageUsage(id) {
  return request({
    url: `/images/${id}/usage`,
    method: 'get'
  })
}

export function registerImage(data) {
  return request({
    url: '/images/register',
    method: 'post',
    data
  })
}

export function uploadImage(formData, onProgress) {
  return request({
    url: '/images/upload',
    method: 'post',
    data: formData,
    headers: {
      'Content-Type': 'multipart/form-data'
    },
    onUploadProgress: (progressEvent) => {
      if (onProgress) {
        onProgress(progressEvent)
      }
    }
  })
}

export function syncImageToRBD(id) {
  return request({
    url: `/images/${id}/sync-rbd`,
    method: 'post'
  })
}

export function syncAllImagesToRBD() {
  return request({
    url: '/images/sync-all-rbd',
    method: 'post'
  })
}
