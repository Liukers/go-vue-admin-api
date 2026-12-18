package middleware

import (
	"fmt"
	"go-vue-admin/conf"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	v1 "go-vue-admin/services/v1"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimiter 限流器
type RateLimiter struct {
	visitors map[string]*visitor
	mu       sync.RWMutex
}

// visitor 访问者信息
type visitor struct {
	limit     int           // 限制次数
	remaining int           // 剩余次数
	resetTime time.Time     // 重置时间
	window    time.Duration // 时间窗口
	lastSeen  time.Time     // 最后访问时间（用于清理）
}

// NewRateLimiter 创建限流器
func NewRateLimiter() *RateLimiter {
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
	}
	go rl.cleanup()
	return rl
}

// Allow 检查是否允许访问
func (rl *RateLimiter) Allow(key string, limit int, window time.Duration) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	v, exists := rl.visitors[key]

	if !exists || now.After(v.resetTime) {
		rl.visitors[key] = &visitor{
			limit:     limit,
			remaining: limit - 1,
			resetTime: now.Add(window),
			window:    window,
			lastSeen:  now,
		}
		return true
	}

	v.lastSeen = now

	if v.remaining > 0 {
		v.remaining--
		return true
	}

	return false
}

// GetRemaining 获取剩余次数
func (rl *RateLimiter) GetRemaining(key string) int {
	rl.mu.RLock()
	defer rl.mu.RUnlock()

	if v, exists := rl.visitors[key]; exists {
		return v.remaining
	}
	return 0
}

// cleanup 定期清理过期的访问者（防止内存泄漏）
func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		now := time.Now()
		for key, v := range rl.visitors {
			// 清理已过期且超过10分钟未访问的条目
			if now.After(v.resetTime) && now.Sub(v.lastSeen) > 10*time.Minute {
				delete(rl.visitors, key)
			}
		}
		rl.mu.Unlock()
	}
}

var (
	loginLimiter = NewRateLimiter()
	apiLimiter   = NewRateLimiter()
)

// getRealIP 获取真实IP（防止X-Forwarded-For伪造）
func getRealIP(c *gin.Context) string {
	ip := c.Request.RemoteAddr
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}

	// 采纳转发头需同时满足两个条件，缺一不可：
	// 1. 配置 system.trust-proxy: true（显式声明部署在反向代理之后）
	// 2. 直连对端（RemoteAddr）本身是可信代理（环回/私网/链路本地网段）——
	//    公网直连客户端自带的 XFF 是伪造的，采纳它可以让攻击者每次请求
	//    换一个"IP"绕过登录限流
	if conf.GetConfig().System.TrustProxy && isTrustedProxyAddr(ip) {
		xff := c.Request.Header.Get("X-Forwarded-For")
		if xff != "" {
			// 从右往左遍历 XFF：$proxy_add_x_forwarded_for 会把真实对端 IP
			// 追加到链尾，左侧都是客户端可伪造的部分。跳过可信代理，
			// 第一个非可信 IP 才是可信代理亲眼看到的客户端 IP（Gin 标准语义）
			ips := strings.Split(xff, ",")
			for i := len(ips) - 1; i >= 0; i-- {
				trimmed := strings.TrimSpace(ips[i])
				parsed := net.ParseIP(trimmed)
				if parsed == nil {
					continue
				}
				if !isTrustedProxyAddr(trimmed) {
					return trimmed
				}
			}
		}
		// XFF 缺省时回退 X-Real-IP（nginx 单跳反代常见配置）
		if xff == "" {
			xri := strings.TrimSpace(c.Request.Header.Get("X-Real-Ip"))
			if xri != "" && net.ParseIP(xri) != nil && !isTrustedProxyAddr(xri) {
				return xri
			}
		}
	}

	return ip
}

// isTrustedProxyAddr 判断直连对端是否为可信代理（环回/私网/链路本地网段）。
// 反向代理（nginx/traefik/compose 内网）与后端同机或同内网，RemoteAddr
// 必落在这些网段；公网直连客户端不在此列
func isTrustedProxyAddr(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// CaptchaRateLimit 验证码限流中间件
// 阈值读参数配置 sys.rateLimit.captcha（请求时取值，改配置即时生效，无需重建限流器），
// 防止刷量挤占验证码存储并消耗图片生成资源
func CaptchaRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := getRealIP(c)
		key := fmt.Sprintf("captcha:%s", ip)

		limit := (&v1.SystemConfigService{}).GetIntConfigClamped(constants.ConfigKeyRateLimitCaptcha, 20,
			constants.BuiltinConfigValueRules[constants.ConfigKeyRateLimitCaptcha].Min,
			constants.BuiltinConfigValueRules[constants.ConfigKeyRateLimitCaptcha].Max)
		if !loginLimiter.Allow(key, limit, time.Minute) {
			res.FailWithMessage(c, res.ErrorCodeTooManyRequests, "验证码获取过于频繁，请稍后再试")
			c.Abort()
			return
		}

		c.Next()
	}
}

// LoginRateLimit 登录限流中间件
// 阈值读参数配置 sys.rateLimit.login（请求时取值），登录与刷新接口共享该窗口
func LoginRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := getRealIP(c)
		key := fmt.Sprintf("login:%s", ip)

		limit := (&v1.SystemConfigService{}).GetIntConfigClamped(constants.ConfigKeyRateLimitLogin, 5,
			constants.BuiltinConfigValueRules[constants.ConfigKeyRateLimitLogin].Min,
			constants.BuiltinConfigValueRules[constants.ConfigKeyRateLimitLogin].Max)
		if !loginLimiter.Allow(key, limit, time.Minute) {
			res.FailWithMessage(c, res.ErrorCodeTooManyRequests, "登录尝试次数过多，请稍后再试")
			c.Abort()
			return
		}

		c.Next()
	}
}

// APIRateLimit API限流中间件
// 限制每个用户每分钟最多100次请求
func APIRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		userId, exists := c.Get("userId")
		if !exists {
			c.Next()
			return
		}

		uid, ok := userId.(uint)
		if !ok {
			c.Next()
			return
		}

		key := fmt.Sprintf("api:%d", uid)

		if !apiLimiter.Allow(key, 100, time.Minute) {
			res.FailWithMessage(c, res.ErrorCodeTooManyRequests, "请求过于频繁，请稍后再试")
			c.Abort()
			return
		}

		c.Next()
	}
}
