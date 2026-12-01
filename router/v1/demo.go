package v1

import (
	v1 "go-vue-admin/api/v1"
	"go-vue-admin/middleware"

	"github.com/gin-gonic/gin"
)

var demoArticleApi = v1.ApiGroupApp.DemoArticleApi

// InitDemoRouter 初始化示例模块路由
// 示范新模块如何挂路由：与 system 认证组完全相同的中间件链
// （黑名单 → JWT → Casbin → 操作日志 → API 限流），顺序不能乱——
// 黑名单必须在 JWTAuth 之前（临期 token 自动换发会绕过黑名单，见 system.go 注释）
func InitDemoRouter(rg *gin.RouterGroup) {
	demo := rg.Group("/demo").Use(
		middleware.TokenBlacklistMiddleware(),
		middleware.JWTAuth(),
		middleware.CasbinAuth(),
		middleware.OperationLog(),
		middleware.APIRateLimit(),
	)
	{
		demo.GET("/articles", demoArticleApi.GetArticleList)
		demo.GET("/articles/:id", demoArticleApi.GetArticle)
		demo.POST("/articles", demoArticleApi.CreateArticle)
		demo.PUT("/articles/:id", demoArticleApi.UpdateArticle)
		demo.DELETE("/articles/:id", demoArticleApi.DeleteArticle)
	}
}
