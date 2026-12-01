package models

// DemoArticle 示例业务模块「文章」模型
// 定位：二次开发的参考实现（活文档）——新模块照抄本文件 + 对应
// service/api/router/种子 的写法即可，各层职责见对应文件的注释
type DemoArticle struct {
	ID        uint      `gorm:"column:id;primarykey;comment:主键ID" json:"id"`
	Title     string    `gorm:"column:title;type:varchar(200);not null;comment:标题" json:"title"`
	Category  string    `gorm:"column:category;type:varchar(64);comment:分类" json:"category"`
	Status    string    `gorm:"column:status;type:varchar(8);default:'0';comment:状态（字典 biz_article_status：0草稿 1已发布）" json:"status"`
	Content   string    `gorm:"column:content;type:text;comment:正文" json:"content"`
	Sort      int       `gorm:"column:sort;default:0;comment:排序" json:"sort"`
	CreatedAt LocalTime `gorm:"column:created_at;type:datetime;not null;comment:创建时间" json:"createdAt"`
	UpdatedAt LocalTime `gorm:"column:updated_at;type:datetime;not null;comment:更新时间" json:"updatedAt"`
}

func (DemoArticle) TableName() string {
	return "demo_article"
}

// DemoArticleReq 文章新增/编辑请求参数
// Status 对应字典 biz_article_status 的 value（"0"草稿/"1"已发布），不传默认草稿
type DemoArticleReq struct {
	Title    string `json:"title" binding:"required,max=200"`
	Category string `json:"category" binding:"omitempty,max=64"`
	Status   string `json:"status" binding:"omitempty,oneof=0 1"`
	Content  string `json:"content" binding:"omitempty"`
	Sort     int    `json:"sort"`
}
