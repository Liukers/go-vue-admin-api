package v1

import (
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
)

// setupDemoDB 准备示例模块表
func setupDemoDB(t *testing.T) {
	t.Helper()
	setupUserDB(t) // 复用 sqlite 初始化（global.DB/Log）
	if err := global.DB.AutoMigrate(&models.DemoArticle{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
}

func createArticle(t *testing.T, s *DemoArticleService, title, status string) uint {
	t.Helper()
	id, err := s.CreateArticle(&models.DemoArticleReq{Title: title, Status: status})
	if err != nil {
		t.Fatalf("创建文章 %s 失败: %v", title, err)
	}
	return id
}

func TestDemoArticleCRUD(t *testing.T) {
	setupDemoDB(t)
	s := &DemoArticleService{}

	// 创建（status 未传默认草稿 "0"）
	id := createArticle(t, s, "第一篇", "")

	article, err := s.GetArticleByID(id)
	if err != nil {
		t.Fatalf("查询详情失败: %v", err)
	}
	if article.Status != "0" {
		t.Errorf("默认状态 = %q, 期望草稿 0", article.Status)
	}

	// 更新
	if err := s.UpdateArticle(id, &models.DemoArticleReq{
		Title: "第一篇(改)", Status: "1", Content: "正文", Sort: 5,
	}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	article, _ = s.GetArticleByID(id)
	if article.Title != "第一篇(改)" || article.Status != "1" || article.Sort != 5 {
		t.Errorf("更新后 = %+v", article)
	}

	// 删除 + 不存在 404
	if err := s.DeleteArticle(id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	assertAppErrCode(t, func() error { _, err := s.GetArticleByID(id); return err }(), res.ErrorCodeNotFound)
	assertAppErrCode(t, s.DeleteArticle(id), res.ErrorCodeNotFound)
	assertAppErrCode(t, s.UpdateArticle(id, &models.DemoArticleReq{Title: "x"}), res.ErrorCodeNotFound)
}

func TestDemoArticleListFilter(t *testing.T) {
	setupDemoDB(t)
	s := &DemoArticleService{}

	createArticle(t, s, "Go 入门", "1")
	createArticle(t, s, "Go 进阶", "0")
	createArticle(t, s, "Vue 实战", "1")

	// keyword 模糊 title
	_, total, err := s.GetArticleList(1, 10, "Go", "")
	if err != nil || total != 2 {
		t.Errorf("keyword=Go total = %d, 期望 2 (err=%v)", total, err)
	}
	// status 精确过滤
	_, total, _ = s.GetArticleList(1, 10, "", "1")
	if total != 2 {
		t.Errorf("status=1 total = %d, 期望 2", total)
	}
	// 组合过滤
	articles, total, _ := s.GetArticleList(1, 10, "Go", "1")
	if total != 1 || articles[0].Title != "Go 入门" {
		t.Errorf("组合过滤 = %v(total=%d)", articles, total)
	}
	// 分页
	_, total, _ = s.GetArticleList(2, 2, "", "")
	if total != 3 {
		t.Errorf("分页 total = %d, 期望 3", total)
	}
	page2, _, _ := s.GetArticleList(2, 2, "", "")
	if len(page2) != 1 {
		t.Errorf("第2页条数 = %d, 期望 1", len(page2))
	}
}

func TestDemoArticleDictSeed(t *testing.T) {
	setupDictDB(t)

	if err := EnsureBuiltinDicts(global.DB); err != nil {
		t.Fatalf("种子失败: %v", err)
	}

	// 示范字典：built_in=false（可删可改的自定义字典示范）
	var dictType models.SystemDictType
	if err := global.DB.Where("dict_type = ?", "biz_article_status").First(&dictType).Error; err != nil {
		t.Fatalf("示范字典不存在: %v", err)
	}
	if dictType.BuiltIn {
		t.Error("biz_article_status 应为非内置（示范自定义字典）")
	}
	var items []models.SystemDictData
	global.DB.Where("dict_type = ?", "biz_article_status").Order("dict_sort").Find(&items)
	if len(items) != 2 || items[0].DictLabel != "草稿" || items[0].TagType != "info" ||
		items[1].DictLabel != "已发布" || items[1].TagType != "success" {
		t.Errorf("示范字典数据项 = %v", items)
	}
	for _, item := range items {
		if item.BuiltIn {
			t.Errorf("示范字典数据项 %s 应为非内置", item.DictValue)
		}
	}

	// 与 sys_ 内置字典的区分仍然成立
	var sysType models.SystemDictType
	global.DB.Where("dict_type = ?", "sys_user_status").First(&sysType)
	if !sysType.BuiltIn {
		t.Error("sys_user_status 应保持内置")
	}

	// 运行时查询可用
	s := &SystemDictService{}
	if got := len(s.GetDictItems("biz_article_status")); got != 2 {
		t.Errorf("运行时查询 = %d 项, 期望 2", got)
	}

	// 幂等：重复执行不重复、不覆盖
	if err := EnsureBuiltinDicts(global.DB); err != nil {
		t.Fatalf("重复种子失败: %v", err)
	}
	var count int64
	global.DB.Model(&models.SystemDictData{}).Where("dict_type = ?", "biz_article_status").Count(&count)
	if count != 2 {
		t.Errorf("重复执行后示范字典数据项 = %d, 期望 2", count)
	}
}
