package middleware

import "testing"

func TestIsValidOrigin(t *testing.T) {
	tests := []struct {
		name    string
		origin  string
		pattern string
		want    string
	}{
		{"精确匹配", "http://localhost:8848", "http://localhost:8848", "http://localhost:8848"},
		{"精确匹配带端口", "https://a.com:8443", "https://a.com:8443", "https://a.com:8443"},
		{"协议不同不匹配", "https://localhost:8848", "http://localhost:8848", ""},
		{"泛域名匹配子域", "https://app.example.com", "*.example.com", "https://app.example.com"},
		{"泛域名匹配多级子域", "https://a.b.example.com", "*.example.com", "https://a.b.example.com"},
		{"泛域名不匹配主域", "https://example.com", "*.example.com", ""},
		{"泛域名不匹配他域", "https://app.evil.com", "*.example.com", ""},
		{"泛域名不匹配后缀拼接域名", "https://notexample.com", "*.example.com", ""},
		{"泛域名不匹配非默认端口", "https://app.example.com:8443", "*.example.com", ""},
		{"带协议的泛域名模式无效", "https://app.example.com", "https://*.example.com", ""},
		{"空origin", "", "*.example.com", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidOrigin(tt.origin, tt.pattern); got != tt.want {
				t.Errorf("isValidOrigin(%q, %q) = %q, 期望 %q", tt.origin, tt.pattern, got, tt.want)
			}
		})
	}
}
