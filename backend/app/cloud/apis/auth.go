package apis

import (
	"net/http"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AuthController 认证控制器
type AuthController struct {
	authService *service.AuthService
}

// NewAuthController 创建认证控制器
func NewAuthController(db *gorm.DB) *AuthController {
	return &AuthController{
		authService: service.NewAuthService(db),
	}
}

// Login 用户登录
func (c *AuthController) Login(ctx *gin.Context) {
	var req dto.LoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	token, expiresIn, user, permissions, err := c.authService.Login(req.Username, req.Password)
	if err != nil {
		ctx.JSON(http.StatusUnauthorized, dto.NewErrorResponse(401, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(&dto.LoginResponse{
		Token:     token,
		ExpiresIn: expiresIn,
		User: &dto.UserInfo{
			ID:       user.ID,
			Username: user.Username,
			Email:    user.Email,
			Nickname: user.Nickname,
			Avatar:   user.Avatar,
			Status:   user.Status,
		},
		Permissions: permissions,
	}))
}

// Register 用户注册
func (c *AuthController) Register(ctx *gin.Context) {
	var req dto.RegisterRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	user, err := c.authService.Register(&service.RegisterRequest{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
		Nickname: req.Nickname,
	})
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(&dto.UserInfo{
		ID:       user.ID,
		Username: user.Username,
		Email:    user.Email,
		Nickname: user.Nickname,
		Status:   user.Status,
	}))
}

// GetCurrentUser 获取当前用户信息
func (c *AuthController) GetCurrentUser(ctx *gin.Context) {
	userID := ctx.GetUint("user_id")

	user, permissions, err := c.authService.GetCurrentUser(userID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "用户不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(&dto.LoginResponse{
		User: &dto.UserInfo{
			ID:       user.ID,
			Username: user.Username,
			Email:    user.Email,
			Nickname: user.Nickname,
			Avatar:   user.Avatar,
			Status:   user.Status,
		},
		Permissions: permissions,
	}))
}

// ChangePassword 修改密码
func (c *AuthController) ChangePassword(ctx *gin.Context) {
	var req dto.ChangePasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")

	if err := c.authService.ChangePassword(userID, req.OldPassword, req.NewPassword); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "密码修改成功"}))
}

// Logout 用户登出
func (c *AuthController) Logout(ctx *gin.Context) {
	// JWT 是无状态的，登出只需要客户端删除 token
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "登出成功"}))
}
