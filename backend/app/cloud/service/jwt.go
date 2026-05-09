package service

import (
	"errors"
	"time"

	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/config"

	"github.com/golang-jwt/jwt/v5"
)

// JWTService JWT 服务
type JWTService struct{}

// NewJWTService 创建 JWT 服务
func NewJWTService() *JWTService {
	return &JWTService{}
}

// Claims JWT 声明
type Claims struct {
	UserID uint   `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// GenerateToken 生成 JWT token
func (s *JWTService) GenerateToken(user *models.User) (string, int64, error) {
	expireTime := time.Now().Add(config.C.JWT.ExpireDuration())
	claims := Claims{
		UserID:   user.ID,
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expireTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.Username,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(config.C.JWT.Secret))
	if err != nil {
		return "", 0, err
	}

	return tokenString, int64(config.C.JWT.ExpireDuration().Seconds()), nil
}

// ParseToken 解析 JWT token
func (s *JWTService) ParseToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(config.C.JWT.Secret), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}
