package models

// SystemConfig 通用参数配置表（RuoYi sys_config 同款键值对配置）
// 替代原 system_setting 的两个硬编码开关，内置键见 constants.ConfigKeyXxx
type SystemConfig struct {
	ID          uint      `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	ConfigKey   string    `gorm:"column:config_key;type:varchar(128);uniqueIndex;comment:配置键" json:"configKey"`
	ConfigValue string    `gorm:"column:config_value;type:text;comment:配置值" json:"configValue"`
	ConfigName  string    `gorm:"column:config_name;type:varchar(128);comment:配置名称" json:"configName"`
	Remark      string    `gorm:"column:remark;type:varchar(512);comment:备注" json:"remark"`
	BuiltIn     bool      `gorm:"column:built_in;type:tinyint;default:0;comment:是否内置（内置键不可删除、不可改键名）" json:"builtIn"`
	CreatedAt   LocalTime `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt   LocalTime `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (SystemConfig) TableName() string {
	return "system_config"
}

// SystemConfigReq 参数配置新增/编辑请求参数
// ConfigKey 编辑时可为空（不变更键名）；内置键不允许变更键名
type SystemConfigReq struct {
	ConfigKey   string `json:"configKey" binding:"omitempty,max=128"`
	ConfigValue string `json:"configValue" binding:"required"`
	ConfigName  string `json:"configName" binding:"required,max=128"`
	Remark      string `json:"remark" binding:"omitempty,max=512"`
}

// SystemConfigValueReq 按键写入配置值请求参数（可视化设置表单用）
type SystemConfigValueReq struct {
	ConfigValue string `json:"configValue" binding:"omitempty"`
}
