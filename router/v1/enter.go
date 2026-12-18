package v1

import (
	"go-vue-admin/middleware"

	"github.com/gin-gonic/gin"
)

// InitRouter 初始化路由
func InitRouter(r *gin.Engine) *gin.RouterGroup {
	r.Use(middleware.Cors())

	// 健康检查（无需鉴权，供负载均衡/容器探活使用）
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// 上传文件静态服务：文件名为 UUID 不可枚举，公开访问可接受；
	// nosniff 阻止浏览器嗅探篡改 Content-Type（配合上传时的图片内容校验，
	// 防止伪造图片被当作 HTML/JS 执行）
	uploads := r.Group("/uploads", func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Next()
	})
	uploads.Static("", "./uploads")

	apiV1 := r.Group("/api/v1")
	{
		InitSystemRouter(apiV1)
		InitDemoRouter(apiV1)
	}

	return apiV1
}
