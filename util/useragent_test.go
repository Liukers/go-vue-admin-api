package util

import "testing"

func TestParseUserAgent(t *testing.T) {
	tests := []struct {
		name        string
		ua          string
		wantBrowser string
		wantOS      string
	}{
		{
			name:        "Chrome Linux",
			ua:          "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			wantBrowser: "Chrome",
			wantOS:      "Linux",
		},
		{
			name:        "Chromium Ubuntu",
			ua:          "Mozilla/5.0 (X11; Ubuntu; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chromium/131.0.0.0 Chrome/131.0.0.0 Safari/537.36",
			wantBrowser: "Chromium",
			wantOS:      "Ubuntu",
		},
		{
			name:        "Postman",
			ua:          "PostmanRuntime/7.36.0",
			wantBrowser: "Postman",
			wantOS:      "Unknown",
		},
		{
			name:        "curl",
			ua:          "curl/8.5.0",
			wantBrowser: "curl",
			wantOS:      "Unknown",
		},
		{
			name:        "Go HTTP Client",
			ua:          "Go-http-client/1.1",
			wantBrowser: "Go HTTP Client",
			wantOS:      "Unknown",
		},
		{
			name:        "Android WebView",
			ua:          "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/120.0.0.0 Mobile Safari/537.36 wv",
			wantBrowser: "WebView",
			wantOS:      "Android",
		},
		{
			name:        "iOS WKWebView",
			ua:          "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) WKWebView/1.0",
			wantBrowser: "WebView",
			wantOS:      "iOS (iPhone)",
		},
		{
			name:        "Headless Chrome",
			ua:          "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36",
			wantBrowser: "Headless Chrome",
			wantOS:      "Linux",
		},
		{
			name:        "Edge Windows",
			ua:          "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
			wantBrowser: "Microsoft Edge",
			wantOS:      "Windows 10/11",
		},
		{
			name:        "ChromeOS",
			ua:          "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			wantBrowser: "Chrome",
			wantOS:      "ChromeOS",
		},
		{
			name:        "macOS Safari",
			ua:          "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15",
			wantBrowser: "Safari",
			wantOS:      "macOS",
		},
		{
			name:        "空 UA",
			ua:          "",
			wantBrowser: "Unknown",
			wantOS:      "Unknown",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			browser, os := ParseUserAgent(tt.ua)
			if browser != tt.wantBrowser || os != tt.wantOS {
				t.Errorf("ParseUserAgent() = (%q, %q), 期望 (%q, %q)", browser, os, tt.wantBrowser, tt.wantOS)
			}
		})
	}
}
