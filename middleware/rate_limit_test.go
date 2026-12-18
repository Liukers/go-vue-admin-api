package middleware

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go-vue-admin/conf"
	"go-vue-admin/global"
	"go-vue-admin/models"
	v1 "go-vue-admin/services/v1"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupRateLimitConfig 准备带指定限流阈值的配置库
// （配置经 service 写入以触发缓存失效，global.DB 切换后读取方拿到新值）
func setupRateLimitConfig(t *testing.T, key, value string) {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	// getRealIP 依赖 conf.GetConfig()（trust-proxy 开关），注入最小配置
	cfgPath := filepath.Join(t.TempDir(), "setting.yaml")
	if err := os.WriteFile(cfgPath, []byte("system:\n  trust-proxy: false\n"), 0644); err != nil {
		t.Fatalf("写入测试配置失败: %v", err)
	}
	if _, err := conf.InitConfig(cfgPath); err != nil {
		t.Fatalf("加载测试配置失败: %v", err)
	}

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	if err := db.AutoMigrate(&models.SystemConfig{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	if err := (&v1.SystemConfigService{}).CreateConfig(&models.SystemConfigReq{
		ConfigKey: key, ConfigValue: value, ConfigName: "限流阈值",
	}); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	t.Cleanup(func() { global.DB = nil })
}

// callLoginRateLimit 以指定 IP 调一次登录限流中间件，返回是否被放行
func callLoginRateLimit(ip string) bool {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/system/login", nil)
	c.Request.RemoteAddr = ip + ":12345"

	LoginRateLimit()(c)
	return !c.IsAborted()
}

func TestLoginRateLimitConfigurable(t *testing.T) {
	setupRateLimitConfig(t, "sys.rateLimit.login", "2")

	// 阈值改 2：第 3 次请求被拒
	ip := "10.99.0.1"
	if !callLoginRateLimit(ip) {
		t.Fatal("第1次应放行")
	}
	if !callLoginRateLimit(ip) {
		t.Fatal("第2次应放行")
	}
	if callLoginRateLimit(ip) {
		t.Error("阈值=2 时第3次应被拒")
	}
}

func TestLoginRateLimitDefault(t *testing.T) {
	// 无配置键（空库）→ 默认 5 次/分钟
	setupRateLimitConfig(t, "sys.unrelated.key", "x")

	ip := "10.99.0.2"
	for i := 1; i <= 5; i++ {
		if !callLoginRateLimit(ip) {
			t.Fatalf("默认阈值下第%d次应放行", i)
		}
	}
	if callLoginRateLimit(ip) {
		t.Error("默认阈值 5 时第6次应被拒")
	}
}

func TestCaptchaRateLimitConfigurable(t *testing.T) {
	setupRateLimitConfig(t, "sys.rateLimit.captcha", "1")

	gin.SetMode(gin.TestMode)
	call := func() bool {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/v1/system/captcha", nil)
		c.Request.RemoteAddr = "10.99.0.3:12345"
		CaptchaRateLimit()(c)
		return !c.IsAborted()
	}
	if !call() {
		t.Fatal("第1次应放行")
	}
	if call() {
		t.Error("阈值=1 时第2次应被拒")
	}
}

func TestGetRealIPXFFSpoofing(t *testing.T) {
	// trust-proxy: true 时，仅当直连对端是可信代理（环回/私网）才采纳 XFF
	cfgPath := filepath.Join(t.TempDir(), "setting.yaml")
	if err := os.WriteFile(cfgPath, []byte("system:\n  trust-proxy: true\n"), 0644); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	if _, err := conf.InitConfig(cfgPath); err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	newCtx := func(remoteAddr, xff string) *gin.Context {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Request.RemoteAddr = remoteAddr
		if xff != "" {
			c.Request.Header.Set("X-Forwarded-For", xff)
		}
		return c
	}

	// 公网直连客户端伪造 XFF → 忽略，用真实 RemoteAddr（限流按真实 IP 计数）
	if got := getRealIP(newCtx("203.0.113.10:1234", "1.2.3.4")); got != "203.0.113.10" {
		t.Errorf("公网直连伪造XFF: got %q, 期望 203.0.113.10", got)
	}
	// 可信代理（私网 nginx）转发 → 采纳最右非可信 IP
	if got := getRealIP(newCtx("172.18.0.2:1234", "198.51.100.7, 172.18.0.2")); got != "198.51.100.7" {
		t.Errorf("可信代理XFF: got %q, 期望 198.51.100.7", got)
	}
	// 客户端伪造最左 XFF（$proxy_add_x_forwarded_for 保留原头再追加真实 IP）：
	// 伪造最左 1.2.3.4 被忽略，取链尾真实客户端 IP
	if got := getRealIP(newCtx("127.0.0.1:1234", "1.2.3.4, 198.51.100.9")); got != "198.51.100.9" {
		t.Errorf("伪造最左XFF应被忽略: got %q, 期望 198.51.100.9", got)
	}
	// 多级代理链（客户端伪造最左 + 公网客户端 + 两级私网代理）：跳过可信代理，取最右非可信 IP
	if got := getRealIP(newCtx("127.0.0.1:1234", "1.2.3.4, 198.51.100.10, 172.18.0.5")); got != "198.51.100.10" {
		t.Errorf("多级代理链: got %q, 期望 198.51.100.10", got)
	}
	// 环回代理（同机 nginx）→ 采纳
	if got := getRealIP(newCtx("127.0.0.1:1234", "198.51.100.8")); got != "198.51.100.8" {
		t.Errorf("环回代理XFF: got %q, 期望 198.51.100.8", got)
	}
	// XFF 全为可信代理或非法值 → 回退 RemoteAddr
	if got := getRealIP(newCtx("10.0.0.5:1234", "10.0.0.2, garbage")); got != "10.0.0.5" {
		t.Errorf("全可信XFF应回退RemoteAddr: got %q, 期望 10.0.0.5", got)
	}
	// 无 XFF → RemoteAddr
	if got := getRealIP(newCtx("203.0.113.11:1234", "")); got != "203.0.113.11" {
		t.Errorf("无XFF: got %q, 期望 203.0.113.11", got)
	}
}
