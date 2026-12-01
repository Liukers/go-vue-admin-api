package v1

import (
	v1 "go-vue-admin/api/v1"
	"go-vue-admin/middleware"

	"github.com/gin-gonic/gin"
)

var systemApi = v1.ApiGroupApp.SystemUserApi
var systemRoleApi = v1.ApiGroupApp.SystemRoleApi
var systemLogApi = v1.ApiGroupApp.SystemLogApi
var systemSettingApi = v1.ApiGroupApp.SystemSettingApi
var systemCaptchaApi = v1.ApiGroupApp.SystemCaptchaApi
var systemOnlineApi = v1.ApiGroupApp.SystemOnlineApi
var systemUploadApi = v1.ApiGroupApp.SystemUploadApi
var systemConfigApi = v1.ApiGroupApp.SystemConfigApi
var systemDictApi = v1.ApiGroupApp.SystemDictApi
var systemMonitorApi = v1.ApiGroupApp.SystemMonitorApi

// InitSystemRouter 初始化系统管理路由
func InitSystemRouter(rg *gin.RouterGroup) {
	router := rg.Group("/system")
	{
		// 公开路由（不需要认证）
		// 登录接口添加限流保护，防止暴力破解；验证码接口限流防止刷量
		router.GET("/captcha", middleware.CaptchaRateLimit(), systemCaptchaApi.GetCaptcha)
		router.POST("/login", middleware.LoginRateLimit(), systemApi.Login)
		router.POST("/refresh-token", middleware.LoginRateLimit(), systemApi.RefreshToken)

		// 登出接口需要认证：未携带有效 token 时无法调用，防止被无限制地刷黑名单；
		// 挂操作日志中间件补记登出审计（该端点不在下方认证路由组内）
		authOnlyRouter := router.Use(
			middleware.TokenBlacklistMiddleware(),
			middleware.JWTAuth(),
			middleware.OperationLog(),
		)
		authOnlyRouter.POST("/logout", systemApi.Logout)

		// 需要认证的路由
		// 注意：黑名单检查必须在 JWTAuth 之前——
		// JWTAuth 会对临期token自动换发新token，已拉黑token若先通过JWTAuth，
		// 即使请求被拒也能从响应头拿到新token（黑名单被绕过）
		authRouter := router.Use(
			middleware.TokenBlacklistMiddleware(),
			middleware.JWTAuth(),
			middleware.CasbinAuth(),
			middleware.OperationLog(),
			middleware.APIRateLimit(),
		)
		{
			// 动态路由菜单
			authRouter.GET("/routes", systemApi.GetAsyncRoutes)

			// 用户管理
			authRouter.GET("/users", systemApi.GetUserList)
			authRouter.GET("/users/info", systemApi.GetUserInfo)
			authRouter.POST("/users", systemApi.CreateUser)
			authRouter.PUT("/users/:id", systemApi.UpdateUser)
			authRouter.DELETE("/users/:id", systemApi.DeleteUser)
			// 解锁账户（清零失败计数与锁定状态）
			authRouter.PUT("/users/:id/unlock", systemApi.UnlockUser)
			// 批量操作（全部校验通过才执行）
			authRouter.DELETE("/users/batch", systemApi.BatchDeleteUsers)
			authRouter.PUT("/users/batch-status", systemApi.BatchUpdateUserStatus)
			// 当前用户相关（个人中心）
			authRouter.PUT("/users/profile", systemApi.UpdateCurrentUser)
			authRouter.PUT("/users/password", systemApi.UpdateCurrentUserPassword)

			// 在线用户（会话展示与强制下线）
			authRouter.GET("/online-users", systemOnlineApi.GetOnlineUsers)
			authRouter.DELETE("/online-users/:id", systemOnlineApi.KickUser)

			// 文件上传（认证用户基础能力，权限点在 baseRolePolicies 中授予所有角色）
			authRouter.POST("/upload", systemUploadApi.Upload)

			// 角色管理
			authRouter.GET("/roles", systemRoleApi.GetRoleList)
			authRouter.GET("/roles/options", systemRoleApi.GetRoleOptions)
			authRouter.GET("/roles/:id", systemRoleApi.GetRoleDetail)
			authRouter.POST("/roles", systemRoleApi.CreateRole)
			authRouter.PUT("/roles/:id", systemRoleApi.UpdateRole)
			authRouter.DELETE("/roles/:id", systemRoleApi.DeleteRole)
			authRouter.GET("/roles/:id/menus", systemRoleApi.GetRoleMenus)
			authRouter.PUT("/roles/:id/menus", systemRoleApi.SetRoleMenus)

			// 菜单管理
			authRouter.GET("/menus", systemRoleApi.GetMenuList)
			authRouter.GET("/menus/tree", systemRoleApi.GetMenuTree)
			authRouter.POST("/menus", systemRoleApi.CreateMenu)
			authRouter.PUT("/menus/:id", systemRoleApi.UpdateMenu)
			authRouter.DELETE("/menus/:id", systemRoleApi.DeleteMenu)

			// 系统设置
			authRouter.GET("/settings", systemSettingApi.GetSystemSetting)
			authRouter.PUT("/settings", systemSettingApi.UpdateSystemSetting)

			// 参数配置（键值对 CRUD；/configs/key/:key 与 /configs/values 为认证即可的运行时读取，见 baseRolePolicies）
			authRouter.GET("/configs", systemConfigApi.GetConfigList)
			authRouter.POST("/configs", systemConfigApi.CreateConfig)
			authRouter.PUT("/configs/:id", systemConfigApi.UpdateConfig)
			authRouter.DELETE("/configs/:id", systemConfigApi.DeleteConfig)
			authRouter.GET("/configs/key/:key", systemConfigApi.GetConfigByKey)
			authRouter.GET("/configs/values", systemConfigApi.GetConfigValues)
			authRouter.PUT("/configs/key/:key", systemConfigApi.UpdateConfigByKey)

			// 数据字典（/dicts/:type 为认证即可的运行时查询，见 baseRolePolicies）
			authRouter.GET("/dict-types", systemDictApi.GetDictTypeList)
			authRouter.POST("/dict-types", systemDictApi.CreateDictType)
			authRouter.PUT("/dict-types/:id", systemDictApi.UpdateDictType)
			authRouter.DELETE("/dict-types/:id", systemDictApi.DeleteDictType)
			authRouter.GET("/dict-data", systemDictApi.GetDictDataList)
			authRouter.POST("/dict-data", systemDictApi.CreateDictData)
			authRouter.PUT("/dict-data/:id", systemDictApi.UpdateDictData)
			authRouter.DELETE("/dict-data/:id", systemDictApi.DeleteDictData)
			authRouter.GET("/dicts/:type", systemDictApi.GetDictsByType)

			// 服务监控（菜单 perm system:monitor:view，策略由菜单 api_path 生成）
			authRouter.GET("/monitor/server", systemMonitorApi.GetServerMonitor)

			// 日志管理
			// 操作日志
			authRouter.GET("/operation-logs", systemLogApi.GetOperationLogList)
			authRouter.DELETE("/operation-logs/:id", systemLogApi.DeleteOperationLog)
			authRouter.DELETE("/operation-logs/batch", systemLogApi.BatchDeleteOperationLogs)
			authRouter.DELETE("/operation-logs", systemLogApi.ClearOperationLog)
			// 登录日志
			authRouter.GET("/login-logs", systemLogApi.GetLoginLogList)
			authRouter.DELETE("/login-logs/:id", systemLogApi.DeleteLoginLog)
			authRouter.DELETE("/login-logs/batch", systemLogApi.BatchDeleteLoginLogs)
			authRouter.DELETE("/login-logs", systemLogApi.ClearLoginLog)
		}
	}
}
