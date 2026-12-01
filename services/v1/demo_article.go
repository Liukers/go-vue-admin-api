package v1

import (
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
)

// DemoArticleService 示例模块「文章」业务层
// 示范职责划分：api 层只做参数绑定与响应包装，所有业务规则
// （存在性校验、默认值归一、查询条件组装）都在本层
type DemoArticleService struct{}

// GetArticleList 分页查询（keyword 模糊标题，status 精确过滤）
func (s *DemoArticleService) GetArticleList(page, pageSize int, keyword, status string) ([]models.DemoArticle, int64, error) {
	var articles []models.DemoArticle
	var total int64

	// 查询条件集中组装：后续加过滤项只改这里
	query := global.DB.Model(&models.DemoArticle{})
	if keyword != "" {
		query = query.Where("title LIKE ?", "%"+keyword+"%")
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	// 排序约定：sort 小的在前，同 sort 按 id 倒序（新数据优先）
	if err := query.Order("sort ASC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&articles).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return articles, total, nil
}

// GetArticleByID 详情（不存在返回 404 业务错误，由 api 层统一包装）
func (s *DemoArticleService) GetArticleByID(id uint) (*models.DemoArticle, error) {
	var article models.DemoArticle
	if err := global.DB.First(&article, id).Error; err != nil {
		return nil, res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	return &article, nil
}

// CreateArticle 新增（status 未传时归一为草稿 "0"，与字典 biz_article_status 默认值一致）
func (s *DemoArticleService) CreateArticle(req *models.DemoArticleReq) (uint, error) {
	now := models.LocalTime(time.Now())
	article := models.DemoArticle{
		Title:     req.Title,
		Category:  req.Category,
		Status:    normalizeArticleStatus(req.Status),
		Content:   req.Content,
		Sort:      req.Sort,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := global.DB.Create(&article).Error; err != nil {
		return 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return article.ID, nil
}

// UpdateArticle 编辑（先查存在性，再整体更新业务字段）
func (s *DemoArticleService) UpdateArticle(id uint, req *models.DemoArticleReq) error {
	var article models.DemoArticle
	if err := global.DB.First(&article, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if err := global.DB.Model(&article).Updates(map[string]interface{}{
		"title":      req.Title,
		"category":   req.Category,
		"status":     normalizeArticleStatus(req.Status),
		"content":    req.Content,
		"sort":       req.Sort,
		"updated_at": time.Now(),
	}).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return nil
}

// DeleteArticle 删除（本模块演示硬删除；需要软删除参照 models.SystemUser 的 gorm.DeletedAt 写法）
func (s *DemoArticleService) DeleteArticle(id uint) error {
	result := global.DB.Delete(&models.DemoArticle{}, id)
	if result.Error != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), result.Error)
	}
	if result.RowsAffected == 0 {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	return nil
}

// normalizeArticleStatus 状态归一：空值默认草稿 "0"（非法值由 DTO 的 oneof 校验拦截）
func normalizeArticleStatus(status string) string {
	if status == "" {
		return "0"
	}
	return status
}
