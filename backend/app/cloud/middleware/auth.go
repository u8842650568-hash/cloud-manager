package middleware

import (
	"net/http"
	"strings"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware JWT 认证中间件
func AuthMiddleware(jwtService *service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var tokenString string

		// 首先尝试从 Authorization header 获取 token
		authHeader := ctx.GetHeader("Authorization")
		if authHeader != "" {
			// 解析 Bearer token
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && parts[0] == "Bearer" {
				tokenString = parts[1]
			}
		}

		// 如果 header 中没有 token，尝试从查询参数获取（用于 WebSocket 连接）
		if tokenString == "" {
			tokenString = ctx.Query("token")
		}

		// 如果仍然没有 token，返回错误
		if tokenString == "" {
			ctx.JSON(http.StatusUnauthorized, dto.NewErrorResponse(401, "未提供认证令牌", nil))
			ctx.Abort()
			return
		}

		// 验证 token
		claims, err := jwtService.ParseToken(tokenString)
		if err != nil {
			ctx.JSON(http.StatusUnauthorized, dto.NewErrorResponse(401, "认证令牌无效或已过期", nil))
			ctx.Abort()
			return
		}

		// 将用户信息存入上下文
		ctx.Set("user_id", claims.UserID)
		ctx.Set("username", claims.Username)

		ctx.Next()
	}
}

// OptionalAuthMiddleware 可选认证中间件（如果提供了 token 则解析，否则继续）
func OptionalAuthMiddleware(jwtService *service.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")
		if authHeader == "" {
			ctx.Next()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			ctx.Next()
			return
		}

		claims, err := jwtService.ParseToken(parts[1])
		if err == nil {
			ctx.Set("user_id", claims.UserID)
			ctx.Set("username", claims.Username)
		}

		ctx.Next()
	}
}
