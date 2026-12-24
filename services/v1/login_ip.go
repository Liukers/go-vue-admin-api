package v1

import (
	"fmt"
	"net/netip"
	"strings"

	"go-vue-admin/global"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
)

const maxLoginIPRules = 64

func splitLoginIPRules(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	rules := make([]string, 0, len(parts))
	for _, part := range parts {
		if rule := strings.TrimSpace(part); rule != "" {
			rules = append(rules, rule)
		}
	}
	return rules
}

func validateLoginIPRuleValue(value string) error {
	rules := splitLoginIPRules(value)
	if len(rules) > maxLoginIPRules {
		return res.NewAppError(res.ErrorCodeParamInvalid, fmt.Sprintf("IP 规则最多 %d 条", maxLoginIPRules))
	}
	for _, rule := range rules {
		if err := validateLoginIPRule(rule); err != nil {
			return res.NewAppError(res.ErrorCodeParamInvalid, fmt.Sprintf("IP 或 CIDR %q 不合法", rule))
		}
	}
	return nil
}

func validateLoginIPRule(rule string) error {
	if strings.Contains(rule, "/") {
		_, err := netip.ParsePrefix(rule)
		return err
	}
	_, err := netip.ParseAddr(rule)
	return err
}

func matchLoginIPRule(addr netip.Addr, rule string) bool {
	if strings.Contains(rule, "/") {
		prefix, err := netip.ParsePrefix(rule)
		return err == nil && prefix.Contains(addr)
	}
	target, err := netip.ParseAddr(rule)
	return err == nil && addr == target
}

func isLoginIPAllowed(clientIP, whitelist, blacklist string) (bool, error) {
	addr, err := netip.ParseAddr(clientIP)
	if err != nil {
		return false, fmt.Errorf("客户端 IP 不合法: %w", err)
	}
	whiteRules := splitLoginIPRules(whitelist)
	blackRules := splitLoginIPRules(blacklist)
	if len(whiteRules) > maxLoginIPRules || len(blackRules) > maxLoginIPRules {
		return false, fmt.Errorf("IP 规则超过 %d 条", maxLoginIPRules)
	}
	for _, rule := range append(append([]string{}, whiteRules...), blackRules...) {
		if err := validateLoginIPRule(rule); err != nil {
			return false, fmt.Errorf("非法 IP 规则 %q: %w", rule, err)
		}
	}

	for _, rule := range blackRules {
		if matchLoginIPRule(addr, rule) {
			return false, nil
		}
	}
	if len(whiteRules) == 0 {
		return true, nil
	}
	for _, rule := range whiteRules {
		if matchLoginIPRule(addr, rule) {
			return true, nil
		}
	}
	return false, nil
}

// CheckLoginIP 在查询用户之前校验登录 IP，黑名单优先于白名单。
func (s *SystemUserService) CheckLoginIP(clientIP string) error {
	cfg := &SystemConfigService{}
	allowed, err := isLoginIPAllowed(clientIP,
		cfg.GetStringConfig(constants.ConfigKeyLoginIPWhitelist, ""),
		cfg.GetStringConfig(constants.ConfigKeyLoginIPBlacklist, ""))
	if err != nil {
		global.Log.Errorf("登录 IP 规则校验失败: %v", err)
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "登录 IP 规则配置异常", err)
	}
	if !allowed {
		return res.NewAppError(res.ErrorCodeForbidden, "当前 IP 地址不允许登录")
	}
	return nil
}
