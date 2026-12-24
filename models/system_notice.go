package models

import "time"

// SystemNotice 通知公告。
type SystemNotice struct {
	ID          uint       `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	Title       string     `gorm:"column:title;type:varchar(200);not null;comment:标题" json:"title"`
	Content     string     `gorm:"column:content;type:text;not null;comment:纯文本正文" json:"content"`
	Status      int        `gorm:"column:status;type:tinyint;default:1;index:idx_notice_status_time,priority:1;comment:状态 1草稿 2已发布 3已下线" json:"status"`
	PublisherID uint       `gorm:"column:publisher_id;comment:发布人用户ID" json:"publisherId"`
	PublishedAt *time.Time `gorm:"column:published_at;type:datetime;index:idx_notice_status_time,priority:2;comment:发布时间" json:"publishedAt"`
	CreatedAt   LocalTime  `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt   LocalTime  `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (SystemNotice) TableName() string {
	return "system_notice"
}

// SystemNoticeRead 用户对公告的首次已读记录。
type SystemNoticeRead struct {
	ID       uint      `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	NoticeID uint      `gorm:"column:notice_id;not null;uniqueIndex:uk_notice_user,priority:1;comment:公告ID" json:"noticeId"`
	UserID   uint      `gorm:"column:user_id;not null;uniqueIndex:uk_notice_user,priority:2;index;comment:用户ID" json:"userId"`
	ReadAt   time.Time `gorm:"column:read_at;type:datetime;not null;comment:首次已读时间" json:"readAt"`
}

func (SystemNoticeRead) TableName() string {
	return "system_notice_read"
}

// SystemNoticeReq 公告新增/编辑请求。
type SystemNoticeReq struct {
	Title   string `json:"title" binding:"required,max=200"`
	Content string `json:"content" binding:"required,max=10000"`
}

// SystemNoticeMessageRes 当前用户公告消息。
type SystemNoticeMessageRes struct {
	ID          uint       `gorm:"column:id" json:"id"`
	Title       string     `gorm:"column:title" json:"title"`
	Content     string     `gorm:"column:content" json:"content"`
	PublishedAt *time.Time `gorm:"column:published_at" json:"publishedAt"`
	IsRead      bool       `gorm:"column:is_read" json:"read"`
	ReadAt      *time.Time `gorm:"column:read_at" json:"readAt"`
}
