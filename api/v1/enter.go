package v1

import (
	"go-vue-admin/services/v1"
)

type ApiGroup struct {
	SystemUserApi
	SystemRoleApi
	SystemLogApi
	SystemSettingApi
	SystemCaptchaApi
	SystemOnlineApi
	SystemUploadApi
	SystemConfigApi
	SystemDictApi
	DemoArticleApi
	SystemMonitorApi
	SystemTaskApi
	SystemBackupApi
	SystemNoticeApi
}

var (
	systemUserService    = v1.ServiceGroupApp.SystemUserService
	systemRoleService    = v1.ServiceGroupApp.SystemRoleService
	systemLogService     = v1.ServiceGroupApp.SystemLogService
	systemSettingService = v1.ServiceGroupApp.SystemSettingService
	systemOnlineService  = v1.ServiceGroupApp.SystemOnlineService
	systemConfigService  = v1.ServiceGroupApp.SystemConfigService
	systemDictService    = v1.ServiceGroupApp.SystemDictService
	demoArticleService   = v1.ServiceGroupApp.DemoArticleService
	systemTaskService    = v1.ServiceGroupApp.SystemTaskService
	systemBackupService  = v1.ServiceGroupApp.SystemBackupService
	systemNoticeService  = v1.ServiceGroupApp.SystemNoticeService
)

var ApiGroupApp = new(ApiGroup)
