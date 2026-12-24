package v1

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestInitRouterNoConflict 路由注册冒烟测试：
// 新增的静态段路由（/users/batch、/users/batch-status、/online-users 等）
// 与既有参数路由（/users/:id 等）共存时 Gin 不得 panic
func TestInitRouterNoConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("路由注册冲突 panic: %v", rec)
		}
	}()
	InitRouter(r)

	// 抽查关键路由已注册
	want := map[string]bool{
		"PUT /api/v1/system/users/:id/unlock":        false,
		"DELETE /api/v1/system/users/batch":          false,
		"PUT /api/v1/system/users/batch-status":      false,
		"GET /api/v1/system/online-users":            false,
		"DELETE /api/v1/system/online-users/:id":     false,
		"POST /api/v1/system/upload":                 false,
		"DELETE /api/v1/system/operation-logs/batch": false,
		"DELETE /api/v1/system/login-logs/batch":     false,
		"GET /api/v1/system/configs":                 false,
		"POST /api/v1/system/configs":                false,
		"PUT /api/v1/system/configs/:id":             false,
		"DELETE /api/v1/system/configs/:id":          false,
		"GET /api/v1/system/configs/key/:key":        false,
		"GET /api/v1/system/configs/values":          false,
		"PUT /api/v1/system/configs/key/:key":        false,
		"GET /api/v1/system/dict-types":              false,
		"POST /api/v1/system/dict-types":             false,
		"PUT /api/v1/system/dict-types/:id":          false,
		"DELETE /api/v1/system/dict-types/:id":       false,
		"GET /api/v1/system/dict-data":               false,
		"POST /api/v1/system/dict-data":              false,
		"PUT /api/v1/system/dict-data/:id":           false,
		"DELETE /api/v1/system/dict-data/:id":        false,
		"GET /api/v1/system/dicts/:type":             false,
		"GET /api/v1/system/monitor/server":          false,
		"GET /api/v1/demo/articles":                  false,
		"GET /api/v1/demo/articles/:id":              false,
		"POST /api/v1/demo/articles":                 false,
		"PUT /api/v1/demo/articles/:id":              false,
		"DELETE /api/v1/demo/articles/:id":           false,
		"GET /api/v1/system/tasks":                   false,
		"GET /api/v1/system/tasks/registry":          false,
		"POST /api/v1/system/tasks":                  false,
		"PUT /api/v1/system/tasks/:id":               false,
		"DELETE /api/v1/system/tasks/:id":            false,
		"POST /api/v1/system/tasks/:id/run":          false,
		"GET /api/v1/system/tasks/logs":              false,
		"GET /api/v1/system/backups":                 false,
		"GET /api/v1/system/backups/operations":      false,
		"POST /api/v1/system/backups":                false,
		"GET /api/v1/system/backups/:id/download":    false,
		"DELETE /api/v1/system/backups/:id":          false,
		"POST /api/v1/system/backups/:id/restore":    false,
		"GET /api/v1/system/notices":                 false,
		"POST /api/v1/system/notices":                false,
		"PUT /api/v1/system/notices/:id":             false,
		"DELETE /api/v1/system/notices/:id":          false,
		"PUT /api/v1/system/notices/:id/publish":     false,
		"PUT /api/v1/system/notices/:id/offline":     false,
		"GET /api/v1/system/messages":                false,
		"GET /api/v1/system/messages/unread-count":   false,
		"PUT /api/v1/system/messages/read-all":       false,
		"PUT /api/v1/system/messages/:id/read":       false,
		"GET /api/v1/system/operation-logs/export":   false,
		"GET /api/v1/system/login-logs/export":       false,
	}
	for _, ri := range r.Routes() {
		key := ri.Method + " " + ri.Path
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("路由未注册: %s", key)
		}
	}
}

// TestUploadsStaticNosniff /uploads 静态响应必须带 X-Content-Type-Options: nosniff
// （配合上传内容嗅探，防伪造图片被浏览器当作 HTML/JS 执行）
func TestUploadsStaticNosniff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	InitRouter(r)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/uploads/nonexistent.png", nil))
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, 期望 nosniff", got)
	}
}

func TestSystemRoutesUseSingleMiddlewareChain(t *testing.T) {
	oldMode := gin.Mode()
	oldDebugPrint := gin.DebugPrintRouteFunc
	gin.SetMode(gin.DebugMode)
	handlerCounts := make(map[string]int)
	gin.DebugPrintRouteFunc = func(httpMethod, absolutePath, _ string, nuHandlers int) {
		handlerCounts[httpMethod+" "+absolutePath] = nuHandlers
	}
	defer func() {
		gin.DebugPrintRouteFunc = oldDebugPrint
		gin.SetMode(oldMode)
	}()

	r := gin.New()
	InitRouter(r)

	// gin.New + CORS + 五个认证/日志/限流中间件 + handler = 7。
	// 重复 Use 会叠加黑名单、JWT 与操作日志中间件，使数量升到 10。
	for _, key := range []string{
		"GET /api/v1/system/backups",
		"POST /api/v1/system/backups",
		"POST /api/v1/system/backups/:id/restore",
	} {
		if got := handlerCounts[key]; got != 7 {
			t.Errorf("%s 中间件链长度 = %d, 期望 7", key, got)
		}
	}
}
