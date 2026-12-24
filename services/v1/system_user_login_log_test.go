package v1

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-vue-admin/conf"
	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/util"
)

func TestRecordLoginLogStoresRawUserAgent(t *testing.T) {
	setupConfigDB(t)
	if err := global.DB.AutoMigrate(&models.LoginLog{}); err != nil {
		t.Fatalf("登录日志表迁移失败: %v", err)
	}
	if err := (&SystemSettingService{}).UpdateSetting(&models.SystemSetting{EnableOperationLog: 1, EnableLoginLog: 1}); err != nil {
		t.Fatalf("开启登录日志失败: %v", err)
	}

	s := &SystemUserService{}
	ua := "PostmanRuntime/7.36.0"
	s.recordLoginLog("admin", "127.0.0.1", ua, 1, "登录成功")
	WaitLoginLogsFlushed(2 * time.Second)
	for i := 0; i < 20; i++ {
		var count int64
		global.DB.Model(&models.LoginLog{}).Count(&count)
		if count > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	var log models.LoginLog
	if err := global.DB.Where("username = ?", "admin").First(&log).Error; err != nil {
		t.Fatalf("查询登录日志失败: %v", err)
	}
	if log.UserAgent != ua || log.Browser != "Postman" || log.OS != "Unknown" {
		t.Errorf("登录日志客户端信息错误: %+v", log)
	}
}

func TestLoginStoresRawUserAgent(t *testing.T) {
	setupConfigDB(t)
	if err := global.DB.AutoMigrate(&models.LoginLog{}, &models.SystemLoginSession{}); err != nil {
		t.Fatalf("登录日志与会话表迁移失败: %v", err)
	}
	if err := (&SystemSettingService{}).UpdateSetting(&models.SystemSetting{EnableOperationLog: 1, EnableLoginLog: 1}); err != nil {
		t.Fatalf("开启登录日志失败: %v", err)
	}
	t.Setenv("GOVUEADMIN_TEST_CAPTCHA", "0000")
	configPath := filepath.Join(t.TempDir(), "setting.yaml")
	if err := os.WriteFile(configPath, []byte("jwt:\n  signing-key: test-signing-key\n"), 0600); err != nil {
		t.Fatalf("写入测试 JWT 配置失败: %v", err)
	}
	if _, err := conf.InitConfig(configPath); err != nil {
		t.Fatalf("初始化测试 JWT 配置失败: %v", err)
	}
	user := createUser(t, "ua_login")
	user.Password = util.BcryptHash("Test#12345")
	user.Status = 1
	user.RoleID = 1
	if err := global.DB.Save(&user).Error; err != nil {
		t.Fatalf("准备登录用户失败: %v", err)
	}

	ua := "e2e-debug/1.0"
	_, err := (&SystemUserService{}).Login(&models.SystemUserLoginReq{
		Username: "ua_login", Password: "Test#12345", CaptchaId: "e2e", CaptchaCode: "0000",
	}, "127.0.0.1", ua)
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	WaitLoginLogsFlushed(2 * time.Second)

	var log models.LoginLog
	if err := global.DB.Where("username = ?", "ua_login").First(&log).Error; err != nil {
		t.Fatalf("查询登录日志失败: %v", err)
	}
	if log.UserAgent != ua || log.Browser != "Unknown" {
		t.Errorf("登录日志未保存原始 UA: %+v", log)
	}
}
