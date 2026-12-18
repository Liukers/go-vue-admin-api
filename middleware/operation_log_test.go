package middleware

import (
	"net/http/httptest"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	v1 "go-vue-admin/services/v1"

	"github.com/gin-gonic/gin"
)

// setupOperationLogEnv 准备操作日志环境：日志表 + 开启操作日志的配置
func setupOperationLogEnv(t *testing.T) {
	t.Helper()
	setupBlacklistDB(t) // 复用其 sqlite/global.Log 初始化
	if err := global.DB.AutoMigrate(&models.OperationLog{}, &models.SystemConfig{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	// 开启操作日志开关（经 service 写入触发配置缓存失效）
	if err := (&v1.SystemConfigService{}).CreateConfig(&models.SystemConfigReq{
		ConfigKey: constants.ConfigKeyLogOperation, ConfigValue: "1", ConfigName: "操作日志开关",
	}); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
}

// runOperationLog 在 OperationLog 中间件下执行 handler，并等待异步日志落库
func runOperationLog(t *testing.T, handler gin.HandlerFunc) {
	t.Helper()
	// 用真实引擎注册中间件链：中间件在 c.Next() 返回后才能读到 handler 写入的 bizCode
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/system/test", OperationLog(), handler)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/system/test", nil))
	// 日志经异步队列写库，等待消费完成
	WaitOperationLogsFlushed(2 * time.Second)
	// 工作协程落库与队列消费存在毫秒级窗口，轮询兜底
	for i := 0; i < 20; i++ {
		var count int64
		global.DB.Model(&models.OperationLog{}).Count(&count)
		if count > 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func lastOperationLog(t *testing.T) models.OperationLog {
	t.Helper()
	var log models.OperationLog
	if err := global.DB.Order("id DESC").First(&log).Error; err != nil {
		t.Fatalf("查询操作日志失败: %v", err)
	}
	return log
}

func TestOperationLogBizCodeFailure(t *testing.T) {
	setupOperationLogEnv(t)

	// HTTP 200 + 业务码 1000（参数错误）→ 日志必须记为失败，错误信息带业务消息
	runOperationLog(t, func(c *gin.Context) {
		res.FailWithMessage(c, res.ErrorCodeParamInvalid, "配置键只能由字母组成")
	})

	log := lastOperationLog(t)
	if log.Status != 2 {
		t.Errorf("业务失败应记为失败(status=2), 实际 %d", log.Status)
	}
	if log.ErrorMessage == "" {
		t.Error("业务失败应把业务消息写入 ErrorMessage")
	}
}

func TestOperationLogBizCodeSuccess(t *testing.T) {
	setupOperationLogEnv(t)

	runOperationLog(t, func(c *gin.Context) {
		res.Success(c, nil)
	})

	log := lastOperationLog(t)
	if log.Status != 1 {
		t.Errorf("业务成功应记为成功(status=1), 实际 %d", log.Status)
	}
}
