package constants

// ==================== 通用状态 ====================
// 通用"启用/禁用"语义（字典、配置等无专属业务语义的状态字段使用）；
// 有专属业务语义的字段继续用下方的 UserStatus/RoleStatus/MenuStatus 等专用常量
const (
	StatusEnabled  = 1 // 启用
	StatusDisabled = 2 // 禁用
)

// ==================== 用户状态 ====================
const (
	UserStatusEnabled  = 1 // 启用
	UserStatusDisabled = 2 // 禁用
)

// ==================== 角色状态 ====================
const (
	RoleStatusEnabled  = 1 // 启用
	RoleStatusDisabled = 2 // 禁用
)

// ==================== 菜单类型 ====================
const (
	MenuTypeDirectory = 1 // 目录
	MenuTypeMenu      = 2 // 菜单
	MenuTypeButton    = 3 // 按钮
)

// ==================== 菜单状态 ====================
const (
	MenuStatusEnabled  = 1 // 启用
	MenuStatusDisabled = 2 // 禁用
)

// ==================== 菜单可见性 ====================
const (
	MenuVisibleShow = 1 // 显示
	MenuVisibleHide = 2 // 隐藏
)

// ==================== 操作日志状态 ====================
const (
	OperationLogStatusSuccess = 1 // 成功
	OperationLogStatusFailed  = 2 // 失败
)

// ==================== 登录日志状态 ====================
const (
	LoginLogStatusSuccess = 1 // 成功
	LoginLogStatusFailed  = 2 // 失败
)

// ==================== 系统角色代码 ====================
const (
	RoleCodeAdmin = "admin" // 超级管理员
)

// ==================== 内置参数配置键 ====================
// system_config 表的内置键（不可删除/改键名），值语义 "1"开启 "2"关闭
const (
	ConfigKeyLogOperation = "sys.log.operation" // 操作日志开关
	ConfigKeyLogLogin     = "sys.log.login"     // 登录日志开关
)

// ==================== 运营参数配置键 ====================
// system_config 内置键（EnsureBuiltinConfigs 种子迁移），默认值与原硬编码一致
const (
	ConfigKeyLoginMaxRetry     = "sys.login.maxRetry"     // 连续登录失败锁定阈值（次）
	ConfigKeyLoginLockMinutes  = "sys.login.lockMinutes"  // 登录锁定时长（分钟）
	ConfigKeyLoginIPWhitelist  = "sys.login.ipWhitelist"  // 登录 IP/CIDR 白名单（空=不限制）
	ConfigKeyLoginIPBlacklist  = "sys.login.ipBlacklist"  // 登录 IP/CIDR 黑名单（优先于白名单）
	ConfigKeyUploadMaxSizeMB   = "sys.upload.maxSizeMB"   // 上传文件大小上限（MB）
	ConfigKeyUploadAllowedExts = "sys.upload.allowedExts" // 上传扩展名白名单（逗号分隔）
	ConfigKeyCaptchaLength     = "sys.captcha.length"     // 验证码位数
	ConfigKeyCaptchaTTLMinutes = "sys.captcha.ttlMinutes" // 验证码有效期（分钟）
	ConfigKeyLogRetentionDays  = "sys.log.retentionDays"  // 日志保留天数
	ConfigKeyRateLimitLogin    = "sys.rateLimit.login"    // 登录/刷新接口限流（次/分钟/IP）
	ConfigKeyRateLimitCaptcha  = "sys.rateLimit.captcha"  // 验证码接口限流（次/分钟/IP）
)
