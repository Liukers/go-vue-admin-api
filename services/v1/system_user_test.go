package v1

import (
	"io"
	"strings"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"

	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupUserDB 用 sqlite 内存库替代全局依赖并迁移用户表
func setupUserDB(t *testing.T) {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	dsn := "file:" + strings.NewReplacer("/", "_", " ", "_").Replace(t.Name()) + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db

	if err := db.AutoMigrate(&models.SystemUser{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	// 配置表一并迁移：消费点（登录锁定阈值等）读配置时不再因表缺失刷错误日志；
	// 并重置包级配置缓存，避免用例间串值
	if err := db.AutoMigrate(&models.SystemConfig{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	invalidateConfigCache()
	t.Cleanup(func() {
		invalidateConfigCache()
		global.DB = nil
	})
}

func createUser(t *testing.T, username string) models.SystemUser {
	t.Helper()
	user := models.SystemUser{Username: username, Password: "x"}
	if err := global.DB.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return user
}

func TestHandleLoginFailureCounting(t *testing.T) {
	setupUserDB(t)
	s := &SystemUserService{}
	user := createUser(t, "loginfail")

	// 前4次失败：计数累加但不锁定
	for i := 1; i <= 4; i++ {
		s.handleLoginFailure(user.ID, user.Username)
		var got models.SystemUser
		if err := global.DB.First(&got, user.ID).Error; err != nil {
			t.Fatalf("查询用户失败: %v", err)
		}
		if got.LoginFailCount != i {
			t.Fatalf("第%d次失败后计数 = %d, 期望 %d", i, got.LoginFailCount, i)
		}
		if got.LockedUntil != nil && time.Time(*got.LockedUntil).After(time.Now()) {
			t.Fatalf("第%d次失败不应锁定", i)
		}
	}
}

func TestHandleLoginFailureLockThreshold(t *testing.T) {
	setupUserDB(t)
	s := &SystemUserService{}
	user := createUser(t, "lockme")

	// 第5次失败触发锁定，锁定时间约30分钟
	for i := 0; i < 5; i++ {
		s.handleLoginFailure(user.ID, user.Username)
	}

	var got models.SystemUser
	if err := global.DB.First(&got, user.ID).Error; err != nil {
		t.Fatalf("查询用户失败: %v", err)
	}
	if got.LoginFailCount != 5 {
		t.Errorf("失败计数 = %d, 期望 5", got.LoginFailCount)
	}
	if got.LockedUntil == nil {
		t.Fatal("第5次失败应锁定账户")
	}
	lockedUntil := time.Time(*got.LockedUntil)
	if lockedUntil.Before(time.Now().Add(25*time.Minute)) || lockedUntil.After(time.Now().Add(35*time.Minute)) {
		t.Errorf("锁定时长异常: 锁定至 %v", lockedUntil)
	}

	// 已锁定后继续失败：条件仍命中，锁定时间从本次失败重新起算（顺延）
	s.handleLoginFailure(user.ID, user.Username)
	var after models.SystemUser
	if err := global.DB.First(&after, user.ID).Error; err != nil {
		t.Fatalf("查询用户失败: %v", err)
	}
	if after.LoginFailCount != 6 {
		t.Errorf("锁定后失败计数 = %d, 期望 6", after.LoginFailCount)
	}
	if after.LockedUntil == nil || !time.Time(*after.LockedUntil).After(lockedUntil) {
		t.Error("锁定后继续失败应顺延锁定时间")
	}
}
