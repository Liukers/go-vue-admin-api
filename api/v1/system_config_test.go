package v1

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	servicesv1 "go-vue-admin/services/v1"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupConfigApiDB 准备配置库并写入两个测试键（经 service 写入触发缓存失效）
func setupConfigApiDB(t *testing.T) {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	if err := db.AutoMigrate(&models.SystemConfig{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	// 内置键只能直接落库（接口创建的一律非内置）；经 service 写一条非内置键触发缓存失效
	for _, kv := range [][2]string{
		{constants.ConfigKeyLoginMaxRetry, "5"},
		{constants.ConfigKeyLoginLockMinutes, "30"},
	} {
		if err := global.DB.Create(&models.SystemConfig{
			ConfigKey: kv[0], ConfigValue: kv[1], ConfigName: "测试", BuiltIn: true,
		}).Error; err != nil {
			t.Fatalf("写入内置配置失败: %v", err)
		}
	}
	if err := (&servicesv1.SystemConfigService{}).CreateConfig(&models.SystemConfigReq{
		ConfigKey: "sys.custom.plain", ConfigValue: "x", ConfigName: "非内置",
	}); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	t.Cleanup(func() { global.DB = nil })
}

// doConfigRequest 执行 handler 并解析统一响应
func doConfigRequest(t *testing.T, handler func(c *gin.Context), method, target string, body io.Reader) res.Response {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, body)
	if body != nil {
		c.Request.Header.Set("Content-Type", "application/json")
	}
	handler(c)

	var resp res.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是合法JSON: %v (%s)", err, w.Body.String())
	}
	return resp
}

func TestGetConfigValues(t *testing.T) {
	setupConfigApiDB(t)
	a := &SystemConfigApi{}

	// 多键返回 + 缺失键跳过
	resp := doConfigRequest(t, a.GetConfigValues, "GET",
		"/api/v1/system/configs/values?keys="+constants.ConfigKeyLoginMaxRetry+",sys.not.exist,"+constants.ConfigKeyLoginLockMinutes, nil)
	if resp.Code != res.SuccessCode {
		t.Fatalf("code = %d", resp.Code)
	}
	list, ok := resp.Data.([]interface{})
	if !ok || len(list) != 2 {
		t.Fatalf("data = %v, 期望 2 条（缺失键跳过）", resp.Data)
	}
	first := list[0].(map[string]interface{})
	if first["configKey"] != constants.ConfigKeyLoginMaxRetry || first["configValue"] != "5" {
		t.Errorf("首条 = %v", first)
	}

	// 空 keys 参数：返回空数组而非报错
	resp = doConfigRequest(t, a.GetConfigValues, "GET", "/api/v1/system/configs/values", nil)
	if resp.Code != res.SuccessCode {
		t.Fatalf("空keys code = %d", resp.Code)
	}
	if list, ok := resp.Data.([]interface{}); !ok || len(list) != 0 {
		t.Errorf("空keys应返回空数组, data = %v", resp.Data)
	}
}

func TestUpdateConfigByKey(t *testing.T) {
	setupConfigApiDB(t)
	a := &SystemConfigApi{}
	svc := &servicesv1.SystemConfigService{}

	// 改值生效 + 缓存失效（读缓存能拿到新值）
	resp := doConfigRequest(t, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "key", Value: constants.ConfigKeyLoginMaxRetry}}
		a.UpdateConfigByKey(c)
	}, "PUT", "/api/v1/system/configs/key/"+constants.ConfigKeyLoginMaxRetry,
		strings.NewReader(`{"configValue":"3"}`))
	if resp.Code != res.SuccessCode {
		t.Fatalf("code = %d (%v)", resp.Code, resp.Message)
	}
	if value, _ := svc.GetConfigValue(constants.ConfigKeyLoginMaxRetry); value != "3" {
		t.Errorf("改后读取 = %q, 期望 3（缓存已失效）", value)
	}

	// 非内置键：拒绝（该端点仅允许修改内置配置）
	resp = doConfigRequest(t, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "key", Value: "sys.custom.plain"}}
		a.UpdateConfigByKey(c)
	}, "PUT", "/api/v1/system/configs/key/sys.custom.plain",
		strings.NewReader(`{"configValue":"1"}`))
	if resp.Code != res.ErrorCodeBusinessError {
		t.Errorf("非内置键 code = %d, 期望 %d", resp.Code, res.ErrorCodeBusinessError)
	}

	// 值语义校验：maxRetry 超出 1-20 区间被拒
	resp = doConfigRequest(t, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "key", Value: constants.ConfigKeyLoginMaxRetry}}
		a.UpdateConfigByKey(c)
	}, "PUT", "/api/v1/system/configs/key/"+constants.ConfigKeyLoginMaxRetry,
		strings.NewReader(`{"configValue":"999"}`))
	if resp.Code != res.ErrorCodeParamInvalid {
		t.Errorf("越界值 code = %d, 期望 %d", resp.Code, res.ErrorCodeParamInvalid)
	}

	// 不存在的键：业务错误，不自动创建
	resp = doConfigRequest(t, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "key", Value: "sys.not.exist"}}
		a.UpdateConfigByKey(c)
	}, "PUT", "/api/v1/system/configs/key/sys.not.exist",
		strings.NewReader(`{"configValue":"1"}`))
	if resp.Code != res.ErrorCodeBusinessError {
		t.Errorf("不存在键 code = %d, 期望 %d", resp.Code, res.ErrorCodeBusinessError)
	}
	var count int64
	global.DB.Model(&models.SystemConfig{}).Where("config_key = ?", "sys.not.exist").Count(&count)
	if count != 0 {
		t.Error("不存在的键不应被自动创建")
	}
}

func TestRuntimeReadSysPrefixOnly(t *testing.T) {
	setupConfigApiDB(t)
	a := &SystemConfigApi{}

	// 非 sys. 前缀的键即使存在也不允许通过运行时端点读取
	if err := global.DB.Create(&models.SystemConfig{
		ConfigKey: "app.secret.token", ConfigValue: "s3cret", ConfigName: "模拟敏感配置",
	}).Error; err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}

	// 单键读取：非 sys. 前缀返回业务错误
	resp := doConfigRequest(t, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "key", Value: "app.secret.token"}}
		a.GetConfigByKey(c)
	}, "GET", "/api/v1/system/configs/key/app.secret.token", nil)
	if resp.Code != res.ErrorCodeParamInvalid {
		t.Errorf("非sys前缀 code = %d, 期望 %d", resp.Code, res.ErrorCodeParamInvalid)
	}
	if strings.Contains(resp.Message, "s3cret") {
		t.Error("错误响应不得泄露配置值")
	}

	// 批量读取：非 sys. 前缀键被跳过（不报错、不返回）
	resp = doConfigRequest(t, a.GetConfigValues, "GET",
		"/api/v1/system/configs/values?keys=app.secret.token,"+constants.ConfigKeyLoginMaxRetry, nil)
	list, ok := resp.Data.([]interface{})
	if !ok || len(list) != 1 {
		t.Fatalf("data = %v, 期望仅 1 条 sys. 前缀键", resp.Data)
	}
	if body, _ := json.Marshal(resp.Data); strings.Contains(string(body), "s3cret") {
		t.Error("批量读取不得返回非 sys. 前缀键的值")
	}
}

func TestUpdateConfigByKeyAllowsEmptyIPList(t *testing.T) {
	setupConfigApiDB(t)
	a := &SystemConfigApi{}
	svc := &servicesv1.SystemConfigService{}

	for _, key := range []string{constants.ConfigKeyLoginIPWhitelist, constants.ConfigKeyLoginIPBlacklist} {
		if err := global.DB.Create(&models.SystemConfig{
			ConfigKey: key, ConfigValue: "127.0.0.1", ConfigName: "测试", BuiltIn: true,
		}).Error; err != nil {
			t.Fatalf("写入 IP 测试配置失败: %v", err)
		}
		resp := doConfigRequest(t, func(c *gin.Context) {
			c.Params = gin.Params{{Key: "key", Value: key}}
			a.UpdateConfigByKey(c)
		}, "PUT", "/api/v1/system/configs/key/"+key, strings.NewReader(`{"configValue":""}`))
		if resp.Code != res.SuccessCode {
			t.Errorf("%s 清空失败: code=%d message=%s", key, resp.Code, resp.Message)
		}
		if value, found := svc.GetConfigValue(key); !found || value != "" {
			t.Errorf("%s 清空后 value=%q found=%v", key, value, found)
		}
	}

	resp := doConfigRequest(t, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "key", Value: constants.ConfigKeyLoginMaxRetry}}
		a.UpdateConfigByKey(c)
	}, "PUT", "/api/v1/system/configs/key/"+constants.ConfigKeyLoginMaxRetry,
		strings.NewReader(`{"configValue":""}`))
	if resp.Code != res.ErrorCodeParamInvalid {
		t.Errorf("数值键空值仍应按规则拒绝: code=%d", resp.Code)
	}
}
