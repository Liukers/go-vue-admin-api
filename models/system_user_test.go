package models_test

import (
	"errors"
	"testing"

	"go-vue-admin/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupModelDB 打开独立的 sqlite 内存库
func setupModelDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	return db
}

func TestSystemUserSoftDelete(t *testing.T) {
	db := setupModelDB(t)
	if err := db.AutoMigrate(&models.SystemUser{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}

	user := models.SystemUser{Username: "softdel", Password: "x"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}

	// 软删除：普通查询查不到，Unscoped 仍可见
	if err := db.Delete(&user).Error; err != nil {
		t.Fatalf("删除用户失败: %v", err)
	}
	var found models.SystemUser
	err := db.First(&found, user.ID).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("软删除后普通查询 err = %v, 期望 ErrRecordNotFound", err)
	}
	var unscoped models.SystemUser
	if err := db.Unscoped().First(&unscoped, user.ID).Error; err != nil {
		t.Errorf("Unscoped 应能查到软删除记录: %v", err)
	}
	if unscoped.DeletedAt.Time.IsZero() {
		t.Error("DeletedAt 应已设置")
	}
}

func TestSystemUserRecreateAfterSoftDelete(t *testing.T) {
	db := setupModelDB(t)
	if err := db.AutoMigrate(&models.SystemUser{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}

	// username 现为普通索引（唯一索引已在迁移中降级）：
	// 软删除后重建同名用户必须成功
	user := models.SystemUser{Username: "recreated", Password: "x"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	if err := db.Delete(&user).Error; err != nil {
		t.Fatalf("删除用户失败: %v", err)
	}

	var revived models.SystemUser
	if err := db.Create(&models.SystemUser{Username: "recreated", Password: "y"}).Error; err != nil {
		t.Fatalf("软删除后重建同名用户失败: %v（唯一索引残留?）", err)
	}
	// 普通查询只能查到新用户
	if err := db.First(&revived, "username = ?", "recreated").Error; err != nil {
		t.Fatalf("查询新用户失败: %v", err)
	}
	if revived.Password != "y" {
		t.Errorf("查到的应是新用户, password = %q", revived.Password)
	}
	// Unscoped 下两条记录共存
	var total int64
	db.Unscoped().Model(&models.SystemUser{}).Where("username = ?", "recreated").Count(&total)
	if total != 2 {
		t.Errorf("Unscoped 同名记录数 = %d, 期望 2", total)
	}
}
