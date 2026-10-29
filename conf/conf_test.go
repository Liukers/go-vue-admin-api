package conf_test

import (
	"testing"
	"time"

	"go-vue-admin/conf"
)

func TestAccessTokenTTL(t *testing.T) {
	tests := []struct {
		name string
		jwt  conf.JWT
		want time.Duration
	}{
		{"默认2小时", conf.JWT{}, 2 * time.Hour},
		{"access配置优先", conf.JWT{AccessTokenExpiresTime: 4, ExpiresTime: 8}, 4 * time.Hour},
		{"回退到旧配置ExpiresTime", conf.JWT{ExpiresTime: 8}, 8 * time.Hour},
		{"access为0时回退", conf.JWT{AccessTokenExpiresTime: 0, ExpiresTime: 1}, 1 * time.Hour},
		{"负值视为未配置", conf.JWT{AccessTokenExpiresTime: -1, ExpiresTime: 6}, 6 * time.Hour},
		{"小数小时（0.02h=72秒，测试用）", conf.JWT{ExpiresTime: 0.02}, 72 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.jwt.AccessTokenTTL(); got != tt.want {
				t.Errorf("AccessTokenTTL() = %v, 期望 %v", got, tt.want)
			}
		})
	}
}

func TestRefreshTokenTTL(t *testing.T) {
	tests := []struct {
		name string
		jwt  conf.JWT
		want time.Duration
	}{
		{"默认7天", conf.JWT{}, 7 * 24 * time.Hour},
		{"配置值", conf.JWT{RefreshTokenExpiresTime: 72}, 72 * time.Hour},
		{"小数小时（0.5h=30分钟）", conf.JWT{RefreshTokenExpiresTime: 0.5}, 30 * time.Minute},
		// refresh 不回退 ExpiresTime（那是 access 的兼容配置）
		{"ExpiresTime不影响refresh", conf.JWT{ExpiresTime: 8}, 7 * 24 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.jwt.RefreshTokenTTL(); got != tt.want {
				t.Errorf("RefreshTokenTTL() = %v, 期望 %v", got, tt.want)
			}
		})
	}
}

func TestMysqlDsn(t *testing.T) {
	m := conf.Mysql{
		Username: "root",
		Password: "p@ss/word?&",
		Path:     "127.0.0.1",
		Port:     "3306",
		DbName:   "go-vue-admin",
		Config:   "charset=utf8mb4&parseTime=True",
	}
	got := m.Dsn()
	want := "root:p@ss/word?&@tcp(127.0.0.1:3306)/go-vue-admin?charset=utf8mb4&parseTime=True"
	if got != want {
		t.Errorf("Dsn() = %q, 期望 %q（用户名密码不做URL转义）", got, want)
	}
}
