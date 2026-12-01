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
