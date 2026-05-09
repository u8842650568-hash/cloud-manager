package service

import (
	"errors"

	"bdc/cloud-manager/app/cloud/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// UserService 用户服务
type UserService struct {
	db *gorm.DB
}

// NewUserService 创建用户服务
func NewUserService(db *gorm.DB) *UserService {
	return &UserService{db: db}
}

// List 获取用户列表
func (s *UserService) List(page, pageSize int, keyword, status string) ([]*models.User, int64, error) {
	var users []*models.User
	var total int64

	query := s.db.Model(&models.User{})

	if keyword != "" {
		query = query.Where("username LIKE ? OR email LIKE ? OR nickname LIKE ?",
			"%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Roles").Offset(offset).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

// Get 获取用户详情
func (s *UserService) Get(id uint) (*models.User, error) {
	var user models.User
	if err := s.db.Preload("Roles.Permissions").First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// Create 创建用户
func (s *UserService) Create(username, email, password, nickname string, roleIDs []uint) (*models.User, error) {
	// 检查用户名是否存在
	var count int64
	if err := s.db.Model(&models.User{}).Where("username = ?", username).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("用户名已存在")
	}

	// 检查邮箱是否存在
	if err := s.db.Model(&models.User{}).Where("email = ?", email).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("邮箱已存在")
	}

	// 加密密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// 创建用户
	user := &models.User{
		Username: username,
		Email:    email,
		Password: string(hashedPassword),
		Nickname: nickname,
		Status:   models.UserStatusActive,
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, err
	}

	// 分配角色
	if len(roleIDs) > 0 {
		var roles []models.Role
		if err := s.db.Find(&roles, roleIDs).Error; err != nil {
			return nil, err
		}
		if err := s.db.Model(user).Association("Roles").Append(roles); err != nil {
			return nil, err
		}
	}

	return user, nil
}

// Update 更新用户
func (s *UserService) Update(id uint, email, nickname, avatar, status string, roleIDs []uint) error {
	updates := make(map[string]interface{})

	if email != "" {
		// 检查邮箱是否已被其他用户使用
		var count int64
		if err := s.db.Model(&models.User{}).Where("email = ? AND id != ?", email, id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("邮箱已被使用")
		}
		updates["email"] = email
	}

	if nickname != "" {
		updates["nickname"] = nickname
	}

	if avatar != "" {
		updates["avatar"] = avatar
	}

	if status != "" {
		updates["status"] = status
	}

	if err := s.db.Model(&models.User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}

	// 更新角色
	if len(roleIDs) > 0 {
		var roles []models.Role
		if err := s.db.Find(&roles, roleIDs).Error; err != nil {
			return err
		}

		var user models.User
		user.ID = id
		if err := s.db.Model(&user).Association("Roles").Replace(roles); err != nil {
			return err
		}
	}

	return nil
}

// Delete 删除用户
func (s *UserService) Delete(id uint) error {
	// 不能删除 ID 为 1 的管理员
	if id == 1 {
		return errors.New("不能删除超级管理员")
	}

	return s.db.Delete(&models.User{}, id).Error
}

// ResetPassword 重置密码
func (s *UserService) ResetPassword(id uint, newPassword string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return s.db.Model(&models.User{}).Where("id = ?", id).Update("password", string(hashedPassword)).Error
}
