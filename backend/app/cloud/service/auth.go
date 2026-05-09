package service

import (
	"errors"

	"bdc/cloud-manager/app/cloud/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthService 认证服务
type AuthService struct {
	db *gorm.DB
	jwt *JWTService
}

// NewAuthService 创建认证服务
func NewAuthService(db *gorm.DB) *AuthService {
	return &AuthService{
		db:  db,
		jwt: NewJWTService(),
	}
}

// Login 用户登录
func (s *AuthService) Login(username, password string) (string, int64, *models.User, []string, error) {
	// 查找用户
	var user models.User
	if err := s.db.Where("username = ?", username).Preload("Roles.Permissions").First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", 0, nil, nil, errors.New("用户名或密码错误")
		}
		return "", 0, nil, nil, err
	}

	// 检查用户状态
	if user.Status != models.UserStatusActive {
		return "", 0, nil, nil, errors.New("用户已被禁用")
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", 0, nil, nil, errors.New("用户名或密码错误")
	}

	// 生成 token
	token, expiresIn, err := s.jwt.GenerateToken(&user)
	if err != nil {
		return "", 0, nil, nil, err
	}

	// 收集所有权限
	permissions := s.collectPermissions(&user)

	return token, expiresIn, &user, permissions, nil
}

// Register 用户注册
func (s *AuthService) Register(req *RegisterRequest) (*models.User, error) {
	// 检查用户名是否已存在
	var count int64
	if err := s.db.Model(&models.User{}).Where("username = ?", req.Username).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("用户名已存在")
	}

	// 检查邮箱是否已存在
	if err := s.db.Model(&models.User{}).Where("email = ?", req.Email).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("邮箱已存在")
	}

	// 加密密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// 创建用户
	user := &models.User{
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashedPassword),
		Nickname: req.Nickname,
		Status:   models.UserStatusActive,
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, err
	}

	return user, nil
}

// GetCurrentUser 获取当前用户信息
func (s *AuthService) GetCurrentUser(userID uint) (*models.User, []string, error) {
	var user models.User
	if err := s.db.Where("id = ?", userID).Preload("Roles.Permissions").First(&user).Error; err != nil {
		return nil, nil, err
	}

	permissions := s.collectPermissions(&user)

	return &user, permissions, nil
}

// ChangePassword 修改密码
func (s *AuthService) ChangePassword(userID uint, oldPassword, newPassword string) error {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return err
	}

	// 验证旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(oldPassword)); err != nil {
		return errors.New("原密码错误")
	}

	// 加密新密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// 更新密码
	return s.db.Model(&user).Update("password", string(hashedPassword)).Error
}

// collectPermissions 收集用户所有权限
func (s *AuthService) collectPermissions(user *models.User) []string {
	permMap := make(map[string]bool)
	for _, role := range user.Roles {
		for _, perm := range role.Permissions {
			permMap[perm.Code] = true
		}
	}

	permissions := make([]string, 0, len(permMap))
	for perm := range permMap {
		permissions = append(permissions, perm)
	}

	return permissions
}

// RegisterRequest 注册请求
type RegisterRequest struct {
	Username string
	Email    string
	Password string
	Nickname string
}
