package v1

import (
	"errors"
	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"strconv"
	"time"
)

// SystemSettingService 系统设置服务（兼容层）
// Deprecated 存储已迁移到 system_config 通用配置表（内置键 sys.log.operation /
// sys.log.login），本服务保留原有方法签名与语义，内部读写新配置，
// 使 GET/PUT /settings 端点与所有开关消费方（操作/登录日志）无感切换
type SystemSettingService struct{}

// configSvc 复用通用配置服务的缓存读取
var configSvc = &SystemConfigService{}

// GetSetting 获取系统设置（从内置配置键回读；键缺失时按默认关闭，兼容迁移未执行的场景）
func (s *SystemSettingService) GetSetting() (*models.SystemSetting, error) {
	setting := &models.SystemSetting{
		EnableOperationLog: 2, // 默认关闭
		EnableLoginLog:     2, // 默认关闭
	}
	if value, found := configSvc.GetConfigValue(constants.ConfigKeyLogOperation); found {
		if v, err := strconv.Atoi(value); err == nil {
			setting.EnableOperationLog = v
		}
	}
	if value, found := configSvc.GetConfigValue(constants.ConfigKeyLogLogin); found {
		if v, err := strconv.Atoi(value); err == nil {
			setting.EnableLoginLog = v
		}
	}
	// 最后更新时间取内置键的最近更新：旧 system_setting 表已停写，
	// 不回填会向前端返回 Go 零值时间（0001-01-01）
	var latest *time.Time
	if err := global.DB.Model(&models.SystemConfig{}).
		Where("config_key IN ?", []string{constants.ConfigKeyLogOperation, constants.ConfigKeyLogLogin}).
		Select("MAX(updated_at)").Scan(&latest).Error; err != nil {
		// 查询失败仅影响 updatedAt 展示，不回填零值以外的处理，但需留痕
		global.Log.Debugf("查询内置配置更新时间失败: %v", err)
	}
	if latest != nil {
		setting.UpdatedAt = models.LocalTime(*latest)
	}
	return setting, nil
}

// UpdateSetting 更新系统设置（写入内置配置键，写后缓存自动失效）
func (s *SystemSettingService) UpdateSetting(setting *models.SystemSetting) error {
	if setting == nil {
		return errors.New("设置信息不能为空")
	}
	if err := updateBuiltinConfigValue(constants.ConfigKeyLogOperation, setting.EnableOperationLog); err != nil {
		return err
	}
	return updateBuiltinConfigValue(constants.ConfigKeyLogLogin, setting.EnableLoginLog)
}

// updateBuiltinConfigValue 更新内置键的值（键由迁移保证存在；不存在时补建，防御老库未迁移场景）
func updateBuiltinConfigValue(key string, value int) error {
	var config models.SystemConfig
	err := global.DB.Where("config_key = ?", key).First(&config).Error
	if err != nil {
		// 键不存在：按内置键补建（与 EnsureBuiltinConfigs 的默认一致）
		now := models.LocalTime(time.Now())
		config = models.SystemConfig{
			ConfigKey:   key,
			ConfigValue: strconv.Itoa(value),
			BuiltIn:     true,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if createErr := global.DB.Create(&config).Error; createErr != nil {
			return createErr
		}
		invalidateConfigCache()
		return nil
	}
	if err := global.DB.Model(&config).Updates(map[string]interface{}{
		"config_value": strconv.Itoa(value),
		"updated_at":   time.Now(),
	}).Error; err != nil {
		return err
	}
	invalidateConfigCache()
	return nil
}

// IsOperationLogEnabled 检查操作日志是否开启
func (s *SystemSettingService) IsOperationLogEnabled() bool {
	return configSvc.GetBoolConfig(constants.ConfigKeyLogOperation)
}

// IsLoginLogEnabled 检查登录日志是否开启
func (s *SystemSettingService) IsLoginLogEnabled() bool {
	return configSvc.GetBoolConfig(constants.ConfigKeyLogLogin)
}
