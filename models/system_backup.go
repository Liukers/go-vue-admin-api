package models

// SystemBackupRecord 数据备份记录表
type SystemBackupRecord struct {
	ID          uint      `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	FileName    string    `gorm:"column:file_name;type:varchar(128);uniqueIndex;comment:备份文件名" json:"fileName"`
	FilePath    string    `gorm:"column:file_path;type:varchar(255);comment:存储路径" json:"filePath"`
	FileSize    int64     `gorm:"column:file_size;comment:文件大小(字节)" json:"fileSize"`
	Status      int       `gorm:"column:status;type:tinyint;comment:状态 1成功 2失败" json:"status"`
	Message     string    `gorm:"column:message;type:varchar(1024);comment:结果消息" json:"message"`
	TriggerType int       `gorm:"column:trigger_type;type:tinyint;comment:触发方式 1手动 2定时 3恢复前安全备份" json:"triggerType"`
	CreatedAt   LocalTime `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
}

func (SystemBackupRecord) TableName() string {
	return "system_backup_record"
}
