package v1

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"gorm.io/gorm"
)

// SystemConfigService 通用参数配置服务
type SystemConfigService struct{}

// 配置内存缓存（配置极少变更却被中间件每请求读取，缓存避免反复查库；
// 写操作后主动失效，下次读取重新加载——与 system_setting 缓存同款模式）
var (
	configCache   map[string]string
	configCacheMu sync.RWMutex
	// configCacheEpoch 缓存代际：invalidate 时递增。
	// loadConfigCache 查库在锁外进行，若查库期间发生写入+失效，
	// 旧快照装回缓存会覆盖失效语义（旧值复活直到下次失效）；
	// 装缓存前比对代际，不一致则放弃本次安装（下次读取重新加载）
	configCacheEpoch atomic.Int64
)

// 注入 util 包的配置读取入口（util 不能反向依赖 services，会形成 import 循环；
// 由本包在初始化时把缓存读取函数注入给 util，验证码等 util 消费点由此读配置）
func init() {
	util.ConfigGetter = (&SystemConfigService{}).GetConfigValue
}

// configKeyPattern 配置键格式：字母/数字/点号分段（如 sys.log.operation、sys.login.maxRetry）
var configKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9]+(\.[a-zA-Z0-9]+)*$`)

// loadConfigCache 全量加载配置到内存（配置项数量级小，全量比单键缓存简单且一致）
func loadConfigCache() {
	if global.DB == nil {
		// DB 未就绪（如日志初始化早于数据库连接）：保持缓存为空，读取方回退默认值
		return
	}
	epoch := configCacheEpoch.Load()
	var configs []models.SystemConfig
	if err := global.DB.Find(&configs).Error; err != nil {
		global.Log.Errorf("加载参数配置失败: %v", err)
		return
	}
	m := make(map[string]string, len(configs))
	for _, c := range configs {
		m[c.ConfigKey] = c.ConfigValue
	}
	configCacheMu.Lock()
	// 查库期间发生过失效：本次快照可能已过期，放弃安装
	if configCacheEpoch.Load() == epoch {
		configCache = m
	}
	configCacheMu.Unlock()
}

// invalidateConfigCache 使配置缓存失效
func invalidateConfigCache() {
	configCacheEpoch.Add(1)
	configCacheMu.Lock()
	configCache = nil
	configCacheMu.Unlock()
}

// GetConfigValue 读取配置值（缓存优先；键不存在时 found=false）
func (s *SystemConfigService) GetConfigValue(key string) (value string, found bool) {
	configCacheMu.RLock()
	cache := configCache
	configCacheMu.RUnlock()
	if cache == nil {
		loadConfigCache()
		configCacheMu.RLock()
		cache = configCache
		configCacheMu.RUnlock()
	}
	value, found = cache[key]
	return value, found
}

// GetBoolConfig 读取布尔语义配置（"1" 为开，其余/缺失为关）
func (s *SystemConfigService) GetBoolConfig(key string) bool {
	value, found := s.GetConfigValue(key)
	return found && value == "1"
}

// configWarnedKeys 已告警过的配置键（配置被改坏时回退默认值并 Warn，
// 每键只告警一次，避免请求路径上日志刷屏）
var configWarnedKeys sync.Map

// warnConfigFallback 配置值异常回退告警（每键一次）
func warnConfigFallback(key, value string, def interface{}) {
	if _, loaded := configWarnedKeys.LoadOrStore(key, true); !loaded {
		global.Log.Warnf("参数配置 %s 的值 %q 非法，已回退默认值 %v（修正配置后重启或等待缓存失效）", key, value, def)
	}
}

// GetStringConfig 读取字符串配置，键缺失/为空时回退默认值
func (s *SystemConfigService) GetStringConfig(key, def string) string {
	value, found := s.GetConfigValue(key)
	if !found || value == "" {
		return def
	}
	return value
}

// getIntConfig 读取整数配置，键缺失/值非法（非正整数）时回退默认值并告警。
// 私有：消费端一律走 GetIntConfigClamped（带上限防御），不提供无 clamp 的公开入口
func (s *SystemConfigService) getIntConfig(key string, def int) int {
	value, found := s.GetConfigValue(key)
	if !found {
		return def
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		warnConfigFallback(key, value, def)
		return def
	}
	return n
}

// GetIntConfigClamped 读取整数配置并夹取到 [min, max]：
// 消费侧防御——即使库里的值越界（写入端校验上线前的存量/手工改库），
// 也不会导致 time.Duration 溢出、超大内存分配等运行时事故
func (s *SystemConfigService) GetIntConfigClamped(key string, def, min, max int) int {
	n := s.getIntConfig(key, def)
	if n < min {
		warnConfigFallback(key, strconv.Itoa(n), def)
		return def
	}
	if n > max {
		warnConfigFallback(key, strconv.Itoa(n), def)
		return def
	}
	return n
}

// ListConfigs 分页查询配置（keyword 模糊匹配键/名称）
func (s *SystemConfigService) ListConfigs(page, pageSize int, keyword string) ([]models.SystemConfig, int64, error) {
	var configs []models.SystemConfig
	var total int64

	query := global.DB.Model(&models.SystemConfig{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("config_key LIKE ? OR config_name LIKE ?", like, like)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := query.Order("id ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&configs).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return configs, total, nil
}

// CreateConfig 新增配置（键必填、格式校验、唯一冲突报业务错误）
func (s *SystemConfigService) CreateConfig(req *models.SystemConfigReq) error {
	if !configKeyPattern.MatchString(req.ConfigKey) {
		return res.NewAppError(res.ErrorCodeParamInvalid, "配置键只能由字母、数字、点号分段组成（如 sys.xxx.yyy）")
	}
	var count int64
	global.DB.Model(&models.SystemConfig{}).Where("config_key = ?", req.ConfigKey).Count(&count)
	if count > 0 {
		return res.NewAppError(res.ErrorCodeBusinessError, "配置键已存在")
	}

	now := models.LocalTime(time.Now())
	config := models.SystemConfig{
		ConfigKey:   req.ConfigKey,
		ConfigValue: req.ConfigValue,
		ConfigName:  req.ConfigName,
		Remark:      req.Remark,
		BuiltIn:     false, // 内置键只能由迁移产生，接口创建的一律非内置
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := global.DB.Create(&config).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateConfigCache()
	return nil
}

// UpdateConfig 更新配置（内置键不允许改键名；非内置键改名需过格式与唯一校验）
func (s *SystemConfigService) UpdateConfig(id uint, req *models.SystemConfigReq) error {
	var config models.SystemConfig
	if err := global.DB.First(&config, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}

	// 内置键在通用更新入口同样要做值语义校验（与 UpdateConfigValueByKey 共用规则表），
	// 防止绕过设置表单端点的校验写入非法值
	if config.BuiltIn {
		if err := ValidateBuiltinConfigValue(config.ConfigKey, req.ConfigValue); err != nil {
			return err
		}
	}

	updates := map[string]interface{}{
		"config_value": req.ConfigValue,
		"config_name":  req.ConfigName,
		"remark":       req.Remark,
		"updated_at":   time.Now(),
	}
	if req.ConfigKey != "" && req.ConfigKey != config.ConfigKey {
		if config.BuiltIn {
			return res.NewAppError(res.ErrorCodeBusinessError, "内置配置不允许修改键名")
		}
		if !configKeyPattern.MatchString(req.ConfigKey) {
			return res.NewAppError(res.ErrorCodeParamInvalid, "配置键只能由字母、数字、点号分段组成（如 sys.xxx.yyy）")
		}
		var count int64
		global.DB.Model(&models.SystemConfig{}).Where("config_key = ? AND id != ?", req.ConfigKey, id).Count(&count)
		if count > 0 {
			return res.NewAppError(res.ErrorCodeBusinessError, "配置键已存在")
		}
		updates["config_key"] = req.ConfigKey
	}

	if err := global.DB.Model(&config).Updates(updates).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateConfigCache()
	return nil
}

// UpdateConfigValueByKey 按键更新配置值（可视化设置表单专用）：
// 仅允许修改已存在的内置键（非内置键拒绝——该端点权限面向设置表单，
// 通用键值管理走 /configs/:id），键不存在报业务错误、不自动创建；
// 值按内置键规则表（constants.BuiltinConfigValueRules）校验
func (s *SystemConfigService) UpdateConfigValueByKey(key, value string) error {
	var config models.SystemConfig
	if err := global.DB.Where("config_key = ?", key).First(&config).Error; err != nil {
		return res.NewAppError(res.ErrorCodeBusinessError, "配置键不存在")
	}
	if !config.BuiltIn {
		return res.NewAppError(res.ErrorCodeBusinessError, "该端点仅允许修改内置配置，通用配置请走配置管理接口")
	}
	if err := ValidateBuiltinConfigValue(key, value); err != nil {
		return err
	}
	if err := global.DB.Model(&config).Updates(map[string]interface{}{
		"config_value": value,
		"updated_at":   time.Now(),
	}).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateConfigCache()
	return nil
}

// ValidateBuiltinConfigValue 按内置键规则表校验配置值（无规则的键不校验）
func ValidateBuiltinConfigValue(key, value string) error {
	rule, ok := constants.BuiltinConfigValueRules[key]
	if !ok {
		return nil
	}
	switch rule.Kind {
	case constants.ConfigRuleBool:
		if value != "1" && value != "2" {
			return res.NewAppError(res.ErrorCodeParamInvalid, "开关类配置只允许 1（开启）或 2（关闭）")
		}
	case constants.ConfigRuleInt:
		n, err := strconv.Atoi(value)
		if err != nil || n < rule.Min || n > rule.Max {
			return res.NewAppError(res.ErrorCodeParamInvalid,
				fmt.Sprintf("配置值必须是 %d-%d 之间的整数", rule.Min, rule.Max))
		}
	case constants.ConfigRuleExts:
		if err := validateExtsValue(value); err != nil {
			return err
		}
	case constants.ConfigRuleIPList:
		if err := validateLoginIPRuleValue(value); err != nil {
			return err
		}
	}
	return nil
}

// validateExtsValue 校验扩展名白名单值：逗号分隔、每段为合法扩展名、不含危险类型
func validateExtsValue(value string) error {
	exts := strings.Split(value, ",")
	valid := 0
	for _, e := range exts {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		e = strings.TrimPrefix(e, ".")
		if !extNamePattern.MatchString(e) {
			return res.NewAppError(res.ErrorCodeParamInvalid, fmt.Sprintf("扩展名 %q 不合法", e))
		}
		if constants.DangerousUploadExts[e] {
			return res.NewAppError(res.ErrorCodeParamInvalid, fmt.Sprintf("扩展名 %q 存在安全风险，不允许配置", e))
		}
		valid++
	}
	if valid == 0 {
		return res.NewAppError(res.ErrorCodeParamInvalid, "扩展名白名单不能为空")
	}
	return nil
}

// extNamePattern 扩展名合法字符（字母数字，1-10 位）
var extNamePattern = regexp.MustCompile(`^[a-z0-9]{1,10}$`)

// DeleteConfig 删除配置（内置键拒绝删除）
func (s *SystemConfigService) DeleteConfig(id uint) error {
	var config models.SystemConfig
	if err := global.DB.First(&config, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if config.BuiltIn {
		return res.NewAppError(res.ErrorCodeBusinessError, "内置配置不允许删除")
	}
	if err := global.DB.Delete(&config).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateConfigCache()
	return nil
}

// builtinRemarkSuffix 写入每个内置键 remark 的约定说明：
// 运行时读取端点（/configs/key、/configs/values）仅放行 sys. 前缀键，
// 敏感信息（密钥/凭据）禁止入 system_config 表
const builtinRemarkSuffix = "；约定：运行时读取仅限 sys. 前缀键，敏感信息禁止入库"

// builtinConfigSeed 内置键定义：Default 为初始值，legacy 非空时优先从旧 system_setting 平移
type builtinConfigSeed struct {
	Key     string
	Name    string
	Remark  string
	Default string
	legacy  func(s *models.SystemSetting) int
}

var builtinConfigSeeds = []builtinConfigSeed{
	{
		Key:     constants.ConfigKeyLogOperation,
		Name:    "操作日志开关",
		Remark:  "内置配置：1开启 2关闭（由 system_setting 迁移）" + builtinRemarkSuffix,
		Default: "2",
		legacy:  func(s *models.SystemSetting) int { return s.EnableOperationLog },
	},
	{
		Key:     constants.ConfigKeyLogLogin,
		Name:    "登录日志开关",
		Remark:  "内置配置：1开启 2关闭（由 system_setting 迁移）" + builtinRemarkSuffix,
		Default: "2",
		legacy:  func(s *models.SystemSetting) int { return s.EnableLoginLog },
	},
	{
		Key:     constants.ConfigKeyLoginMaxRetry,
		Name:    "登录失败锁定阈值",
		Remark:  "内置配置：连续登录失败 N 次后锁定账户，默认 5" + builtinRemarkSuffix,
		Default: "5",
	},
	{
		Key:     constants.ConfigKeyLoginLockMinutes,
		Name:    "登录锁定时长",
		Remark:  "内置配置：账户锁定分钟数，默认 30；锁定期内正确密码可登录并解锁" + builtinRemarkSuffix,
		Default: "30",
	},
	{
		Key:     constants.ConfigKeyLoginIPWhitelist,
		Name:    "登录 IP 白名单",
		Remark:  "内置配置：允许的登录 IP/CIDR，逗号或换行分隔；留空表示不限制" + builtinRemarkSuffix,
		Default: "",
	},
	{
		Key:     constants.ConfigKeyLoginIPBlacklist,
		Name:    "登录 IP 黑名单",
		Remark:  "内置配置：禁止登录的 IP/CIDR，逗号或换行分隔；优先级高于白名单" + builtinRemarkSuffix,
		Default: "",
	},
	{
		Key:     constants.ConfigKeyUploadMaxSizeMB,
		Name:    "上传大小上限",
		Remark:  "内置配置：单文件上传大小上限（MB），默认 2" + builtinRemarkSuffix,
		Default: "2",
	},
	{
		Key:     constants.ConfigKeyUploadAllowedExts,
		Name:    "上传扩展名白名单",
		Remark:  "内置配置：允许上传的扩展名，逗号分隔，默认 jpg,jpeg,png,webp" + builtinRemarkSuffix,
		Default: "jpg,jpeg,png,webp",
	},
	{
		Key:     constants.ConfigKeyCaptchaLength,
		Name:    "验证码位数",
		Remark:  "内置配置：图形验证码数字位数，默认 4" + builtinRemarkSuffix,
		Default: "4",
	},
	{
		Key:     constants.ConfigKeyCaptchaTTLMinutes,
		Name:    "验证码有效期",
		Remark:  "内置配置：图形验证码有效分钟数，默认 5" + builtinRemarkSuffix,
		Default: "5",
	},
	{
		Key:     constants.ConfigKeyLogRetentionDays,
		Name:    "日志保留天数",
		Remark:  "内置配置：日志文件与清空接口的默认保留天数，默认 30" + builtinRemarkSuffix,
		Default: "30",
	},
	{
		Key:     constants.ConfigKeyRateLimitLogin,
		Name:    "登录接口限流",
		Remark:  "内置配置：登录/刷新接口每 IP 每分钟最大次数，默认 5" + builtinRemarkSuffix,
		Default: "5",
	},
	{
		Key:     constants.ConfigKeyRateLimitCaptcha,
		Name:    "验证码接口限流",
		Remark:  "内置配置：验证码接口每 IP 每分钟最大次数，默认 20" + builtinRemarkSuffix,
		Default: "20",
	},
}

// EnsureBuiltinConfigs 确保内置配置键存在（幂等，-db 迁移与启动兜底共用）
// 老库升级时把 system_setting 两个开关的当前值平移过来（用户配置不丢）；
// 全新安装（无 system_setting 行）按默认关闭初始化
func EnsureBuiltinConfigs(db *gorm.DB) error {
	// 读一次旧设置行（表可能不存在于全新安装，查不到就用默认值）
	var legacySetting *models.SystemSetting
	var setting models.SystemSetting
	if err := db.First(&setting).Error; err == nil {
		legacySetting = &setting
	}

	for _, seed := range builtinConfigSeeds {
		var count int64
		if err := db.Model(&models.SystemConfig{}).Where("config_key = ?", seed.Key).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}

		value := seed.Default
		if seed.legacy != nil && legacySetting != nil {
			value = strconv.Itoa(seed.legacy(legacySetting))
		}
		now := models.LocalTime(time.Now())
		config := models.SystemConfig{
			ConfigKey:   seed.Key,
			ConfigValue: value,
			ConfigName:  seed.Name,
			Remark:      seed.Remark,
			BuiltIn:     true,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := db.Create(&config).Error; err != nil {
			return err
		}
		global.Log.Infof("内置配置键 %s 已初始化（值=%s）", seed.Key, value)
	}
	// 迁移可能改变了值，缓存需失效（启动早期缓存通常尚未加载，此处为防御）
	invalidateConfigCache()
	return nil
}
