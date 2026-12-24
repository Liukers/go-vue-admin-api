package v1

import (
	"strings"
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
)

func TestLoginIPPolicy(t *testing.T) {
	tests := []struct {
		name      string
		clientIP  string
		whitelist string
		blacklist string
		want      bool
		wantErr   bool
	}{
		{name: "空名单默认允许", clientIP: "127.0.0.1", want: true},
		{name: "精确白名单命中", clientIP: "127.0.0.1", whitelist: "10.0.0.1,127.0.0.1", want: true},
		{name: "白名单未命中", clientIP: "127.0.0.1", whitelist: "10.0.0.1", want: false},
		{name: "IPv4 CIDR", clientIP: "192.168.1.20", whitelist: "192.168.1.0/24", want: true},
		{name: "IPv6 CIDR", clientIP: "2001:db8::2", whitelist: "2001:db8::/32", want: true},
		{name: "黑名单精确命中", clientIP: "127.0.0.1", blacklist: "127.0.0.1", want: false},
		{name: "黑名单优先", clientIP: "127.0.0.1", whitelist: "127.0.0.1", blacklist: "127.0.0.1", want: false},
		{name: "黑名单 CIDR", clientIP: "192.168.1.20", blacklist: "192.168.1.0/24", want: false},
		{name: "换行分隔", clientIP: "::1", whitelist: "10.0.0.1\n::1", want: true},
		{name: "本机 IPv6 与 IPv4 CIDR 混合", clientIP: "::1", whitelist: "127.0.0.0/8\n::1", want: true},
		{name: "非法客户端 IP", clientIP: "bad-ip", wantErr: true},
		{name: "非法规则", clientIP: "127.0.0.1", whitelist: "192.168.1.999", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := isLoginIPAllowed(tt.clientIP, tt.whitelist, tt.blacklist)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr=%v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("allowed = %v, 期望 %v", got, tt.want)
			}
		})
	}
}

func TestLoginIPConfigValidationAndService(t *testing.T) {
	setupConfigDB(t)
	if err := EnsureBuiltinConfigs(global.DB); err != nil {
		t.Fatalf("初始化内置配置失败: %v", err)
	}
	cfg := &SystemConfigService{}
	userSvc := &SystemUserService{}

	for _, key := range []string{constants.ConfigKeyLoginIPWhitelist, constants.ConfigKeyLoginIPBlacklist} {
		value, found := cfg.GetConfigValue(key)
		if !found || value != "" {
			t.Errorf("%s 默认值 = %q(found=%v), 期望空", key, value, found)
		}
		if err := cfg.UpdateConfigValueByKey(key, "192.168.1.999"); err == nil {
			t.Errorf("%s 非法 IP 应拒绝写入", key)
		}
	}

	if err := cfg.UpdateConfigValueByKey(constants.ConfigKeyLoginIPWhitelist, "127.0.0.0/8\n::1"); err != nil {
		t.Fatalf("写入白名单失败: %v", err)
	}
	if err := userSvc.CheckLoginIP("127.0.0.1"); err != nil {
		t.Errorf("白名单 CIDR 应允许: %v", err)
	}
	if err := cfg.UpdateConfigValueByKey(constants.ConfigKeyLoginIPWhitelist, "10.0.0.1"); err != nil {
		t.Fatalf("更新白名单失败: %v", err)
	}
	assertAppErrCode(t, userSvc.CheckLoginIP("127.0.0.1"), res.ErrorCodeForbidden)
	if err := cfg.UpdateConfigValueByKey(constants.ConfigKeyLoginIPWhitelist, "127.0.0.1"); err != nil {
		t.Fatalf("恢复白名单失败: %v", err)
	}
	if err := cfg.UpdateConfigValueByKey(constants.ConfigKeyLoginIPBlacklist, "127.0.0.1"); err != nil {
		t.Fatalf("写入黑名单失败: %v", err)
	}
	assertAppErrCode(t, userSvc.CheckLoginIP("127.0.0.1"), res.ErrorCodeForbidden)
}

func TestLoginIPRuleCountLimit(t *testing.T) {
	rules := strings.Repeat("127.0.0.1,", maxLoginIPRules) + "127.0.0.1"
	if err := validateLoginIPRuleValue(rules); err == nil {
		t.Fatal("超过数量上限的 IP 规则应被拒绝")
	}
}
