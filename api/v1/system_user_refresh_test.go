package v1

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-vue-admin/conf"
	"go-vue-admin/global"
	"go-vue-admin/middleware"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupRefreshEnv 准备 RefreshToken 端点的完整测试环境：
// JWT 配置、sqlite（用户/角色/会话/黑名单表）、黑名单就绪标志、一个有效用户
func setupRefreshEnv(t *testing.T) (user models.SystemUser) {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	cfgPath := filepath.Join(t.TempDir(), "setting.yaml")
	cfg := `
jwt:
  signing-key: test-secret-key-for-refresh
  access-token-expires-time: 2
  refresh-token-expires-time: 168
  buffer-time: 1
  issuer: test
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0644); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	if _, err := conf.InitConfig(cfgPath); err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	if err := db.AutoMigrate(&models.SystemUser{}, &models.SystemRole{}, &models.SystemLoginSession{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	// 黑名单表（sqlite 等价 DDL，生产建表语句是 MySQL 方言）
	if err := db.Exec(`CREATE TABLE token_blacklist (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		token VARCHAR(512) NOT NULL UNIQUE,
		token_type VARCHAR(32) NOT NULL DEFAULT 'access',
		user_id INTEGER DEFAULT 0,
		expires_at DATETIME NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("建黑名单表失败: %v", err)
	}
	middleware.SetBlacklistReadyForTest(true)

	role := models.SystemRole{RoleName: "普通用户", RoleCode: "user", Status: 1}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("创建角色失败: %v", err)
	}
	user = models.SystemUser{Username: "refresher", Password: "x", RoleID: role.ID, Status: 1}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}

	t.Cleanup(func() {
		middleware.SetBlacklistReadyForTest(false)
		global.DB = nil
	})
	return user
}

// makeRefreshToken 签发带指定 jti 的 refreshToken
func makeRefreshToken(t *testing.T, userID uint, jti string) string {
	t.Helper()
	j := util.NewJWT()
	claims := j.CreateRefreshClaims(util.CustomClaims{UserID: userID, Username: "refresher", RoleID: 1, PasswordVersion: 0})
	claims.RegisteredClaims.ID = jti
	token, err := j.CreateToken(claims)
	if err != nil {
		t.Fatalf("签发refreshToken失败: %v", err)
	}
	return token
}

// callRefresh 调用 RefreshToken 端点，返回业务 code
func callRefresh(t *testing.T, refreshToken string) res.Response {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/system/refresh-token", nil)
	c.Request.Header.Set("Authorization", "Bearer "+refreshToken)

	a := &SystemUserApi{}
	a.RefreshToken(c)

	var resp res.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应解析失败: %v (%s)", err, w.Body.String())
	}
	return resp
}

func sessionCountByJTI(t *testing.T, jti string) int64 {
	t.Helper()
	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Where("jti = ?", jti).Count(&count)
	return count
}

func TestRefreshTokenSessionWhitelist(t *testing.T) {
	user := setupRefreshEnv(t)
	svc := &systemOnlineService

	// jti 不在会话表（已被顶替/登出/踢出删除）→ 拒绝
	resp := callRefresh(t, makeRefreshToken(t, user.ID, "jti-not-exist"))
	if resp.Code != res.ErrorCodeTokenInvalid || !strings.Contains(resp.Message, "会话已失效") {
		t.Errorf("白名单外 jti: code=%d msg=%q, 期望会话已失效", resp.Code, resp.Message)
	}

	// jti 为空的旧版 token（会话功能上线前签发）→ 拒绝并提示重新登录
	resp = callRefresh(t, makeRefreshToken(t, user.ID, ""))
	if resp.Code != res.ErrorCodeTokenInvalid || !strings.Contains(resp.Message, "会话已失效") {
		t.Errorf("空 jti: code=%d msg=%q, 期望会话已失效", resp.Code, resp.Message)
	}

	// jti 在会话表 → 旋转成功，旧会话删除、新会话写入
	svc.CreateSession("jti-valid", user.ID, user.Username, "ip", "ua", time.Now().Add(168*time.Hour))
	resp = callRefresh(t, makeRefreshToken(t, user.ID, "jti-valid"))
	if resp.Code != res.SuccessCode {
		t.Fatalf("白名单内 jti 刷新应成功: code=%d msg=%q", resp.Code, resp.Message)
	}
	if sessionCountByJTI(t, "jti-valid") != 0 {
		t.Error("旋转后旧会话应被删除")
	}
	var total int64
	global.DB.Model(&models.SystemLoginSession{}).Where("user_id = ?", user.ID).Count(&total)
	if total != 1 {
		t.Errorf("旋转后会话数 = %d, 期望 1（新会话）", total)
	}
}

func TestRefreshTokenReplayRejected(t *testing.T) {
	user := setupRefreshEnv(t)
	svc := &systemOnlineService

	// 第一次刷新成功；重放同一旧 RT 必须被拒（黑名单 + 会话白名单双保险，
	// 覆盖"并发第二个请求获锁后复查"要防的场景）
	svc.CreateSession("jti-replay", user.ID, user.Username, "ip", "ua", time.Now().Add(168*time.Hour))
	oldRT := makeRefreshToken(t, user.ID, "jti-replay")

	if resp := callRefresh(t, oldRT); resp.Code != res.SuccessCode {
		t.Fatalf("首次刷新应成功: code=%d", resp.Code)
	}
	resp := callRefresh(t, oldRT)
	if resp.Code == res.SuccessCode {
		t.Error("重放旧 refreshToken 必须被拒绝")
	}
}

func TestRefreshTokenLockContention(t *testing.T) {
	user := setupRefreshEnv(t)
	svc := &systemOnlineService
	svc.CreateSession("jti-lock", user.ID, user.Username, "ip", "ua", time.Now().Add(168*time.Hour))

	// 持锁期间（另一刷新进行中）调用 → 429 限流错误
	if !middleware.TryLockRefresh(user.ID) {
		t.Fatal("获取测试锁失败")
	}
	defer middleware.ReleaseRefreshLock(user.ID)

	resp := callRefresh(t, makeRefreshToken(t, user.ID, "jti-lock"))
	if resp.Code != res.ErrorCodeTooManyRequests {
		t.Errorf("锁竞争 code = %d, 期望 %d", resp.Code, res.ErrorCodeTooManyRequests)
	}
	// 锁竞争失败不得消费会话（会话仍在，持锁方完成旋转后旧 RT 自然失效）
	if sessionCountByJTI(t, "jti-lock") != 1 {
		t.Error("锁竞争拒绝不应删除会话")
	}
}

func TestRefreshTokenBlacklistFailureAbortsRotation(t *testing.T) {
	user := setupRefreshEnv(t)
	svc := &systemOnlineService
	svc.CreateSession("jti-abort", user.ID, user.Username, "ip", "ua", time.Now().Add(168*time.Hour))

	// 故障注入：SELECT 正常但 INSERT 必败（sqlite 触发器），
	// 模拟"旧 RT 拉黑失败"——旋转必须中止，不得签发新 token
	if err := global.DB.Exec(`CREATE TRIGGER fail_blacklist_insert BEFORE INSERT ON token_blacklist
		BEGIN SELECT RAISE(FAIL, 'injected insert failure'); END`).Error; err != nil {
		t.Fatalf("创建故障触发器失败: %v", err)
	}

	resp := callRefresh(t, makeRefreshToken(t, user.ID, "jti-abort"))
	if resp.Code != res.ErrorCodeInternalServer {
		t.Errorf("拉黑失败 code = %d, 期望 %d（中止旋转）", resp.Code, res.ErrorCodeInternalServer)
	}
	// 中止的旋转不得消费会话（旧 RT 仍可用，用户重试即可）
	if sessionCountByJTI(t, "jti-abort") != 1 {
		t.Error("拉黑失败时会话不应被删除")
	}
}

func TestRefreshTokenSessionInsertFailureRollsBack(t *testing.T) {
	user := setupRefreshEnv(t)
	svc := &systemOnlineService
	svc.CreateSession("jti-tx", user.ID, user.Username, "ip", "ua", time.Now().Add(168*time.Hour))

	// 故障注入：会话 INSERT 必败 → 拉黑+删会话+插会话整事务回滚
	if err := global.DB.Exec(`CREATE TRIGGER fail_session_insert BEFORE INSERT ON system_login_session
		BEGIN SELECT RAISE(FAIL, 'injected session failure'); END`).Error; err != nil {
		t.Fatalf("创建故障触发器失败: %v", err)
	}

	oldRT := makeRefreshToken(t, user.ID, "jti-tx")
	resp := callRefresh(t, oldRT)
	if resp.Code != res.ErrorCodeInternalServer {
		t.Errorf("插会话失败 code = %d, 期望 %d", resp.Code, res.ErrorCodeInternalServer)
	}
	// 回滚验证：旧会话未被删
	if sessionCountByJTI(t, "jti-tx") != 1 {
		t.Error("事务回滚后旧会话应仍在")
	}
	// 回滚验证：旧 RT 未被拉黑
	var blCount int64
	global.DB.Raw("SELECT COUNT(*) FROM token_blacklist WHERE token = ?", oldRT).Scan(&blCount)
	if blCount != 0 {
		t.Error("事务回滚后旧 RT 不应被拉黑（用户可重试）")
	}
}
