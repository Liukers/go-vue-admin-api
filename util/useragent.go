package util

import "strings"

// ParseUserAgent 解析 User-Agent 获取浏览器和操作系统信息。
func ParseUserAgent(userAgent string) (browser, os string) {
	if strings.TrimSpace(userAgent) == "" {
		return "Unknown", "Unknown"
	}
	return parseBrowser(userAgent), parseOS(userAgent)
}

func parseBrowser(userAgent string) string {
	ua := strings.ToLower(userAgent)

	if strings.Contains(ua, "headlesschrome") {
		return "Headless Chrome"
	}
	if strings.Contains(ua, "postman") {
		return "Postman"
	}
	if strings.Contains(ua, "curl/") {
		return "curl"
	}
	if strings.Contains(ua, "go-http-client") {
		return "Go HTTP Client"
	}
	if strings.Contains(ua, "okhttp") {
		return "OkHttp"
	}
	if strings.Contains(ua, "python-requests") {
		return "Python Requests"
	}
	if strings.Contains(ua, "insomnia") {
		return "Insomnia"
	}
	if strings.Contains(ua, "axios") {
		return "Axios"
	}
	if strings.Contains(ua, "micromessenger") {
		return "WeChat"
	}
	if strings.Contains(ua, "webview") || strings.Contains(ua, " wv") || strings.Contains(ua, "wkwebview") {
		return "WebView"
	}
	if strings.Contains(ua, "edg/") || strings.Contains(ua, "edge/") {
		return "Microsoft Edge"
	}
	if strings.Contains(ua, "chromium/") {
		return "Chromium"
	}
	if strings.Contains(ua, "chrome/") {
		return "Chrome"
	}
	if strings.Contains(ua, "firefox/") {
		return "Firefox"
	}
	if strings.Contains(ua, "safari/") && !strings.Contains(ua, "chrome/") && !strings.Contains(ua, "chromium/") && !strings.Contains(ua, "headlesschrome") {
		return "Safari"
	}
	if strings.Contains(ua, "opr/") || strings.Contains(ua, "opera/") {
		return "Opera"
	}
	if strings.Contains(ua, "trident/") || strings.Contains(ua, "msie ") {
		return "Internet Explorer"
	}
	if strings.Contains(ua, "mobile/") {
		return "Mobile Browser"
	}
	return "Unknown"
}

func parseOS(userAgent string) string {
	ua := strings.ToLower(userAgent)

	if strings.Contains(ua, "windows nt 10.0") {
		return "Windows 10/11"
	}
	if strings.Contains(ua, "windows nt 6.3") {
		return "Windows 8.1"
	}
	if strings.Contains(ua, "windows nt 6.2") {
		return "Windows 8"
	}
	if strings.Contains(ua, "windows nt 6.1") {
		return "Windows 7"
	}
	if strings.Contains(ua, "windows") {
		return "Windows"
	}
	if strings.Contains(ua, "iphone") {
		return "iOS (iPhone)"
	}
	if strings.Contains(ua, "ipad") {
		return "iOS (iPad)"
	}
	if strings.Contains(ua, "macintosh") || strings.Contains(ua, "mac os x") {
		return "macOS"
	}
	if strings.Contains(ua, "android") {
		return "Android"
	}
	if strings.Contains(ua, "cros") {
		return "ChromeOS"
	}
	if strings.Contains(ua, "ubuntu") {
		return "Ubuntu"
	}
	if strings.Contains(ua, "freebsd") {
		return "FreeBSD"
	}
	if strings.Contains(ua, "openbsd") {
		return "OpenBSD"
	}
	if strings.Contains(ua, "sunos") {
		return "Solaris"
	}
	if strings.Contains(ua, "linux") {
		return "Linux"
	}
	return "Unknown"
}

// GetIPLocation 根据 IP 获取地理位置（简化版）
func GetIPLocation(ip string) string {
	if ip == "127.0.0.1" || ip == "::1" || ip == "localhost" {
		return "本机地址"
	}

	if strings.HasPrefix(ip, "192.168.") ||
		strings.HasPrefix(ip, "10.") ||
		strings.HasPrefix(ip, "172.16.") ||
		strings.HasPrefix(ip, "172.17.") ||
		strings.HasPrefix(ip, "172.18.") ||
		strings.HasPrefix(ip, "172.19.") ||
		strings.HasPrefix(ip, "172.20.") ||
		strings.HasPrefix(ip, "172.21.") ||
		strings.HasPrefix(ip, "172.22.") ||
		strings.HasPrefix(ip, "172.23.") ||
		strings.HasPrefix(ip, "172.24.") ||
		strings.HasPrefix(ip, "172.25.") ||
		strings.HasPrefix(ip, "172.26.") ||
		strings.HasPrefix(ip, "172.27.") ||
		strings.HasPrefix(ip, "172.28.") ||
		strings.HasPrefix(ip, "172.29.") ||
		strings.HasPrefix(ip, "172.30.") ||
		strings.HasPrefix(ip, "172.31.") {
		return "局域网"
	}

	// 这里可以集成第三方 IP 地理位置服务
	// 如：ip2region、淘宝 IP 库、百度地图 API 等
	return "未知"
}
