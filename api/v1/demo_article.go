package v1

import (
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
)

// DemoArticleApi 示例模块「文章」接口层
// 示范 api 层职责：绑定/校验参数 → 调 service → 用 res 包统一回包，
// 不写任何业务规则；Swagger 注解即接口文档（改完跑 make swagger）
type DemoArticleApi struct{}

// GetArticleList
// @Tags 示例模块-文章
// @Summary 获取文章列表
// @Description 分页查询文章，keyword 模糊匹配标题，status 精确过滤（字典 biz_article_status）
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param keyword query string false "关键词（标题）"
// @Param status query string false "状态：0草稿 1已发布"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.DemoArticle}} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/demo/articles [get]
func (a *DemoArticleApi) GetArticleList(c *gin.Context) {
	// 分页参数解析与上限保护是列表接口的固定套路（参照用户列表）
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))
	const maxPageSize = 100
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if page < 1 {
		page = 1
	}

	articles, total, err := demoArticleService.GetArticleList(page, pageSize, c.Query("keyword"), c.Query("status"))
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, articles, total, page, pageSize)
}

// GetArticle
// @Tags 示例模块-文章
// @Summary 获取文章详情
// @Produce json
// @Security BearerAuth
// @Param id path int true "文章ID"
// @Success 200 {object} res.Response{data=models.DemoArticle} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "文章不存在"
// @Router /api/v1/demo/articles/{id} [get]
func (a *DemoArticleApi) GetArticle(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	article, err := demoArticleService.GetArticleByID(id)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, article)
}

// CreateArticle
// @Tags 示例模块-文章
// @Summary 创建文章
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.DemoArticleReq true "文章数据"
// @Success 200 {object} res.Response{data=uint} "创建成功，返回文章ID"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/demo/articles [post]
func (a *DemoArticleApi) CreateArticle(c *gin.Context) {
	var req models.DemoArticleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		// 校验失败统一走 ValidationError（中文字段名提示），不要直接 res.Error
		res.ValidationError(c, err)
		return
	}

	id, err := demoArticleService.CreateArticle(&req)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, id)
}

// UpdateArticle
// @Tags 示例模块-文章
// @Summary 更新文章
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "文章ID"
// @Param data body models.DemoArticleReq true "文章数据"
// @Success 200 {object} res.Response "更新成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "文章不存在"
// @Router /api/v1/demo/articles/{id} [put]
func (a *DemoArticleApi) UpdateArticle(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	var req models.DemoArticleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := demoArticleService.UpdateArticle(id, &req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// DeleteArticle
// @Tags 示例模块-文章
// @Summary 删除文章
// @Produce json
// @Security BearerAuth
// @Param id path int true "文章ID"
// @Success 200 {object} res.Response "删除成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "文章不存在"
// @Router /api/v1/demo/articles/{id} [delete]
func (a *DemoArticleApi) DeleteArticle(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := demoArticleService.DeleteArticle(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}
