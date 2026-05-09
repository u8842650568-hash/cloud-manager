package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"bdc/cloud-manager/app/cloud/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AuditMiddleware 审计日志中间件
func AuditMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		startTime := time.Now()

		// 读取请求体（需要重新设置给 ctx）
		var bodyBytes []byte
		if ctx.Request.Body != nil && ctx.Request.Method != "GET" {
			bodyBytes, _ = io.ReadAll(ctx.Request.Body)
			ctx.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		}

		// 使用响应 writer 包装来捕获状态码
		w := &responseWriter{ResponseWriter: ctx.Writer}
		ctx.Writer = w

		// 处理请求
		ctx.Next()

		// 异步记录审计日志
		go func() {
			userID, exists := ctx.Get("user_id")

			// 跳过未认证请求的审计日志
			if !exists {
				return
			}

			// 解析请求路径获取模块和操作
			module, action := parsePathForAudit(ctx.Request.URL.Path, ctx.Request.Method)

			// 准备详情数据
			details := map[string]interface{}{
				"method":     ctx.Request.Method,
				"path":       ctx.Request.URL.Path,
				"query":      ctx.Request.URL.RawQuery,
				"status_code": w.status,
				"latency":    time.Since(startTime).Milliseconds(),
			}

			// 记录请求体（排除敏感信息）
			if len(bodyBytes) > 0 && len(bodyBytes) < 10240 { // 限制 10KB
				var bodyJSON interface{}
				if err := json.Unmarshal(bodyBytes, &bodyJSON); err == nil {
					// 排除密码字段
					if bodyMap, ok := bodyJSON.(map[string]interface{}); ok {
						delete(bodyMap, "password")
						delete(bodyMap, "old_password")
						delete(bodyMap, "new_password")
					}
					details["request"] = bodyJSON
				}
			}

			detailsJSON, _ := json.Marshal(details)

			status := models.AuditStatusSuccess
			errorMsg := ""
			if w.status >= 400 {
				status = models.AuditStatusFailure
				if len(ctx.Errors) > 0 {
					errorMsg = ctx.Errors.String()
				}
			}

			// 创建审计日志
			auditLog := &models.AuditLog{
				UserID:    getUintValue(userID),
				Module:    module,
				Action:    action,
				Resource:  ctx.Param("id"),
				Details:   detailsJSON,
				IP:        ctx.ClientIP(),
				UserAgent: ctx.Request.UserAgent(),
				Status:    status,
				Error:     errorMsg,
			}

			db.Create(auditLog)
		}()
	}
}

// responseWriter 响应 writer 包装器
type responseWriter struct {
	gin.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// parsePathForAudit 从路径解析模块和操作
func parsePathForAudit(path string, method string) (module, action string) {
	// 简单的路径解析逻辑
	// /api/v1/users -> module=user
	// /api/v1/vms/123 -> module=vm

	parts := splitPath(path)
	if len(parts) >= 3 {
		module = parts[2] // /api/v1/users -> users
	}

	// 根据方法确定操作
	switch method {
	case "GET":
		if len(parts) >= 5 {
			action = "view" // /api/v1/users/123
		} else {
			action = "list"
		}
	case "POST":
		action = "create"
	case "PUT", "PATCH":
		action = "update"
	case "DELETE":
		action = "delete"
	default:
		action = method
	}

	return
}

func splitPath(path string) []string {
	if path == "" || path == "/" {
		return []string{}
	}
	parts := make([]string, 0)
	for _, p := range splitPathString(path, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func splitPathString(s, sep string) []string {
	if s == "" {
		return []string{}
	}
	n := strings.Count(s, sep) + 1
	if n == 1 {
		return []string{s}
	}
	start := 0
	result := make([]string, 0, n)
	for i := 0; i < n; i++ {
		idx := strings.Index(s[start:], sep)
		if idx < 0 {
			result = append(result, s[start:])
			break
		}
		result = append(result, s[start:start+idx])
		start += idx + len(sep)
	}
	return result
}

func getUintValue(v interface{}) uint {
	switch val := v.(type) {
	case uint:
		return val
	case int:
		return uint(val)
	case int64:
		return uint(val)
	default:
		return 0
	}
}
