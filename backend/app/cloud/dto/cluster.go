package dto

// NodeListRequest 节点列表请求
type NodeListRequest struct {
	Page     int    `form:"page,default=1"`
	PageSize int    `form:"pageSize,default=10"`
	Status   string `form:"status"`
	Datacenter string `form:"datacenter"`
}
