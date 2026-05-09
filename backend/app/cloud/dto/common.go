package dto

// Response 通用响应结构
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// ListResponse 列表响应
type ListResponse struct {
	Total int64       `json:"total"`
	Items interface{} `json:"items"`
}

// IDRequest ID 参数请求
type IDRequest struct {
	ID uint `uri:"id" binding:"required"`
}

// ErrorResponse 错误响应
type ErrorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// NewResponse 创建成功响应
func NewResponse(data interface{}) *Response {
	return &Response{
		Code:    200,
		Message: "success",
		Data:    data,
	}
}

// NewListResponse 创建列表响应
func NewListResponse(total int64, items interface{}) *Response {
	return NewResponse(&ListResponse{
		Total: total,
		Items: items,
	})
}

// BatchRequest 批量操作通用请求
type BatchRequest struct {
	IDs []uint `json:"ids" binding:"required,min=1,dive,required"`
}

// BatchResultItem 批量操作单项结果
type BatchResultItem struct {
	ID      uint   `json:"id"`
	Name    string `json:"name,omitempty"`
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

// BatchResponse 批量操作响应
type BatchResponse struct {
	Total   int               `json:"total"`
	Success int               `json:"success"`
	Failed  int               `json:"failed"`
	Items   []BatchResultItem `json:"items"`
}

// NewBatchResponse 创建批量操作响应
func NewBatchResponse(items []BatchResultItem) *BatchResponse {
	resp := &BatchResponse{
		Total: len(items),
		Items: items,
	}
	for _, item := range items {
		if item.Success {
			resp.Success++
		} else {
			resp.Failed++
		}
	}
	return resp
}

// NewErrorResponse 创建错误响应
func NewErrorResponse(code int, message string, err error) *Response {
	resp := &ErrorResponse{
		Code:    code,
		Message: message,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	return &Response{
		Code:    code,
		Message: message,
		Data:    resp,
	}
}
