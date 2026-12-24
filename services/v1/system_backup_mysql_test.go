package v1

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"go-vue-admin/conf"
	"go-vue-admin/global"
	"go-vue-admin/models"

	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestMySQLBackupAndRestoreIntegration 真实 MySQL 8 集成测试：
// 覆盖 sqlite 单测无法触达的 MySQL 分支（information_schema、SHOW CREATE TABLE、
// 一致性快照、反斜杠/二进制转义及 go-sql-driver 的 []byte/time.Time 行扫描与恢复）。
// 默认跳过；设置 GOVUEADMIN_MYSQL_INTEGRATION=1 时读取 ../../setting.yaml
// 连接 MySQL，在独立临时库 go_vue_admin_bak_it 上验证，绝不触碰 dev 业务库。
func TestMySQLBackupAndRestoreIntegration(t *testing.T) {
	if os.Getenv("GOVUEADMIN_MYSQL_INTEGRATION") != "1" {
		t.Skip("设置 GOVUEADMIN_MYSQL_INTEGRATION=1 以运行真实 MySQL 备份/恢复集成测试")
	}

	v := viper.New()
	v.SetConfigFile("../../setting.yaml")
	if err := v.ReadInConfig(); err != nil {
		t.Fatalf("读取 setting.yaml 失败: %v", err)
	}
	var cfg conf.Server
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	if cfg.Mysql.Path == "" || cfg.Mysql.Path == "mysql" {
		cfg.Mysql.Path = "127.0.0.1"
	}

	// 独立临时库（root 有建库权限；无权限时明确失败提示）
	adminDSN := fmt.Sprintf("%s:%s@tcp(%s:%s)/?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.Mysql.Username, cfg.Mysql.Password, cfg.Mysql.Path, cfg.Mysql.Port)
	adminDB, err := gorm.Open(mysql.Open(adminDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接 MySQL 失败: %v", err)
	}
	_ = adminDB.Exec("DROP DATABASE IF EXISTS go_vue_admin_bak_it").Error
	if err := adminDB.Exec("CREATE DATABASE go_vue_admin_bak_it DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		t.Fatalf("创建临时测试库失败（需建库权限）: %v", err)
	}
	t.Cleanup(func() {
		_ = adminDB.Exec("DROP DATABASE IF EXISTS go_vue_admin_bak_it").Error
		_ = adminDB.Exec("DROP DATABASE IF EXISTS go_vue_admin_bak_it_safety").Error
	})

	itMysql := cfg.Mysql
	itMysql.DbName = "go_vue_admin_bak_it"
	itDB, err := gorm.Open(mysql.Open(itMysql.Dsn()), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接临时库失败: %v", err)
	}

	// 覆盖 MySQL 反斜杠转义、引号、分号、换行、二进制、NULL 和微秒时间。
	if err := itDB.Exec("CREATE TABLE bak_item (id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT, name VARCHAR(128), note TEXT NULL, payload BLOB NULL, created_at DATETIME(6)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4").Error; err != nil {
		t.Fatalf("建测试表失败: %v", err)
	}
	now := time.Now().Truncate(time.Microsecond)
	specialName := "C:\\tmp\\O'Brien; 中文"
	specialNote := "第一行\n第二行; '引号' \\ 结束"
	specialPayload := []byte{0, 1, 2, '\\', '\'', 0xff}
	if err := itDB.Exec("INSERT INTO bak_item (name, note, payload, created_at) VALUES (?, ?, ?, ?), (?, NULL, NULL, ?)",
		specialName, specialNote, specialPayload, now, "空备注", now).Error; err != nil {
		t.Fatalf("插入测试数据失败: %v", err)
	}

	// 1. 直接验证 exportSQL（修复前在 SHOW FULL TABLES 的 Scan 处即报错）
	var buf strings.Builder
	if err := exportSQL(itDB, &buf); err != nil {
		t.Fatalf("MySQL exportSQL 失败: %v", err)
	}
	stmts := splitSQLStatements(buf.String())
	if len(stmts) < 3 {
		t.Fatalf("导出语句数异常: %d", len(stmts))
	}

	// 2. 走完整 service：CreateBackup → 破坏数据 → RestoreBackup → 数据还原
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	global.Log = logger
	global.DB = itDB
	t.Cleanup(func() { global.DB = nil })

	t.Chdir(t.TempDir())
	if err := global.DB.AutoMigrate(&models.SystemBackupRecord{}, &models.SystemScheduledTask{}); err != nil {
		t.Fatalf("建备份与任务记录表失败: %v", err)
	}

	s := &SystemBackupService{}
	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("MySQL CreateBackup 失败: %v", err)
	}
	if record.Status != 1 || record.FileSize <= 0 {
		t.Fatalf("备份记录异常: %+v", record)
	}

	if err := itDB.Exec("DELETE FROM bak_item").Error; err != nil {
		t.Fatalf("清空测试表失败: %v", err)
	}
	if err := s.RestoreBackup(record.ID); err != nil {
		t.Fatalf("MySQL RestoreBackup 失败: %v", err)
	}

	var count int64
	itDB.Raw("SELECT COUNT(*) FROM bak_item").Scan(&count)
	if count != 2 {
		t.Errorf("恢复后行数 = %d, 期望 2", count)
	}
	var backupRecordCount int64
	itDB.Raw("SELECT COUNT(*) FROM system_backup_record").Scan(&backupRecordCount)
	if backupRecordCount != 2 {
		t.Errorf("恢复后备份记录数 = %d, 期望目标备份与安全备份共 2 条", backupRecordCount)
	}
	var restoredName, restoredNote string
	var restoredPayload []byte
	var restoredTime time.Time
	if err := itDB.Raw("SELECT name, note, payload, created_at FROM bak_item WHERE name = ?", specialName).
		Row().Scan(&restoredName, &restoredNote, &restoredPayload, &restoredTime); err != nil {
		t.Fatalf("读取特殊字符恢复结果失败: %v", err)
	}
	if restoredName != specialName || restoredNote != specialNote {
		t.Errorf("特殊字符还原不一致: name=%q note=%q", restoredName, restoredNote)
	}
	if !bytes.Equal(restoredPayload, specialPayload) {
		t.Errorf("二进制还原不一致: got %v want %v", restoredPayload, specialPayload)
	}
	if !restoredTime.Equal(now) {
		t.Errorf("时间还原不一致: got %v want %v", restoredTime, now)
	}
	fmt.Printf("MySQL 8 集成验证通过：备份 %s (%d 字节)，恢复 2 行数据一致\n", record.FileName, record.FileSize)
}
