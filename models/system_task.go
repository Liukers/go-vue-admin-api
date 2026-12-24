package models

import "time"

// SystemScheduledTask 定时任务定义表
// task_key 必须来自代码注册表（安全边界：禁止任意 shell/SQL 执行）
type SystemScheduledTask struct {
	ID          uint       `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	TaskKey     string     `gorm:"column:task_key;type:varchar(64);uniqueIndex;comment:任务标识（代码注册）" json:"taskKey"`
	TaskName    string     `gorm:"column:task_name;type:varchar(128);comment:任务名称" json:"taskName"`
	CronExpr    string     `gorm:"column:cron_expr;type:varchar(64);comment:CRON表达式（标准5段或@描述符）" json:"cronExpr"`
	Status      int        `gorm:"column:status;type:tinyint;default:2;comment:状态 1启用 2禁用" json:"status"`
	BuiltIn     bool       `gorm:"column:built_in;type:tinyint;default:0;comment:是否内置（内置不可删除）" json:"builtIn"`
	Remark      string     `gorm:"column:remark;type:varchar(512);comment:备注" json:"remark"`
	LastRunAt   *time.Time `gorm:"column:last_run_at;type:datetime;comment:最近执行时间" json:"lastRunAt"`
	LastStatus  int        `gorm:"column:last_status;type:tinyint;default:0;comment:最近状态 0未执行 1成功 2失败" json:"lastStatus"`
	LastMessage string     `gorm:"column:last_message;type:varchar(1024);comment:最近执行消息" json:"lastMessage"`
	CreatedAt   LocalTime  `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt   LocalTime  `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (SystemScheduledTask) TableName() string {
	return "system_scheduled_task"
}

// SystemScheduledTaskLog 定时任务执行日志表
type SystemScheduledTaskLog struct {
	ID          uint       `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	TaskKey     string     `gorm:"column:task_key;type:varchar(64);index:idx_task_created,priority:1;comment:任务标识" json:"taskKey"`
	TaskName    string     `gorm:"column:task_name;type:varchar(128);comment:任务名称" json:"taskName"`
	TriggerType int        `gorm:"column:trigger_type;type:tinyint;comment:触发方式 1定时 2手动" json:"triggerType"`
	Status      int        `gorm:"column:status;type:tinyint;comment:状态 1成功 2失败 3运行中" json:"status"`
	Message     string     `gorm:"column:message;type:varchar(1024);comment:执行消息" json:"message"`
	DurationMs  int64      `gorm:"column:duration_ms;comment:耗时(ms)" json:"durationMs"`
	StartedAt   time.Time  `gorm:"column:started_at;type:datetime;not null;comment:开始时间" json:"startedAt"`
	FinishedAt  *time.Time `gorm:"column:finished_at;type:datetime;comment:结束时间" json:"finishedAt"`
	CreatedAt   time.Time  `gorm:"column:created_at;type:datetime;not null;index:idx_task_created,priority:2;comment:创建时间" json:"createdAt"`
}

func (SystemScheduledTaskLog) TableName() string {
	return "system_scheduled_task_log"
}

// TaskRegistryItem 已注册任务信息（供新增任务下拉）
type TaskRegistryItem struct {
	TaskKey  string `json:"taskKey"`
	TaskName string `json:"taskName"`
}

// SystemTaskCreateReq 挂载定时任务请求参数
type SystemTaskCreateReq struct {
	TaskKey  string `json:"taskKey" binding:"required,max=64"`
	CronExpr string `json:"cronExpr" binding:"required,max=64"`
	Status   int    `json:"status" binding:"omitempty,oneof=1 2"`
	Remark   string `json:"remark" binding:"omitempty,max=512"`
}

// SystemTaskUpdateReq 更新定时任务请求参数（内置任务不允许变更 taskKey）
type SystemTaskUpdateReq struct {
	TaskKey  string `json:"taskKey" binding:"omitempty,max=64"`
	CronExpr string `json:"cronExpr" binding:"required,max=64"`
	Status   int    `json:"status" binding:"omitempty,oneof=1 2"`
	Remark   string `json:"remark" binding:"omitempty,max=512"`
}
