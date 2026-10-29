package core

import (
	"testing"

	"github.com/go-playground/validator/v10"
)

// newTestValidator 创建挂接了本项目自定义规则的独立校验器实例
func newTestValidator(t *testing.T) *validator.Validate {
	t.Helper()
	v := validator.New()
	if err := v.RegisterValidation("phone", validatePhone); err != nil {
		t.Fatalf("注册phone校验器失败: %v", err)
	}
	if err := v.RegisterValidation("password", validatePassword); err != nil {
		t.Fatalf("注册password校验器失败: %v", err)
	}
	if err := v.RegisterValidation("status", validateStatus); err != nil {
		t.Fatalf("注册status校验器失败: %v", err)
	}
	return v
}

func TestValidatePhone(t *testing.T) {
	v := newTestValidator(t)
	tests := []struct {
		name  string
		phone string
		want  bool
	}{
		{"合法手机号-13x", "13800138000", true},
		{"合法手机号-19x", "19912345678", true},
		{"空字符串允许", "", true},
		{"以12开头不合法", "12800138000", false},
		{"以2开头不合法", "23800138000", false},
		{"位数不足", "1380013800", false},
		{"位数过多", "138001380000", false},
		{"含字母", "1380013800a", false},
		{"含横线", "138-0013-8000", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := struct {
				Phone string `validate:"phone"`
			}{Phone: tt.phone}
			err := v.Struct(s)
			if tt.want && err != nil {
				t.Errorf("phone=%q 期望通过, 实际: %v", tt.phone, err)
			}
			if !tt.want && err == nil {
				t.Errorf("phone=%q 期望被拒", tt.phone)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	v := newTestValidator(t)
	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{"字母+数字", "abc12345", true},
		{"字母+符号", "abcdef!@", true},
		{"数字+符号", "123456!@", true},
		{"大小写+数字", "Abc12345", true},
		{"空字符串允许", "", true},
		{"纯数字只有一种类型", "12345678", false},
		{"纯字母只有一种类型", "abcdefgh", false},
		{"纯符号只有一种类型", "!@#$%^&*", false},
		{"长度不足8位", "ab12345", false},
		{"长度超过18位", "abc12345abc123456789", false},
		// RE2 不支持 \u 转义，中文用 \p{Han}：含中文必须被拒
		{"含中文", "abc12345中", false},
		{"纯中文长度足够", "中文字符串密码长", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := struct {
				Password string `validate:"password"`
			}{Password: tt.password}
			err := v.Struct(s)
			if tt.want && err != nil {
				t.Errorf("password=%q 期望通过, 实际: %v", tt.password, err)
			}
			if !tt.want && err == nil {
				t.Errorf("password=%q 期望被拒", tt.password)
			}
		})
	}
}

func TestValidateStatus(t *testing.T) {
	v := newTestValidator(t)
	tests := []struct {
		name   string
		status int
		want   bool
	}{
		{"启用", 1, true},
		{"禁用", 2, true},
		{"0不合法", 0, false},
		{"3不合法", 3, false},
		{"负数不合法", -1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := struct {
				Status int `validate:"status"`
			}{Status: tt.status}
			err := v.Struct(s)
			if tt.want && err != nil {
				t.Errorf("status=%d 期望通过, 实际: %v", tt.status, err)
			}
			if !tt.want && err == nil {
				t.Errorf("status=%d 期望被拒", tt.status)
			}
		})
	}
}
