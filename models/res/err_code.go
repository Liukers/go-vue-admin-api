package res

// 响应状态码常量
const (
	// 成功
	SuccessCode = 200
	SuccessMsg  = "success"

	// 请求参数错误 1000-1999
	ErrorCodeParamInvalid    = 1000
	ErrorCodeParamFormat     = 1001
	ErrorCodeParamValidation = 1002
	ErrorCodePhoneInvalid    = 1003
	ErrorCodeEmailInvalid    = 1004
	ErrorCodePasswordWeak    = 1005

	// 认证授权错误 2000-2999
	ErrorCodeUnauthorized     = 2000
	ErrorCodeForbidden        = 2001
	ErrorCodeTokenInvalid     = 2002
	ErrorCodeTokenExpired     = 2003
	ErrorCodeLoginFailed      = 2004
	ErrorCodeUserDisabled     = 2005
	ErrorCodeUserNotExist     = 2006
	ErrorCodeUserExist        = 2007
	ErrorCodePasswordError    = 2008
	ErrorCodeOldPasswordError = 2009
	ErrorCodeAccountLocked    = 2010
	ErrorCodeCaptchaError     = 2011
	ErrorCodeCaptchaExpired   = 2012

	// 业务逻辑错误 3000-3999
	ErrorCodeBusinessError      = 3000
	ErrorCodeUsernameExist      = 3100
	ErrorCodeRoleCodeExist      = 3101
	ErrorCodeRoleHasUsers       = 3200
	ErrorCodeRoleSystemReserved = 3201
	ErrorCodeMenuHasChildren    = 3300

	// 资源不存在错误 4000-4999
	ErrorCodeNotFound = 4000

	// 服务器内部错误 5000-5999
	ErrorCodeInternalServer = 5000
	ErrorCodeDBError        = 5001

	// 限流错误 6000-6999
	ErrorCodeTooManyRequests = 6000
)

// ErrorCodeMap 错误码映射（错误提示的唯一维护处）
var ErrorCodeMap = map[int]string{
	SuccessCode:                 SuccessMsg,
	ErrorCodeParamInvalid:       "请求参数错误",
	ErrorCodeParamFormat:        "参数格式错误",
	ErrorCodeParamValidation:    "参数校验失败",
	ErrorCodePhoneInvalid:       "手机号格式错误",
	ErrorCodeEmailInvalid:       "邮箱格式错误",
	ErrorCodePasswordWeak:       "密码强度不足",
	ErrorCodeUnauthorized:       "未登录或登录已过期",
	ErrorCodeForbidden:          "无权限访问",
	ErrorCodeTokenInvalid:       "无效的token",
	ErrorCodeTokenExpired:       "token已过期",
	ErrorCodeLoginFailed:        "用户名或密码错误",
	ErrorCodeUserDisabled:       "用户已被禁用",
	ErrorCodeUserNotExist:       "用户不存在",
	ErrorCodeUserExist:          "用户已存在",
	ErrorCodePasswordError:      "密码错误",
	ErrorCodeOldPasswordError:   "旧密码错误",
	ErrorCodeAccountLocked:      "账户已被锁定，请稍后重试",
	ErrorCodeCaptchaError:       "验证码错误",
	ErrorCodeCaptchaExpired:     "验证码已过期",
	ErrorCodeBusinessError:      "业务处理失败",
	ErrorCodeUsernameExist:      "用户名已存在",
	ErrorCodeRoleCodeExist:      "角色代码已存在",
	ErrorCodeRoleHasUsers:       "角色下存在用户，无法删除",
	ErrorCodeRoleSystemReserved: "系统保留角色无法删除",
	ErrorCodeMenuHasChildren:    "菜单下存在子菜单，无法删除",
	ErrorCodeNotFound:           "资源不存在",
	ErrorCodeInternalServer:     "服务器内部错误",
	ErrorCodeDBError:            "数据库操作失败",
	ErrorCodeTooManyRequests:    "请求过于频繁，请稍后再试",
}

// GetErrorMsg 获取错误信息
func GetErrorMsg(code int) string {
	if msg, ok := ErrorCodeMap[code]; ok {
		return msg
	}
	return "未知错误"
}
