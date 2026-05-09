package apis

import (
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// UserController 用户控制器
type UserController struct {
	userService *service.UserService
}

// NewUserController 创建用户控制器
func NewUserController(db *gorm.DB) *UserController {
	return &UserController{
		userService: service.NewUserService(db),
	}
}

// List 获取用户列表
func (c *UserController) List(ctx *gin.Context) {
	var req dto.UserListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	users, total, err := c.userService.List(req.Page, req.PageSize, req.Keyword, req.Status)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取用户列表失败", err))
		return
	}

	items := make([]*dto.UserResponse, len(users))
	for i, user := range users {
		items[i] = c.toUserResponse(user)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取用户详情
func (c *UserController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	user, err := c.userService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "用户不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toUserResponse(user)))
}

// Create 创建用户
func (c *UserController) Create(ctx *gin.Context) {
	var req dto.UserCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	user, err := c.userService.Create(req.Username, req.Email, req.Password, req.Nickname, req.RoleIDs)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toUserResponse(user)))
}

// Update 更新用户
func (c *UserController) Update(ctx *gin.Context) {
	var req dto.UserUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.userService.Update(uriReq.ID, req.Email, req.Nickname, req.Avatar, req.Status, req.RoleIDs); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "更新成功"}))
}

// Delete 删除用户
func (c *UserController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.userService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// ResetPassword 重置密码
func (c *UserController) ResetPassword(ctx *gin.Context) {
	var req struct {
		Password string `json:"password" binding:"required,min=6"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.userService.ResetPassword(uriReq.ID, req.Password); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "重置密码失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "密码重置成功"}))
}

// toUserResponse 转换为用户响应格式
func (c *UserController) toUserResponse(user *models.User) *dto.UserResponse {
	resp := &dto.UserResponse{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		Nickname:  user.Nickname,
		Avatar:    user.Avatar,
		Status:    user.Status,
		CreatedAt: user.CreatedAt.Format(time.RFC3339),
	}

	if len(user.Roles) > 0 {
		resp.Roles = make([]dto.RoleInfo, len(user.Roles))
		for i, role := range user.Roles {
			resp.Roles[i] = dto.RoleInfo{
				ID:          role.ID,
				Name:        role.Name,
				DisplayName: role.DisplayName,
			}
		}
	}

	return resp
}
