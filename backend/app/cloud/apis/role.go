package apis

import (
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RoleController 角色控制器
type RoleController struct {
	db *gorm.DB
}

// NewRoleController 创建角色控制器
func NewRoleController(db *gorm.DB) *RoleController {
	return &RoleController{db: db}
}

// List 获取角色列表
func (c *RoleController) List(ctx *gin.Context) {
	var req dto.RoleListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var roles []*models.Role
	var total int64

	query := c.db.Model(&models.Role{})

	if req.Keyword != "" {
		query = query.Where("name LIKE ? OR display_name LIKE ?",
			"%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}

	if req.Status != "" {
		query = query.Where("status = ?", req.Status)
	}

	if err := query.Count(&total).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取角色列表失败", err))
		return
	}

	offset := (req.Page - 1) * req.PageSize
	if err := query.Preload("Permissions").Offset(offset).Limit(req.PageSize).Find(&roles).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取角色列表失败", err))
		return
	}

	items := make([]*dto.RoleResponse, len(roles))
	for i, role := range roles {
		items[i] = c.toRoleResponse(role)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取角色详情
func (c *RoleController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var role models.Role
	if err := c.db.Preload("Permissions").First(&role, req.ID).Error; err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "角色不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toRoleResponse(&role)))
}

// Create 创建角色
func (c *RoleController) Create(ctx *gin.Context) {
	var req dto.RoleCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 检查角色名是否存在
	var count int64
	if err := c.db.Model(&models.Role{}).Where("name = ?", req.Name).Count(&count).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "创建角色失败", err))
		return
	}
	if count > 0 {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "角色名已存在", nil))
		return
	}

	// 创建角色
	role := &models.Role{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: req.Description,
		Status:      models.RoleStatusActive,
	}

	if err := c.db.Create(role).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "创建角色失败", err))
		return
	}

	// 分配权限
	if len(req.PermissionCodes) > 0 {
		var permissions []models.Permission
		if err := c.db.Where("code IN ?", req.PermissionCodes).Find(&permissions).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "分配权限失败", err))
			return
		}
		if err := c.db.Model(role).Association("Permissions").Append(permissions); err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "分配权限失败", err))
			return
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toRoleResponse(role)))
}

// Update 更新角色
func (c *RoleController) Update(ctx *gin.Context) {
	var req dto.RoleUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 更新角色基本信息
	updates := make(map[string]interface{})
	if req.DisplayName != "" {
		updates["display_name"] = req.DisplayName
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.Status != "" {
		updates["status"] = req.Status
	}

	if len(updates) > 0 {
		if err := c.db.Model(&models.Role{}).Where("id = ?", uriReq.ID).Updates(updates).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新角色失败", err))
			return
		}
	}

	// 更新权限
	if req.PermissionCodes != nil {
		var permissions []models.Permission
		if err := c.db.Where("code IN ?", req.PermissionCodes).Find(&permissions).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新权限失败", err))
			return
		}

		var role models.Role
		role.ID = uriReq.ID
		if err := c.db.Model(&role).Association("Permissions").Replace(permissions); err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新权限失败", err))
			return
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "更新成功"}))
}

// Delete 删除角色
func (c *RoleController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 不能删除系统默认角色
	if req.ID <= 3 {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "不能删除系统默认角色", nil))
		return
	}

	if err := c.db.Delete(&models.Role{}, req.ID).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "删除角色失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// AssignPermissions 分配权限
func (c *RoleController) AssignPermissions(ctx *gin.Context) {
	var req dto.AssignRolePermissionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var permissions []models.Permission
	if err := c.db.Where("code IN ?", req.PermissionCodes).Find(&permissions).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "分配权限失败", err))
		return
	}

	var role models.Role
	role.ID = uriReq.ID
	if err := c.db.Model(&role).Association("Permissions").Replace(permissions); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "分配权限失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "分配成功"}))
}

// ListPermissions 获取所有权限列表
func (c *RoleController) ListPermissions(ctx *gin.Context) {
	var permissions []*models.Permission
	if err := c.db.Order("module, resource, operation").Find(&permissions).Error; err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取权限列表失败", err))
		return
	}

	items := make([]dto.PermissionInfo, len(permissions))
	for i, perm := range permissions {
		items[i] = dto.PermissionInfo{
			ID:        perm.ID,
			Code:      perm.Code,
			Module:    perm.Module,
			Resource:  perm.Resource,
			Operation: perm.Operation,
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// toRoleResponse 转换为角色响应格式
func (c *RoleController) toRoleResponse(role *models.Role) *dto.RoleResponse {
	resp := &dto.RoleResponse{
		ID:          role.ID,
		Name:        role.Name,
		DisplayName: role.DisplayName,
		Description: role.Description,
		Status:      role.Status,
		CreatedAt:   role.CreatedAt.Format(time.RFC3339),
	}

	if len(role.Permissions) > 0 {
		resp.Permissions = make([]dto.PermissionInfo, len(role.Permissions))
		for i, perm := range role.Permissions {
			resp.Permissions[i] = dto.PermissionInfo{
				ID:        perm.ID,
				Code:      perm.Code,
				Module:    perm.Module,
				Resource:  perm.Resource,
				Operation: perm.Operation,
			}
		}
	}

	return resp
}
