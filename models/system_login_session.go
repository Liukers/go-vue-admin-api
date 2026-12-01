package models

// SystemLoginSession 登录会话表
// 仅用于在线用户展示与强制下线：踢人靠递增 password_version 使旧 token 失效，
// JWTAuth 不校验 jti（避免每请求多一次会话表查询）
type SystemLoginSession struct {
	ID        uint      `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	JTI       string    `gorm:"column:jti;type:varchar(64);uniqueIndex;comment:会话唯一标识（refreshToken的jti）" json:"jti"`
	UserID    uint      `gorm:"column:user_id;index;comment:用户ID" json:"userId"`
	Username  string    `gorm:"column:username;type:varchar(64);comment:用户名" json:"username"`
	IP        string    `gorm:"column:ip;type:varchar(128);comment:登录IP" json:"ip"`
	UserAgent string    `gorm:"column:user_agent;type:varchar(512);comment:用户代理" json:"userAgent"`
	LoginTime LocalTime `gorm:"column:login_time;type:datetime;comment:登录时间" json:"loginTime"`
	ExpiresAt LocalTime `gorm:"column:expires_at;type:datetime;index;comment:会话过期时间（refreshToken过期时间）" json:"expiresAt"`
	CreatedAt LocalTime `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt LocalTime `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (SystemLoginSession) TableName() string {
	return "system_login_session"
}
