package constants

// ==================== 内置配置键的值校验规则 ====================
// 写入端（UpdateConfigValueByKey）与消费端（GetIntConfigClamped 等）共用同一张表，
// 避免两处维护漂移。数值键给出合法区间，布尔键限定 "1"/"2"，扩展名键排除危险类型。

// ConfigValueRuleKind 规则类型
type ConfigValueRuleKind int

const (
	ConfigRuleInt    ConfigValueRuleKind = iota // 整数区间 [Min, Max]
	ConfigRuleBool                              // 布尔开关，仅允许 "1"/"2"
	ConfigRuleExts                              // 逗号分隔扩展名白名单
	ConfigRuleIPList                            // 逗号/换行分隔的 IP 或 CIDR 列表
)

// ConfigValueRule 单个内置键的值校验规则
type ConfigValueRule struct {
	Kind ConfigValueRuleKind
	Min  int // Kind=ConfigRuleInt 时的区间下限（含）
	Max  int // Kind=ConfigRuleInt 时的区间上限（含）
}

// BuiltinConfigValueRules 内置键值校验规则表（键见 dict.go ConfigKeyXxx）
var BuiltinConfigValueRules = map[string]ConfigValueRule{
	ConfigKeyLoginMaxRetry:     {Kind: ConfigRuleInt, Min: 1, Max: 20},
	ConfigKeyLoginLockMinutes:  {Kind: ConfigRuleInt, Min: 1, Max: 1440},
	ConfigKeyLoginIPWhitelist:  {Kind: ConfigRuleIPList},
	ConfigKeyLoginIPBlacklist:  {Kind: ConfigRuleIPList},
	ConfigKeyUploadMaxSizeMB:   {Kind: ConfigRuleInt, Min: 1, Max: 100},
	ConfigKeyUploadAllowedExts: {Kind: ConfigRuleExts},
	ConfigKeyCaptchaLength:     {Kind: ConfigRuleInt, Min: 4, Max: 8},
	ConfigKeyCaptchaTTLMinutes: {Kind: ConfigRuleInt, Min: 1, Max: 60},
	ConfigKeyLogRetentionDays:  {Kind: ConfigRuleInt, Min: 1, Max: 365},
	ConfigKeyRateLimitLogin:    {Kind: ConfigRuleInt, Min: 1, Max: 100},
	ConfigKeyRateLimitCaptcha:  {Kind: ConfigRuleInt, Min: 1, Max: 100},
	ConfigKeyLogOperation:      {Kind: ConfigRuleBool},
	ConfigKeyLogLogin:          {Kind: ConfigRuleBool},
}

// DangerousUploadExts 上传硬性排除的危险扩展名（双保险：
// 即使 allowedExts 配置混入也不生效——html/svg/js 是 XSS 载体，php/jsp 等可被解析执行）
var DangerousUploadExts = map[string]bool{
	"html": true, "htm": true, "svg": true, "js": true, "mjs": true,
	"php": true, "jsp": true, "asp": true, "aspx": true,
	"exe": true, "sh": true,
}
