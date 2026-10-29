package res_test

import (
	"errors"
	"strings"
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models/res"

	"github.com/sirupsen/logrus"
)

func TestMain(m *testing.M) {
	// res.Error 等函数依赖全局 logger，测试中提供静默实例
	global.Log = logrus.New()
	m.Run()
}

func TestGetErrorMsg(t *testing.T) {
	tests := []struct {
		name string
		code int
		want string
	}{
		{"成功码", res.SuccessCode, res.SuccessMsg},
		{"参数错误", res.ErrorCodeParamInvalid, "请求参数错误"},
		{"未授权", res.ErrorCodeUnauthorized, "未登录或登录已过期"},
		{"token无效", res.ErrorCodeTokenInvalid, "无效的token"},
		{"业务错误", res.ErrorCodeBusinessError, "业务处理失败"},
		{"资源不存在", res.ErrorCodeNotFound, "资源不存在"},
		{"内部错误", res.ErrorCodeInternalServer, "服务器内部错误"},
		{"限流", res.ErrorCodeTooManyRequests, "请求过于频繁，请稍后再试"},
		// 未定义的码应返回默认提示，而不是空串
		{"未知错误码", 999999, "未知错误"},
		{"零值码", 0, "未知错误"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := res.GetErrorMsg(tt.code); got != tt.want {
				t.Errorf("GetErrorMsg(%d) = %q, 期望 %q", tt.code, got, tt.want)
			}
		})
	}
}

func TestAppErrorError(t *testing.T) {
	// 不带内部错误
	e := res.NewAppError(res.ErrorCodeBusinessError, "业务处理失败")
	if got := e.Error(); got != "[3000] 业务处理失败" {
		t.Errorf("Error() = %q", got)
	}

	// 携带内部错误
	inner := errors.New("connection refused")
	e2 := res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "服务器内部错误", inner)
	got := e2.Error()
	if !strings.Contains(got, "[5000]") || !strings.Contains(got, "服务器内部错误") || !strings.Contains(got, "connection refused") {
		t.Errorf("Error() = %q, 应包含错误码/消息/内部错误", got)
	}

	// Unwrap 支持 errors.Is/As
	if !errors.Is(e2, inner) {
		t.Error("errors.Is 应能通过 Unwrap 匹配内部错误")
	}
	var target *res.AppError
	if !errors.As(e2, &target) || target.Code != res.ErrorCodeInternalServer {
		t.Error("errors.As 应能还原 *AppError")
	}
}

func TestNewAppErrorByCode(t *testing.T) {
	e := res.NewAppErrorByCode(res.ErrorCodeUserNotExist)
	if e.Code != res.ErrorCodeUserNotExist {
		t.Errorf("Code = %d", e.Code)
	}
	if e.Message != res.GetErrorMsg(res.ErrorCodeUserNotExist) {
		t.Errorf("Message = %q", e.Message)
	}
	if e.Err != nil {
		t.Error("NewAppErrorByCode 不应携带内部错误")
	}
}
