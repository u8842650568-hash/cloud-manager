package middleware

import (
	"net/http"
	"strings"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PermissionMiddleware 权限检查中间件
func PermissionMiddleware(db *gorm.DB, requiredPermission string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		userID := ctx.GetUint("user_id")
		if userID == 0 {
			ctx.JSON(http.StatusUnauthorized, dto.NewErrorResponse(401, "未认证", nil))
			ctx.Abort()
			return
		}

		// 超级管理员拥有所有权限
		if userID == 1 {
			ctx.Next()
			return
		}

		// 查询用户权限
		var user models.User
		if err := db.Where("id = ?", userID).Preload("Roles.Permissions").First(&user).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "查询用户权限失败", err))
			ctx.Abort()
			return
		}

		// 检查权限
		if !user.HasPermission(requiredPermission) {
			ctx.JSON(http.StatusForbidden, dto.NewErrorResponse(403, "权限不足", nil))
			ctx.Abort()
			return
		}

		ctx.Next()
	}
}

// RequirePermissions 要求多个权限之一（满足任意一个即可）
func RequirePermissions(db *gorm.DB, permissions ...string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		userID := ctx.GetUint("user_id")
		if userID == 0 {
			ctx.JSON(http.StatusUnauthorized, dto.NewErrorResponse(401, "未认证", nil))
			ctx.Abort()
			return
		}

		// 超级管理员拥有所有权限
		if userID == 1 {
			ctx.Next()
			return
		}

		// 查询用户权限
		var user models.User
		if err := db.Where("id = ?", userID).Preload("Roles.Permissions").First(&user).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "查询用户权限失败", err))
			ctx.Abort()
			return
		}

		// 检查是否有任意一个权限
		hasPermission := false
		for _, requiredPerm := range permissions {
			if user.HasPermission(requiredPerm) {
				hasPermission = true
				break
			}
		}

		if !hasPermission {
			ctx.JSON(http.StatusForbidden, dto.NewErrorResponse(403, "权限不足", nil))
			ctx.Abort()
			return
		}

		ctx.Next()
	}
}

// matchPermission 检查权限是否匹配
func matchPermission(pattern, target string) bool {
	patternParts := strings.Split(pattern, ":")
	targetParts := strings.Split(target, ":")

	if len(patternParts) != 3 || len(targetParts) != 3 {
		return false
	}

	for i := 0; i < 3; i++ {
		if patternParts[i] != "*" && patternParts[i] != targetParts[i] {
			return false
		}
	}
	return true
}
