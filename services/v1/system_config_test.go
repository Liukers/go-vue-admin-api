package v1

import (
	"errors"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"

	"gorm.io/gorm"
)

// setupConfigDB 准备配置表与旧设置表，并重置全局配置缓存（缓存是包级状态，用例间必须隔离）
func setupConfigDB(t *testing.T) *gorm.DB {
	t.Helper()

	setupUserDB(t) // 复用其 sqlite 初始化（global.DB/Log）
	if err := global.DB.AutoMigrate(&models.SystemConfig{}, &models.SystemSetting{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	invalidateConfigCache()
	t.Cleanup(invalidateConfigCache)
	return global.DB
}

func createConfig(t *testing.T, s *SystemConfigService, key, value string) {
	t.Helper()
	if err := s.CreateConfig(&models.SystemConfigReq{
		ConfigKey: key, ConfigValue: value, ConfigName: "测试-" + key,
	}); err != nil {
		t.Fatalf("创建配置 %s 失败: %v", key, err)
	}
}

func TestConfigCRUD(t *testing.T) {
	setupConfigDB(t)
	s := &SystemConfigService{}

	createConfig(t, s, "sys.custom.name", "hello")

	// 列表 + keyword 模糊匹配
	configs, total, err := s.ListConfigs(1, 10, "custom")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 1 || len(configs) != 1 || configs[0].ConfigValue != "hello" {
		t.Errorf("列表 = %v(total=%d)", configs, total)
	}
	_, total, _ = s.ListConfigs(1, 10, "不存在的关键词")
	if total != 0 {
		t.Errorf("无匹配时 total = %d, 期望 0", total)
	}

	// 更新值
	var cfg models.SystemConfig
	global.DB.Where("config_key = ?", "sys.custom.name").First(&cfg)
	if err := s.UpdateConfig(cfg.ID, &models.SystemConfigReq{ConfigValue: "world", ConfigName: "新名称"}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	value, found := s.GetConfigValue("sys.custom.name")
	if !found || value != "world" {
		t.Errorf("更新后读取 = %q(found=%v), 期望 world", value, found)
	}

	// 非内置键允许改键名
	if err := s.UpdateConfig(cfg.ID, &models.SystemConfigReq{ConfigKey: "sys.custom.renamed", ConfigValue: "world", ConfigName: "新名称"}); err != nil {
		t.Fatalf("改键名失败: %v", err)
	}
	if _, found := s.GetConfigValue("sys.custom.renamed"); !found {
		t.Error("改键名后新键应可读")
	}

	// 删除
	if err := s.DeleteConfig(cfg.ID); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, found := s.GetConfigValue("sys.custom.renamed"); found {
		t.Error("删除后键应不存在")
	}
}

func TestConfigKeyValidation(t *testing.T) {
	setupConfigDB(t)
	s := &SystemConfigService{}

	// 唯一冲突
	createConfig(t, s, "sys.dup.key", "1")
	err := s.CreateConfig(&models.SystemConfigReq{ConfigKey: "sys.dup.key", ConfigValue: "2", ConfigName: "重复"})
	assertAppErrCode(t, err, res.ErrorCodeBusinessError)

	// 格式校验：只允许字母/数字/点号分段（大写允许，内置键含 camelCase 段）
	for _, badKey := range []string{"sys_log", "sys..log", "sys.log.", ".sys.log", "sys log", "sys.log!", "sys.rate-limit"} {
		err := s.CreateConfig(&models.SystemConfigReq{ConfigKey: badKey, ConfigValue: "1", ConfigName: "x"})
		if err == nil {
			t.Errorf("非法键 %q 应被拒", badKey)
		}
	}
	// 合法键（含 camelCase 段，与内置键风格一致）
	for _, goodKey := range []string{"sys.v2.retry", "sys.login.maxRetry", "A"} {
		if err := s.CreateConfig(&models.SystemConfigReq{ConfigKey: goodKey, ConfigValue: "3", ConfigName: "合法"}); err != nil {
			t.Errorf("合法键 %q 应通过: %v", goodKey, err)
		}
	}
}

func TestBuiltinConfigProtection(t *testing.T) {
	db := setupConfigDB(t)
	s := &SystemConfigService{}

	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("内置键迁移失败: %v", err)
	}

	var builtin models.SystemConfig
	if err := global.DB.Where("config_key = ?", constants.ConfigKeyLogOperation).First(&builtin).Error; err != nil {
		t.Fatalf("内置键不存在: %v", err)
	}

	// 内置键拒绝删除
	assertAppErrCode(t, s.DeleteConfig(builtin.ID), res.ErrorCodeBusinessError)

	// 内置键拒绝改键名
	assertAppErrCode(t, s.UpdateConfig(builtin.ID, &models.SystemConfigReq{
		ConfigKey: "sys.log.renamed", ConfigValue: "1", ConfigName: builtin.ConfigName,
	}), res.ErrorCodeBusinessError)

	// 内置键允许改 value/remark
	if err := s.UpdateConfig(builtin.ID, &models.SystemConfigReq{
		ConfigValue: "1", ConfigName: builtin.ConfigName, Remark: "改备注",
	}); err != nil {
		t.Fatalf("内置键改值失败: %v", err)
	}
	if value, _ := s.GetConfigValue(constants.ConfigKeyLogOperation); value != "1" {
		t.Errorf("内置键值 = %q, 期望 1", value)
	}
}

func TestEnsureBuiltinConfigsMigration(t *testing.T) {
	db := setupConfigDB(t)

	// 老库：system_setting 已有用户配置（操作日志开、登录日志关）
	if err := db.Create(&models.SystemSetting{EnableOperationLog: 1, EnableLoginLog: 2}).Error; err != nil {
		t.Fatalf("写入旧设置失败: %v", err)
	}

	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	s := &SystemConfigService{}
	if v, _ := s.GetConfigValue(constants.ConfigKeyLogOperation); v != "1" {
		t.Errorf("操作日志键值 = %q, 期望平移为 1（老库配置不丢）", v)
	}
	if v, _ := s.GetConfigValue(constants.ConfigKeyLogLogin); v != "2" {
		t.Errorf("登录日志键值 = %q, 期望平移为 2", v)
	}

	// 幂等：重复执行不产生重复键、不覆盖已迁移值
	if err := s.UpdateConfig(mustConfigID(t, constants.ConfigKeyLogOperation), &models.SystemConfigReq{
		ConfigValue: "2", ConfigName: "操作日志开关",
	}); err != nil {
		t.Fatalf("改值失败: %v", err)
	}
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("重复迁移失败: %v", err)
	}
	var count int64
	global.DB.Model(&models.SystemConfig{}).Count(&count)
	if count != int64(len(builtinConfigSeeds)) {
		t.Errorf("重复迁移后配置数 = %d, 期望 %d（不产生重复键）", count, len(builtinConfigSeeds))
	}
	if v, _ := s.GetConfigValue(constants.ConfigKeyLogOperation); v != "2" {
		t.Errorf("重复迁移覆盖了用户已改的值: %q", v)
	}
}

func TestEnsureBuiltinConfigsFreshInstall(t *testing.T) {
	db := setupConfigDB(t)

	// 全新安装：无 system_setting 行，默认关闭
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	s := &SystemConfigService{}
	if v, _ := s.GetConfigValue(constants.ConfigKeyLogOperation); v != "2" {
		t.Errorf("全新安装默认值 = %q, 期望 2（关闭）", v)
	}
}

func TestConfigCacheInvalidation(t *testing.T) {
	db := setupConfigDB(t)
	s := &SystemConfigService{}

	createConfig(t, s, "sys.cache.test", "v1")
	if v, _ := s.GetConfigValue("sys.cache.test"); v != "v1" {
		t.Fatalf("初始读取 = %q", v)
	}

	// 直接改库（绕过 service）：缓存应仍返回旧值
	db.Model(&models.SystemConfig{}).Where("config_key = ?", "sys.cache.test").Update("config_value", "v2-direct")
	if v, _ := s.GetConfigValue("sys.cache.test"); v != "v1" {
		t.Errorf("缓存未生效: 读到 %q, 期望缓存值 v1", v)
	}

	// 走 service 写操作：缓存主动失效，读到新值
	var cfg models.SystemConfig
	global.DB.Where("config_key = ?", "sys.cache.test").First(&cfg)
	if err := s.UpdateConfig(cfg.ID, &models.SystemConfigReq{ConfigValue: "v3", ConfigName: "x"}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if v, _ := s.GetConfigValue("sys.cache.test"); v != "v3" {
		t.Errorf("写后读取 = %q, 期望 v3（缓存已失效重载）", v)
	}
}

func TestSettingCompatLayer(t *testing.T) {
	db := setupConfigDB(t)
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	settingSvc := &SystemSettingService{}

	// PUT 兼容层写入 → 底层落的是 system_config 内置键
	if err := settingSvc.UpdateSetting(&models.SystemSetting{EnableOperationLog: 1, EnableLoginLog: 1}); err != nil {
		t.Fatalf("UpdateSetting失败: %v", err)
	}
	var cfg models.SystemConfig
	if err := global.DB.Where("config_key = ?", constants.ConfigKeyLogOperation).First(&cfg).Error; err != nil {
		t.Fatalf("内置键不存在: %v", err)
	}
	if cfg.ConfigValue != "1" || !cfg.BuiltIn {
		t.Errorf("兼容层应写内置键: value=%q builtIn=%v", cfg.ConfigValue, cfg.BuiltIn)
	}
	// 旧 system_setting 表不被写入（作废保留）
	var legacyCount int64
	global.DB.Model(&models.SystemSetting{}).Count(&legacyCount)
	if legacyCount != 0 {
		t.Errorf("旧表不应再被写入, 行数 = %d", legacyCount)
	}

	// GET 回读一致
	setting, err := settingSvc.GetSetting()
	if err != nil {
		t.Fatalf("GetSetting失败: %v", err)
	}
	if setting.EnableOperationLog != 1 || setting.EnableLoginLog != 1 {
		t.Errorf("回读 = %d/%d, 期望 1/1", setting.EnableOperationLog, setting.EnableLoginLog)
	}

	// 开关消费方语义
	if !settingSvc.IsOperationLogEnabled() || !settingSvc.IsLoginLogEnabled() {
		t.Error("开关应为开启")
	}
	if err := settingSvc.UpdateSetting(&models.SystemSetting{EnableOperationLog: 2, EnableLoginLog: 2}); err != nil {
		t.Fatalf("UpdateSetting失败: %v", err)
	}
	if settingSvc.IsOperationLogEnabled() || settingSvc.IsLoginLogEnabled() {
		t.Error("开关应为关闭")
	}
}

func mustConfigID(t *testing.T, key string) uint {
	t.Helper()
	var cfg models.SystemConfig
	if err := global.DB.Where("config_key = ?", key).First(&cfg).Error; err != nil {
		t.Fatalf("查询配置 %s 失败: %v", key, err)
	}
	return cfg.ID
}

func assertAppErrCode(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望错误码 %d, 实际无错误", code)
	}
	var appErr *res.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Errorf("err = %v, 期望 AppError code=%d", err, code)
	}
}

func TestGetIntConfigFallback(t *testing.T) {
	db := setupConfigDB(t)
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	s := &SystemConfigService{}

	// 缺失键 → 默认值
	if got := s.getIntConfig("sys.not.exist", 42); got != 42 {
		t.Errorf("缺失键 = %d, 期望默认 42", got)
	}
	// 非法值（非数字/负数/零）→ 默认值
	for _, bad := range []string{"abc", "-3", "0", "1.5"} {
		db.Model(&models.SystemConfig{}).Where("config_key = ?", constants.ConfigKeyLoginMaxRetry).Update("config_value", bad)
		invalidateConfigCache()
		if got := s.getIntConfig(constants.ConfigKeyLoginMaxRetry, 5); got != 5 {
			t.Errorf("非法值 %q 应回退默认 5, 实际 %d", bad, got)
		}
	}
	// 合法值生效
	db.Model(&models.SystemConfig{}).Where("config_key = ?", constants.ConfigKeyLoginMaxRetry).Update("config_value", "3")
	invalidateConfigCache()
	if got := s.getIntConfig(constants.ConfigKeyLoginMaxRetry, 5); got != 3 {
		t.Errorf("合法值应生效, 实际 %d", got)
	}
}

func TestGetStringConfigFallback(t *testing.T) {
	db := setupConfigDB(t)
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	s := &SystemConfigService{}

	if got := s.GetStringConfig("sys.not.exist", "def"); got != "def" {
		t.Errorf("缺失键 = %q, 期望默认 def", got)
	}
	if got := s.GetStringConfig(constants.ConfigKeyUploadAllowedExts, "def"); got != "jpg,jpeg,png,webp" {
		t.Errorf("种子值 = %q", got)
	}
}

func TestHandleLoginFailureConfigurableThreshold(t *testing.T) {
	setupUserDB(t)
	// 阈值改为 3、锁定时长改为 10 分钟：第 3 次失败即应锁定且时长按配置
	global.DB.Create(&models.SystemConfig{ConfigKey: constants.ConfigKeyLoginMaxRetry, ConfigValue: "3"})
	global.DB.Create(&models.SystemConfig{ConfigKey: constants.ConfigKeyLoginLockMinutes, ConfigValue: "10"})
	invalidateConfigCache()

	s := &SystemUserService{}
	user := createUser(t, "cfg_lock")
	for i := 0; i < 3; i++ {
		s.handleLoginFailure(user.ID, user.Username)
	}

	var got models.SystemUser
	if err := global.DB.First(&got, user.ID).Error; err != nil {
		t.Fatalf("查询用户失败: %v", err)
	}
	if got.LockedUntil == nil {
		t.Fatal("阈值改 3 后第 3 次失败应锁定")
	}
	// 锁定时长配置为 10 分钟
	lockedFor := time.Until(time.Time(*got.LockedUntil))
	if lockedFor < 9*time.Minute || lockedFor > 11*time.Minute {
		t.Errorf("锁定时长 = %v, 期望约 10 分钟（配置生效）", lockedFor)
	}
}

func TestValidateBuiltinConfigValue(t *testing.T) {
	// 布尔键：仅允许 "1"/"2"
	for _, ok := range []string{"1", "2"} {
		if err := ValidateBuiltinConfigValue(constants.ConfigKeyLogOperation, ok); err != nil {
			t.Errorf("布尔键值 %q 应合法: %v", ok, err)
		}
	}
	for _, bad := range []string{"0", "true", "3", ""} {
		if err := ValidateBuiltinConfigValue(constants.ConfigKeyLogOperation, bad); err == nil {
			t.Errorf("布尔键值 %q 应被拒", bad)
		}
	}

	// 数值键区间（以 maxRetry 1-20、captcha.length 4-8 为例）
	intCases := []struct {
		key  string
		val  string
		pass bool
	}{
		{constants.ConfigKeyLoginMaxRetry, "1", true},
		{constants.ConfigKeyLoginMaxRetry, "20", true},
		{constants.ConfigKeyLoginMaxRetry, "0", false},
		{constants.ConfigKeyLoginMaxRetry, "21", false},
		{constants.ConfigKeyLoginMaxRetry, "abc", false},
		{constants.ConfigKeyCaptchaLength, "4", true},
		{constants.ConfigKeyCaptchaLength, "8", true},
		{constants.ConfigKeyCaptchaLength, "3", false},
		{constants.ConfigKeyCaptchaLength, "100", false}, // 防 make([]byte, length) 内存放大
		{constants.ConfigKeyLoginLockMinutes, "1440", true},
		{constants.ConfigKeyLoginLockMinutes, "1441", false},
	}
	for _, tc := range intCases {
		err := ValidateBuiltinConfigValue(tc.key, tc.val)
		if tc.pass && err != nil {
			t.Errorf("%s=%s 应合法: %v", tc.key, tc.val, err)
		}
		if !tc.pass && err == nil {
			t.Errorf("%s=%s 应被拒", tc.key, tc.val)
		}
	}

	// 扩展名键：危险扩展名硬性拒绝
	for _, bad := range []string{"jpg,html", "svg", "js,png", "php", "exe", "sh", "jsp"} {
		if err := ValidateBuiltinConfigValue(constants.ConfigKeyUploadAllowedExts, bad); err == nil {
			t.Errorf("危险扩展名配置 %q 应被拒", bad)
		}
	}
	// 非法字符/空值
	for _, bad := range []string{"jp g", "a..b", "", ",,,"} {
		if err := ValidateBuiltinConfigValue(constants.ConfigKeyUploadAllowedExts, bad); err == nil {
			t.Errorf("非法扩展名配置 %q 应被拒", bad)
		}
	}
	// 合法值
	if err := ValidateBuiltinConfigValue(constants.ConfigKeyUploadAllowedExts, "jpg,jpeg,png,webp"); err != nil {
		t.Errorf("合法白名单应通过: %v", err)
	}
}

func TestGetIntConfigClamped(t *testing.T) {
	db := setupConfigDB(t)
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	s := &SystemConfigService{}

	// 库里的值越界（写入端校验上线前的存量/手工改库）→ 消费侧回退默认
	db.Model(&models.SystemConfig{}).Where("config_key = ?", constants.ConfigKeyLoginMaxRetry).Update("config_value", "99999")
	invalidateConfigCache()
	if got := s.GetIntConfigClamped(constants.ConfigKeyLoginMaxRetry, 5, 1, 20); got != 5 {
		t.Errorf("越界值应回退默认 5, 实际 %d", got)
	}
	// 区间内生效
	db.Model(&models.SystemConfig{}).Where("config_key = ?", constants.ConfigKeyLoginMaxRetry).Update("config_value", "10")
	invalidateConfigCache()
	if got := s.GetIntConfigClamped(constants.ConfigKeyLoginMaxRetry, 5, 1, 20); got != 10 {
		t.Errorf("区间内值应生效, 实际 %d", got)
	}
}

func TestConfigCacheEpoch(t *testing.T) {
	setupConfigDB(t)
	// invalidate 必须递增代际（loadConfigCache 装缓存前比对代际，
	// 防止查库期间的旧快照覆盖失效语义）
	e0 := configCacheEpoch.Load()
	invalidateConfigCache()
	if configCacheEpoch.Load() != e0+1 {
		t.Errorf("invalidate 后代际 = %d, 期望 %d", configCacheEpoch.Load(), e0+1)
	}
}

func TestUpdateConfigBuiltinValueValidation(t *testing.T) {
	db := setupConfigDB(t)
	if err := EnsureBuiltinConfigs(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	s := &SystemConfigService{}

	// 通过通用更新接口写非法内置值 → 被规则表拦截（与设置表单端点同一校验）
	id := mustConfigID(t, constants.ConfigKeyLoginMaxRetry)
	assertAppErrCode(t, s.UpdateConfig(id, &models.SystemConfigReq{
		ConfigValue: "999", ConfigName: "登录失败锁定阈值",
	}), res.ErrorCodeParamInvalid)

	// 布尔键写非 "1"/"2" → 拒绝
	id = mustConfigID(t, constants.ConfigKeyLogOperation)
	assertAppErrCode(t, s.UpdateConfig(id, &models.SystemConfigReq{
		ConfigValue: "yes", ConfigName: "操作日志开关",
	}), res.ErrorCodeParamInvalid)

	// 合法值正常更新
	if err := s.UpdateConfig(mustConfigID(t, constants.ConfigKeyLoginMaxRetry), &models.SystemConfigReq{
		ConfigValue: "10", ConfigName: "登录失败锁定阈值",
	}); err != nil {
		t.Fatalf("合法值更新失败: %v", err)
	}
	if v, _ := s.GetConfigValue(constants.ConfigKeyLoginMaxRetry); v != "10" {
		t.Errorf("更新后值 = %q, 期望 10", v)
	}
}
