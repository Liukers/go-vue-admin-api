package util

import (
	"errors"
	"go-vue-admin/conf"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenType 常量
const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

// CustomClaims 自定义声明结构体并内嵌jwt.RegisteredClaims
type CustomClaims struct {
	UserID          uint   `json:"userId"`
	Username        string `json:"username"`
	RoleID          uint   `json:"roleId"`
	PasswordVersion int    `json:"passwordVersion"`
	TokenType       string `json:"tokenType"`
	jwt.RegisteredClaims
}

type JWT struct {
	SigningKey []byte
}

var (
	TokenExpired     = errors.New("token已过期")
	TokenNotValidYet = errors.New("token尚未生效")
	TokenMalformed   = errors.New("非法token")
	TokenInvalid     = errors.New("无效token")
)

func NewJWT() *JWT {
	return &JWT{
		SigningKey: []byte(conf.GetConfig().JWT.SigningKey),
	}
}

// CreateToken 创建一个新的token
func (j *JWT) CreateToken(claims CustomClaims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(j.SigningKey)
}

// CreateAccessClaims 创建 accessToken Claims（短期）
func (j *JWT) CreateAccessClaims(baseClaims CustomClaims) CustomClaims {
	expiresTime := conf.GetConfig().JWT.AccessTokenTTL()
	claims := CustomClaims{
		UserID:          baseClaims.UserID,
		Username:        baseClaims.Username,
		RoleID:          baseClaims.RoleID,
		PasswordVersion: baseClaims.PasswordVersion,
		TokenType:       TokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiresTime)),
			Issuer:    conf.GetConfig().JWT.Issuer,
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	return claims
}

// CreateRefreshClaims 创建 refreshToken Claims（长期）
func (j *JWT) CreateRefreshClaims(baseClaims CustomClaims) CustomClaims {
	expiresTime := conf.GetConfig().JWT.RefreshTokenTTL()
	claims := CustomClaims{
		UserID:          baseClaims.UserID,
		Username:        baseClaims.Username,
		RoleID:          baseClaims.RoleID,
		PasswordVersion: baseClaims.PasswordVersion,
		TokenType:       TokenTypeRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiresTime)),
			Issuer:    conf.GetConfig().JWT.Issuer,
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	return claims
}

// ParseToken 解析token
func (j *JWT) ParseToken(tokenString string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (interface{}, error) {
		return j.SigningKey, nil
	}, jwt.WithValidMethods([]string{"HS256"}))

	if err != nil {
		switch {
		case errors.Is(err, jwt.ErrTokenMalformed):
			return nil, TokenMalformed
		case errors.Is(err, jwt.ErrTokenExpired):
			return nil, TokenExpired
		case errors.Is(err, jwt.ErrTokenNotValidYet):
			return nil, TokenNotValidYet
		default:
			return nil, TokenInvalid
		}
	}

	if token != nil {
		if claims, ok := token.Claims.(*CustomClaims); ok && token.Valid {
			return claims, nil
		}
	}
	return nil, TokenInvalid
}

// RefreshGracePeriod 黑名单记录保留时长（原刷新宽限期语义已废除）
const RefreshGracePeriod = 24 * time.Hour

// ParseTokenIgnoreExpiry 解析token（校验签名，但忽略过期时间等claims校验，仅用于登出时拉黑已过期 token）
func (j *JWT) ParseTokenIgnoreExpiry(tokenString string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (interface{}, error) {
		return j.SigningKey, nil
	}, jwt.WithoutClaimsValidation(), jwt.WithValidMethods([]string{"HS256"}))

	if err != nil {
		return nil, TokenInvalid
	}
	if claims, ok := token.Claims.(*CustomClaims); ok {
		return claims, nil
	}
	return nil, TokenInvalid
}
