package models

// SystemDictType 数据字典类型表
type SystemDictType struct {
	ID        uint      `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	DictName  string    `gorm:"column:dict_name;type:varchar(128);comment:字典名称" json:"dictName"`
	DictType  string    `gorm:"column:dict_type;type:varchar(128);uniqueIndex;comment:类型编码" json:"dictType"`
	Status    int       `gorm:"column:status;type:tinyint;default:1;comment:状态 1启用 2禁用" json:"status"`
	BuiltIn   bool      `gorm:"column:built_in;type:tinyint;default:0;comment:是否内置（内置不可删除/不可改类型编码）" json:"builtIn"`
	Remark    string    `gorm:"column:remark;type:varchar(512);comment:备注" json:"remark"`
	CreatedAt LocalTime `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt LocalTime `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (SystemDictType) TableName() string {
	return "system_dict_type"
}

// SystemDictData 数据字典数据项表
type SystemDictData struct {
	ID       uint   `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	DictType string `gorm:"column:dict_type;type:varchar(128);index;uniqueIndex:uk_dict_type_value,priority:1;comment:关联类型编码" json:"dictType"`
	// (dict_type, dict_value) 复合唯一索引：应用层 checkValueUnique 提供友好错误提示，
	// 数据库唯一约束兜底防并发/种子交错产生重复
	DictLabel string    `gorm:"column:dict_label;type:varchar(128);comment:标签" json:"dictLabel"`
	DictValue string    `gorm:"column:dict_value;type:varchar(128);uniqueIndex:uk_dict_type_value,priority:2;comment:键值" json:"dictValue"`
	DictSort  int       `gorm:"column:dict_sort;default:0;comment:排序" json:"dictSort"`
	TagType   string    `gorm:"column:tag_type;type:varchar(32);comment:标签颜色 success/danger/warning/info/primary" json:"tagType"`
	Status    int       `gorm:"column:status;type:tinyint;default:1;comment:状态 1启用 2禁用" json:"status"`
	BuiltIn   bool      `gorm:"column:built_in;type:tinyint;default:0;comment:是否内置（内置不可删除/不可改键值）" json:"builtIn"`
	Remark    string    `gorm:"column:remark;type:varchar(512);comment:备注" json:"remark"`
	CreatedAt LocalTime `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt LocalTime `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (SystemDictData) TableName() string {
	return "system_dict_data"
}

// DictDataItem 运行时字典项（GET /dicts/:type 的返回元素，仅启用项）
type DictDataItem struct {
	DictLabel string `json:"dictLabel"`
	DictValue string `json:"dictValue"`
	TagType   string `json:"tagType"`
	DictSort  int    `json:"dictSort"`
}

// SystemDictTypeReq 字典类型新增/编辑请求参数
// DictType 编辑时可为空（不变更编码）；内置类型不允许变更编码
type SystemDictTypeReq struct {
	DictName string `json:"dictName" binding:"required,max=128"`
	DictType string `json:"dictType" binding:"omitempty,max=128"`
	Status   int    `json:"status" binding:"omitempty,oneof=1 2"`
	Remark   string `json:"remark" binding:"omitempty,max=512"`
}

// SystemDictDataReq 字典数据项新增/编辑请求参数
// DictType 仅创建时生效（编辑不允许移动数据项到其他类型）
type SystemDictDataReq struct {
	DictType  string `json:"dictType" binding:"required,max=128"`
	DictLabel string `json:"dictLabel" binding:"required,max=128"`
	DictValue string `json:"dictValue" binding:"required,max=128"`
	DictSort  int    `json:"dictSort"`
	TagType   string `json:"tagType" binding:"omitempty,oneof=success danger warning info primary"`
	Status    int    `json:"status" binding:"omitempty,oneof=1 2"`
	Remark    string `json:"remark" binding:"omitempty,max=512"`
}
