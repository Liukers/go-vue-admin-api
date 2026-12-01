package core

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-vue-admin/conf"
	"go-vue-admin/global"

	"github.com/sirupsen/logrus"
)

// TestCleanExpiredLogs 日志文件按保留天数清理（配置值由调用方传入，此处验证清理语义）
func TestCleanExpiredLogs(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().AddDate(0, 0, -40).Format("2006-01-02") + ".log"
	recent := time.Now().AddDate(0, 0, -5).Format("2006-01-02") + ".log"
	for _, name := range []string{old, recent, "not-a-log.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0644); err != nil {
			t.Fatalf("造日志文件失败: %v", err)
		}
	}

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	// 保留 30 天：40 天前的删除，5 天前的与非日志文件保留
	cleanExpiredLogs(dir, 30, logger)
	if _, err := os.Stat(filepath.Join(dir, old)); !os.IsNotExist(err) {
		t.Error("超期日志应被删除")
	}
	if _, err := os.Stat(filepath.Join(dir, recent)); err != nil {
		t.Error("保留期内的日志不应被删")
	}
	if _, err := os.Stat(filepath.Join(dir, "not-a-log.txt")); err != nil {
		t.Error("非日志文件不应被删")
	}

	// 保留天数改 3：5 天前的也被清理（配置值生效）
	cleanExpiredLogs(dir, 3, logger)
	if _, err := os.Stat(filepath.Join(dir, recent)); !os.IsNotExist(err) {
		t.Error("保留天数改小后应清理更多文件")
	}
}

// TestCleanExpiredLogsExported 导出入口按 global.Config 的日志目录清理
func TestCleanExpiredLogsExported(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().AddDate(0, 0, -40).Format("2006-01-02") + ".log"
	if err := os.WriteFile(filepath.Join(dir, old), []byte("x"), 0644); err != nil {
		t.Fatalf("造日志文件失败: %v", err)
	}

	global.Config = &conf.Server{}
	global.Config.Zap.Director = dir
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	global.Log = logger
	t.Cleanup(func() { global.Config = nil; global.Log = nil })

	CleanExpiredLogs(30)
	if _, err := os.Stat(filepath.Join(dir, old)); !os.IsNotExist(err) {
		t.Error("导出入口应清理超期日志")
	}
}
