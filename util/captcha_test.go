package util_test

import (
	"testing"

	"go-vue-admin/util"
)

func TestVerifyCaptchaBypass(t *testing.T) {
	// t.Setenv 自动在测试结束后恢复环境变量
	t.Setenv("GOVUEADMIN_TEST_CAPTCHA", "0000")

	if !util.VerifyCaptcha("any-id", "0000") {
		t.Error("旁路码应直接通过（不校验id/存储）")
	}
}

func TestVerifyCaptchaBypassDoesNotSkipNormalCheck(t *testing.T) {
	t.Setenv("GOVUEADMIN_TEST_CAPTCHA", "0000")

	// 非旁路码仍按存储校验：未生成的 id 应失败
	if util.VerifyCaptcha("not-exist-id", "1234") {
		t.Error("非旁路码且验证码不存在时应失败")
	}
}

func TestVerifyCaptchaBypassDisabledWithoutEnv(t *testing.T) {
	// 未设置环境变量时旁路码不生效（t.Setenv 会先清空该变量再恢复）
	t.Setenv("GOVUEADMIN_TEST_CAPTCHA", "")

	if util.VerifyCaptcha("any-id", "0000") {
		t.Error("未设置 GOVUEADMIN_TEST_CAPTCHA 时旁路码不应生效")
	}
}

func TestVerifyCaptchaNormalFlow(t *testing.T) {
	t.Setenv("GOVUEADMIN_TEST_CAPTCHA", "")

	// 正常流程：生成的验证码可通过，答错失败
	id, code, _ := util.GenerateCaptcha()
	if !util.VerifyCaptcha(id, code) {
		t.Error("正确答案应通过")
	}
	// 验证通过即删除，防止重放
	if util.VerifyCaptcha(id, code) {
		t.Error("同一验证码不应可重放")
	}

	id2, _, _ := util.GenerateCaptcha()
	if util.VerifyCaptcha(id2, "wrong0") {
		t.Error("错误答案应失败")
	}

	// 空 id/空 answer 恒失败（即使设置了旁路）
	t.Setenv("GOVUEADMIN_TEST_CAPTCHA", "0000")
	if util.VerifyCaptcha("", "0000") || util.VerifyCaptcha("id", "") {
		t.Error("空id/空answer应恒失败")
	}
}

func TestGenerateCaptchaConfigurableLength(t *testing.T) {
	// 注入配置读取（生产由 services 包 init 注入 system_config 缓存）
	old := util.ConfigGetter
	t.Cleanup(func() { util.ConfigGetter = old })

	util.ConfigGetter = func(key string) (string, bool) {
		if key == "sys.captcha.length" {
			return "6", true
		}
		return "", false
	}
	_, code, _ := util.GenerateCaptcha()
	if len(code) != 6 {
		t.Errorf("配置 length=6 时验证码位数 = %d, 期望 6", len(code))
	}

	// 配置缺失/非法 → 回退默认 4 位
	util.ConfigGetter = func(key string) (string, bool) { return "abc", true }
	_, code, _ = util.GenerateCaptcha()
	if len(code) != 4 {
		t.Errorf("非法配置应回退默认 4 位, 实际 %d", len(code))
	}

	// 未注入 ConfigGetter（util 独立使用场景）→ 默认 4 位
	util.ConfigGetter = nil
	_, code, _ = util.GenerateCaptcha()
	if len(code) != 4 {
		t.Errorf("未注入配置读取时应为默认 4 位, 实际 %d", len(code))
	}
}
