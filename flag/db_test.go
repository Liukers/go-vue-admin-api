package flag

import (
	"io"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"

	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestResetAdminPasswordCascadesSessions 重置管理员密码（递增 password_version）后
// 应级联清理其登录会话（best-effort），避免在线列表残留"幽灵会话"
func TestResetAdminPasswordCascadesSessions(t *testing.T) {
	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	t.Cleanup(func() { global.DB = nil })

	if err := db.AutoMigrate(&models.SystemUser{}, &models.SystemLoginSession{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}

	admin := models.SystemUser{Username: "admin", Password: "old-hash", PasswordVersion: 2}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("创建admin失败: %v", err)
	}
	now := models.LocalTime(time.Now())
	if err := db.Create(&models.SystemLoginSession{
		JTI: "jti-admin", UserID: admin.ID, Username: "admin",
		LoginTime: now, ExpiresAt: models.LocalTime(time.Now().Add(time.Hour)),
		CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	ResetAdminPassword()

	var version int
	db.Raw("SELECT password_version FROM system_user WHERE id = ?", admin.ID).Scan(&version)
	if version != 3 {
		t.Errorf("password_version = %d, 期望 3（递增使旧token失效）", version)
	}
	var sessionCount int64
	db.Model(&models.SystemLoginSession{}).Where("user_id = ?", admin.ID).Count(&sessionCount)
	if sessionCount != 0 {
		t.Errorf("重置密码后剩余会话 %d 条, 期望 0", sessionCount)
	}
}
