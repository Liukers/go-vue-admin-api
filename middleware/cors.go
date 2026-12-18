package middleware

import (
	"go-vue-admin/conf"
	"go-vue-admin/global"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

// Cors 跨域中间件（默认使用白名单模式，禁止反射任意Origin）
func Cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		origin := c.Request.Header.Get("Origin")

		// 非浏览器请求（curl、后端直连、直接打开Swagger页面）不携带 Origin。
		// CORS 只约束浏览器行为，此类请求不应被跨域规则拦截
		if origin == "" {
			if method == "OPTIONS" {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			c.Next()
			return
		}

		cfg := conf.GetConfig().Cors
		var isAllowed bool

		// 默认允许的跨域头/方法，可通过白名单配置覆盖
		allowMethods := "POST, GET, OPTIONS, PUT, DELETE, UPDATE, PATCH"
		allowHeaders := "Origin, X-Requested-With, Content-Type, Accept, Authorization, X-Token, X-Refresh-Token"
		exposeHeaders := "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type, Authorization, X-Refresh-Token"

		// 严格白名单模式下如果同时开启 allow-all，会绕过白名单校验，属于危险配置
		if cfg.Mode == "strict-whitelist" && cfg.AllowAll {
			global.Log.Warn("CORS 配置冲突：strict-whitelist 与 allow-all 同时开启，allow-all 已生效；生产环境请将 allow-all 设为 false")
		}

		if cfg.AllowAll {
			// 如果明确配置了允许所有，使用通配符（但不允许携带凭证）
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Access-Control-Allow-Credentials", "false")
			isAllowed = true
		} else if len(cfg.Whitelist) > 0 {
			for i := range cfg.Whitelist {
				whitelist := &cfg.Whitelist[i]
				if isValidOrigin(origin, whitelist.AllowOrigin) != "" {
					c.Header("Access-Control-Allow-Origin", whitelist.AllowOrigin)
					if whitelist.AllowCredentials {
						c.Header("Access-Control-Allow-Credentials", "true")
					}
					// 白名单条目中的 AllowMethods/AllowHeaders/ExposeHeaders 非空时覆盖默认值
					if whitelist.AllowMethods != "" {
						allowMethods = whitelist.AllowMethods
					}
					if whitelist.AllowHeaders != "" {
						allowHeaders = whitelist.AllowHeaders
					}
					if whitelist.ExposeHeaders != "" {
						exposeHeaders = whitelist.ExposeHeaders
					}
					isAllowed = true
					break
				}
			}
		}

		if !isAllowed && cfg.Mode == "strict-whitelist" && method != "OPTIONS" {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}

		// 未匹配白名单且非严格模式时放行，但不允许携带凭证
		if !isAllowed {
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Access-Control-Allow-Credentials", "false")
		}

		c.Header("Access-Control-Allow-Methods", allowMethods)
		c.Header("Access-Control-Allow-Headers", allowHeaders)
		c.Header("Access-Control-Expose-Headers", exposeHeaders)
		c.Header("Access-Control-Max-Age", "86400")

		if method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// isValidOrigin 验证Origin是否匹配白名单，支持两种模式：
//  1. 精确匹配：pattern 为完整 Origin（含协议与端口），如 "http://localhost:8848"、
//     "https://a.com:8443"，与请求的 Origin 字符串全等
//  2. 泛域名后缀匹配：pattern 为 "*.example.com"（注意：不含协议头，
//     "https://*.example.com" 不是合法模式），匹配任意子域的任意协议来源；
//     仅比较 Host 后缀——主域本身（example.com）不匹配、
//     非默认端口（app.example.com:8443）也不匹配（Host 含端口导致后缀比对失败）
//
// 返回匹配到的 Origin（用于回写 Allow-Origin），不匹配返回空串
func isValidOrigin(origin, pattern string) string {
	if origin == "" {
		return ""
	}

	if origin == pattern {
		return origin
	}

	originURL, err := url.Parse(origin)
	if err != nil {
		return ""
	}

	if len(pattern) > 2 && pattern[0] == '*' && pattern[1] == '.' {
		suffix := pattern[1:] // .example.com
		if len(originURL.Host) >= len(suffix) &&
			originURL.Host[len(originURL.Host)-len(suffix):] == suffix {
			return origin
		}
	}

	return ""
}
