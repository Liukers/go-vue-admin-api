package v1

import (
	"io"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	servicesv1 "go-vue-admin/services/v1"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// logClearDBSeq 同一测试内多次 setup 时区分内存库名（共享缓存 DSN 按名字隔离）
var logClearDBSeq int

// setupLogClearDB 准备日志表与配置库（配置经 service 写入以触发缓存失效）
func setupLogClearDB(t *testing.T, retentionDays string) {
	t.Helper()
	logClearDBSeq++

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	dsn := "file:" + t.Name() + "_" + strconv.Itoa(logClearDBSeq) + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	if err := db.AutoMigrate(&models.OperationLog{}, &models.SystemConfig{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	if retentionDays != "" {
		if err := (&servicesv1.SystemConfigService{}).CreateConfig(&models.SystemConfigReq{
			ConfigKey: constants.ConfigKeyLogRetentionDays, ConfigValue: retentionDays, ConfigName: "日志保留天数",
		}); err != nil {
			t.Fatalf("写入配置失败: %v", err)
		}
	} else {
		// 无配置用例：写一个无关键强制缓存失效，避免上一用例的缓存残留串值
		if err := (&servicesv1.SystemConfigService{}).CreateConfig(&models.SystemConfigReq{
			ConfigKey: "sys.test.flush", ConfigValue: "1", ConfigName: "缓存隔离",
		}); err != nil {
			t.Fatalf("写入配置失败: %v", err)
		}
	}
	t.Cleanup(func() { global.DB = nil })
}

// createOperationLogAt 造一条指定时间的操作日志
func createOperationLogAt(t *testing.T, daysAgo int) {
	t.Helper()
	log := models.OperationLog{
		Username:  "tester",
		Method:    "GET",
		Path:      "/x",
		CreatedAt: models.LocalTime(time.Now().AddDate(0, 0, -daysAgo)),
	}
	if err := global.DB.Create(&log).Error; err != nil {
		t.Fatalf("造日志失败: %v", err)
	}
}

func operationLogCount(t *testing.T) int64 {
	t.Helper()
	var count int64
	global.DB.Model(&models.OperationLog{}).Count(&count)
	return count
}

func TestClearOperationLogDefaultDaysFromConfig(t *testing.T) {
	// 配置保留 7 天：10 天前的删除、1 天前的保留
	setupLogClearDB(t, "7")
	createOperationLogAt(t, 10)
	createOperationLogAt(t, 1)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("DELETE", "/api/v1/system/operation-logs", nil)

	a := &SystemLogApi{}
	a.ClearOperationLog(c)

	if got := operationLogCount(t); got != 1 {
		t.Errorf("保留7天清理后剩余 %d 条, 期望 1（10天前的应被删）", got)
	}
}

func TestClearOperationLogDefaultDaysFallback(t *testing.T) {
	// 无配置键 → 默认 30 天：40 天前的删除、10 天前的保留
	setupLogClearDB(t, "")
	createOperationLogAt(t, 40)
	createOperationLogAt(t, 10)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("DELETE", "/api/v1/system/operation-logs", nil)

	a := &SystemLogApi{}
	a.ClearOperationLog(c)

	if got := operationLogCount(t); got != 1 {
		t.Errorf("默认30天清理后剩余 %d 条, 期望 1", got)
	}
}

func TestClearOperationLogDaysParsing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	call := func(query string) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("DELETE", "/api/v1/system/operation-logs"+query, nil)
		a := &SystemLogApi{}
		a.ClearOperationLog(c)
	}

	// ?days=abc 解析失败 → 回退默认 30 天（不是清空全部）
	setupLogClearDB(t, "")
	createOperationLogAt(t, 10)
	call("?days=abc")
	if got := operationLogCount(t); got != 1 {
		t.Errorf("days=abc 应回退默认30天（10天前的保留）, 剩余 %d 条", got)
	}

	// ?days=-5 负数 → 回退默认
	setupLogClearDB(t, "")
	createOperationLogAt(t, 10)
	call("?days=-5")
	if got := operationLogCount(t); got != 1 {
		t.Errorf("days=-5 应回退默认30天, 剩余 %d 条", got)
	}

	// 仅显式 days=0 才清空全部
	setupLogClearDB(t, "")
	createOperationLogAt(t, 10)
	call("?days=0")
	if got := operationLogCount(t); got != 0 {
		t.Errorf("days=0 应清空全部, 剩余 %d 条", got)
	}
}
