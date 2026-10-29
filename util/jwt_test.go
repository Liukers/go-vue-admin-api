package util_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-vue-admin/conf"
	"go-vue-admin/util"

	"github.com/golang-jwt/jwt/v5"
)

// setupConfig 写入最小化配置并加载，供 JWT 相关测试使用
func setupConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "setting.yaml")
	content := `
jwt:
  signing-key: test-secret-key-for-unit-test
  access-token-expires-time: 2
  refresh-token-expires-time: 168
  buffer-time: 1
  issuer: go-vue-admin-test
`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("写入测试配置失败: %v", err)
	}
	if _, err := conf.InitConfig(path); err != nil {
		t.Fatalf("加载测试配置失败: %v", err)
	}
}

func baseClaims() util.CustomClaims {
	return util.CustomClaims{
		UserID:          1,
		Username:        "admin",
		RoleID:          2,
		PasswordVersion: 3,
	}
}

func TestCreateAndParseToken(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()

	claims := j.CreateAccessClaims(baseClaims())
	token, err := j.CreateToken(claims)
	if err != nil {
		t.Fatalf("创建token失败: %v", err)
	}

	parsed, err := j.ParseToken(token)
	if err != nil {
		t.Fatalf("解析token失败: %v", err)
	}
	if parsed.UserID != 1 || parsed.Username != "admin" || parsed.RoleID != 2 || parsed.PasswordVersion != 3 {
		t.Errorf("claims字段不匹配: %+v", parsed)
	}
	if parsed.TokenType != util.TokenTypeAccess {
		t.Errorf("TokenType = %q, 期望 %q", parsed.TokenType, util.TokenTypeAccess)
	}
	if parsed.ExpiresAt == nil {
		t.Error("ExpiresAt 不应为空")
	}
}

func TestParseTokenExpired(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()

	// 构造一个已过期但仍可签发的 claims（直接过期时间设在过去）
	claims := j.CreateAccessClaims(baseClaims())
	claims.RegisteredClaims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	token, err := j.CreateToken(claims)
	if err != nil {
		t.Fatalf("创建token失败: %v", err)
	}

	_, err = j.ParseToken(token)
	if !errors.Is(err, util.TokenExpired) {
		t.Errorf("err = %v, 期望 util.TokenExpired", err)
	}
}

func TestTokenTypeMismatch(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()

	// refreshToken 的 claims 被原样解析，token类型由调用方（JWTAuth/刷新接口）校验：
	// 业务接口侧守卫为 claims.TokenType != util.TokenTypeAccess
	refreshClaims := j.CreateRefreshClaims(baseClaims())
	token, err := j.CreateToken(refreshClaims)
	if err != nil {
		t.Fatalf("创建token失败: %v", err)
	}

	parsed, err := j.ParseToken(token)
	if err != nil {
		t.Fatalf("解析token失败: %v", err)
	}
	if parsed.TokenType != util.TokenTypeRefresh {
		t.Errorf("TokenType = %q, 期望 %q", parsed.TokenType, util.TokenTypeRefresh)
	}
	// 模拟业务接口的守卫：refreshToken 不能当 accessToken 用
	if parsed.TokenType != util.TokenTypeAccess {
		// 守卫命中，token 被拒
	} else {
		t.Error("refreshToken 不应通过 accessToken 守卫")
	}
}

func TestParseTokenWrongSigningKey(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()
	token, err := j.CreateToken(j.CreateAccessClaims(baseClaims()))
	if err != nil {
		t.Fatalf("创建token失败: %v", err)
	}

	// 用错误的密钥解析
	forged := &util.JWT{SigningKey: []byte("another-secret-key")}
	_, err = forged.ParseToken(token)
	if !errors.Is(err, util.TokenInvalid) {
		t.Errorf("err = %v, 期望 util.TokenInvalid", err)
	}
}

func TestParseTokenMalformed(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()

	_, err := j.ParseToken("not-a-jwt")
	if !errors.Is(err, util.TokenMalformed) {
		t.Errorf("err = %v, 期望 util.TokenMalformed", err)
	}
}

func TestParseTokenIgnoreExpiry(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()

	// 已过期的 token 仍能解析出 claims（仅用于登出拉黑场景）
	claims := j.CreateAccessClaims(baseClaims())
	claims.RegisteredClaims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	token, err := j.CreateToken(claims)
	if err != nil {
		t.Fatalf("创建token失败: %v", err)
	}

	parsed, err := j.ParseTokenIgnoreExpiry(token)
	if err != nil {
		t.Fatalf("ParseTokenIgnoreExpiry 失败: %v", err)
	}
	if parsed.UserID != 1 || parsed.TokenType != util.TokenTypeAccess {
		t.Errorf("claims不匹配: %+v", parsed)
	}

	// 篡改的 token 仍应被拒（签名校验不忽略）
	_, err = j.ParseTokenIgnoreExpiry(token[:len(token)-3] + "xxx")
	if err == nil {
		t.Error("篡改token应解析失败")
	}
}

func TestCreateClaimsTokenType(t *testing.T) {
	setupConfig(t)
	j := util.NewJWT()

	access := j.CreateAccessClaims(baseClaims())
	if access.TokenType != util.TokenTypeAccess {
		t.Errorf("access TokenType = %q", access.TokenType)
	}
	refresh := j.CreateRefreshClaims(baseClaims())
	if refresh.TokenType != util.TokenTypeRefresh {
		t.Errorf("refresh TokenType = %q", refresh.TokenType)
	}

	// TTL 应来自配置：access 2h、refresh 168h
	if d := time.Until(access.ExpiresAt.Time); d > 2*time.Hour || d < 2*time.Hour-time.Minute {
		t.Errorf("access TTL 异常: %v", d)
	}
	if d := time.Until(refresh.ExpiresAt.Time); d > 168*time.Hour || d < 168*time.Hour-time.Minute {
		t.Errorf("refresh TTL 异常: %v", d)
	}
}

func TestRefreshGracePeriod(t *testing.T) {
	if util.RefreshGracePeriod != 24*time.Hour {
		t.Errorf("RefreshGracePeriod = %v, 期望 24h", util.RefreshGracePeriod)
	}
}
