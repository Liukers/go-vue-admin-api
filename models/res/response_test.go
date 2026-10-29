package res_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"go-vue-admin/models/res"

	"github.com/gin-gonic/gin"
)

// doRequest 在测试上下文里执行一个 handler 并返回解析后的响应体
func doRequest(t *testing.T, handler func(c *gin.Context)) res.Response {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handler(c)

	var resp res.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应体不是合法JSON: %v (%s)", err, w.Body.String())
	}
	return resp
}

func TestSuccess(t *testing.T) {
	resp := doRequest(t, func(c *gin.Context) {
		res.Success(c, map[string]string{"name": "admin"})
	})
	if resp.Code != res.SuccessCode || resp.Message != res.SuccessMsg {
		t.Errorf("code/message = %d/%q", resp.Code, resp.Message)
	}
	data, ok := resp.Data.(map[string]interface{})
	if !ok || data["name"] != "admin" {
		t.Errorf("data = %v", resp.Data)
	}
}

func TestFail(t *testing.T) {
	// Fail 的 message 应来自 ErrorCodeMap，而非调用方自定义
	resp := doRequest(t, func(c *gin.Context) {
		res.Fail(c, res.ErrorCodeTokenInvalid)
	})
	if resp.Code != res.ErrorCodeTokenInvalid {
		t.Errorf("code = %d", resp.Code)
	}
	if resp.Message != "无效的token" {
		t.Errorf("message = %q", resp.Message)
	}
	if resp.Data != nil {
		t.Errorf("data = %v, 期望 nil", resp.Data)
	}
}

func TestFailWithMessage(t *testing.T) {
	resp := doRequest(t, func(c *gin.Context) {
		res.FailWithMessage(c, res.ErrorCodeBusinessError, "系统保留角色不能禁用")
	})
	if resp.Code != res.ErrorCodeBusinessError || resp.Message != "系统保留角色不能禁用" {
		t.Errorf("code/message = %d/%q", resp.Code, resp.Message)
	}
}

func TestUnauthorized(t *testing.T) {
	resp := doRequest(t, func(c *gin.Context) {
		res.Unauthorized(c, "请求未携带token，无法访问")
	})
	if resp.Code != res.ErrorCodeUnauthorized || resp.Message != "请求未携带token，无法访问" {
		t.Errorf("code/message = %d/%q", resp.Code, resp.Message)
	}
}

func TestPageSuccess(t *testing.T) {
	resp := doRequest(t, func(c *gin.Context) {
		res.PageSuccess(c, []string{"a", "b"}, 2, 1, 10)
	})
	if resp.Code != res.SuccessCode {
		t.Errorf("code = %d", resp.Code)
	}
	data, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("data = %v", resp.Data)
	}
	if data["total"].(float64) != 2 || data["page"].(float64) != 1 || data["pageSize"].(float64) != 10 {
		t.Errorf("分页字段异常: %v", data)
	}
	if list, ok := data["list"].([]interface{}); !ok || len(list) != 2 {
		t.Errorf("list 异常: %v", data["list"])
	}
}

func TestErrorWithAppError(t *testing.T) {
	// AppError 的业务消息应正常返回客户端
	resp := doRequest(t, func(c *gin.Context) {
		res.Error(c, res.NewAppError(res.ErrorCodeBusinessError, "不能删除最后一个超级管理员"))
	})
	if resp.Code != res.ErrorCodeBusinessError || resp.Message != "不能删除最后一个超级管理员" {
		t.Errorf("code/message = %d/%q", resp.Code, resp.Message)
	}
}

func TestErrorWithPlainError(t *testing.T) {
	// 普通错误不透传原始信息，统一返回内部错误码
	resp := doRequest(t, func(c *gin.Context) {
		res.Error(c, errPlain{})
	})
	if resp.Code != res.ErrorCodeInternalServer {
		t.Errorf("code = %d", resp.Code)
	}
	if resp.Message != "服务器内部错误" {
		t.Errorf("message = %q, 不应透传原始错误", resp.Message)
	}
}

type errPlain struct{}

func (errPlain) Error() string { return "sql: connection refused" }
