package v1

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"go-vue-admin/models/res"

	"github.com/gin-gonic/gin"
)

func TestValidateUploadFile(t *testing.T) {
	maxBytes := int64(defaultUploadMaxSizeMB) * (1 << 20)
	allowed := parseAllowedExts(defaultUploadAllowedExts)

	tests := []struct {
		name     string
		filename string
		size     int64
		maxBytes int64
		wantErr  bool
	}{
		{"jpg", "a.jpg", 1024, maxBytes, false},
		{"jpeg", "a.jpeg", 1024, maxBytes, false},
		{"png", "a.png", 1024, maxBytes, false},
		{"webp", "a.webp", 1024, maxBytes, false},
		{"大写扩展名规范化", "A.PNG", 1024, maxBytes, false},
		{"gif不允许", "a.gif", 1024, maxBytes, true},
		{"svg不允许（XSS载体）", "a.svg", 1024, maxBytes, true},
		{"无扩展名", "noext", 1024, maxBytes, true},
		{"伪装双扩展名取最后一段", "evil.php.png", 1024, maxBytes, false},
		{"空文件", "a.png", 0, maxBytes, true},
		{"超过默认2MB", "a.png", maxBytes + 1, maxBytes, true},
		{"恰好2MB", "a.png", maxBytes, maxBytes, false},
		// 配置改小后行为变化：上限 1MB 拒绝 2MB 文件
		{"配置1MB上限拒绝2MB文件", "a.png", 2 << 20, 1 << 20, true},
		{"配置1MB上限放行1MB文件", "a.png", 1 << 20, 1 << 20, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ext, err := validateUploadFile(tt.filename, tt.size, tt.maxBytes, allowed)
			if tt.wantErr {
				if err == nil {
					t.Errorf("应拒绝, 实际通过(ext=%q)", ext)
				}
				var appErr *res.AppError
				if !errors.As(err, &appErr) {
					t.Errorf("err = %v, 期望 AppError", err)
				}
				return
			}
			if err != nil {
				t.Errorf("应通过, 实际拒绝: %v", err)
			}
		})
	}
}

func TestValidateUploadFileErrorMessage(t *testing.T) {
	allowed := parseAllowedExts(defaultUploadAllowedExts)

	// 类型错误提示应列出当前允许的扩展名
	_, err := validateUploadFile("a.gif", 1024, 2<<20, allowed)
	if err == nil || !strings.Contains(err.Error(), "jpg") || !strings.Contains(err.Error(), "webp") {
		t.Errorf("类型错误提示应列出允许类型: %v", err)
	}
	// 大小错误提示应带上配置的 MB 值
	_, err = validateUploadFile("a.png", 3<<20, 2<<20, allowed)
	if err == nil || !strings.Contains(err.Error(), "2MB") {
		t.Errorf("大小错误提示应带配置值: %v", err)
	}
	_, err = validateUploadFile("a.png", 6<<20, 5<<20, allowed)
	if err == nil || !strings.Contains(err.Error(), "5MB") {
		t.Errorf("改配置后提示应随之变化: %v", err)
	}
}

func TestParseAllowedExts(t *testing.T) {
	// 自定义白名单（配置改成 gif,bmp）
	custom := parseAllowedExts("gif, BMP ,,png")
	for _, e := range []string{".gif", ".bmp", ".png"} {
		if !custom[e] {
			t.Errorf("自定义白名单应含 %s", e)
		}
	}
	if custom[".jpg"] {
		t.Error("自定义白名单不应含未配置的 jpg")
	}
	// 空配置回退默认
	def := parseAllowedExts("")
	for _, e := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		if !def[e] {
			t.Errorf("空配置应回退默认白名单，缺 %s", e)
		}
	}
}

func TestParseAllowedExtsHardExcludesDangerous(t *testing.T) {
	// 双保险：配置里混入危险扩展名也不生效
	exts := parseAllowedExts("jpg,html,svg,js,php,png")
	for _, danger := range []string{".html", ".svg", ".js", ".php"} {
		if exts[danger] {
			t.Errorf("危险扩展名 %s 应被硬性排除", danger)
		}
	}
	for _, ok := range []string{".jpg", ".png"} {
		if !exts[ok] {
			t.Errorf("安全扩展名 %s 应保留", ok)
		}
	}
	// 全部危险 → 回退默认白名单
	exts = parseAllowedExts("html,svg")
	if !exts[".jpg"] || exts[".html"] {
		t.Errorf("全危险配置应回退默认白名单: %v", exts)
	}
}

func TestUploadRejectsOversizedBody(t *testing.T) {
	// H2：FormFile 解析前 MaxBytesReader 限制请求体（默认 2MB 上限 + 1MB 余量 = 3MB）
	setupLogClearDB(t, "") // 复用其 global.DB/Log 初始化（配置表空 → 默认值）

	// 构造超过 3MB 的 multipart body
	var buf strings.Builder
	boundary := "----e2eboundary"
	buf.WriteString("--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"big.png\"\r\nContent-Type: image/png\r\n\r\n")
	buf.WriteString(strings.Repeat("A", 4<<20))
	buf.WriteString("\r\n--" + boundary + "--\r\n")

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/system/upload", strings.NewReader(buf.String()))
	c.Request.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)

	a := &SystemUploadApi{}
	a.Upload(c)

	var resp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应解析失败: %v (%s)", err, w.Body.String())
	}
	if resp.Code == 200 {
		t.Error("超过请求体上限的上传应被拒绝")
	}
}

func TestSniffImageFormat(t *testing.T) {
	// 真实 PNG 头（1x1 像素最小 PNG）
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	}

	// 真 PNG + .png → 通过
	if err := sniffImageFormat(bytes.NewReader(pngBytes), ".png"); err != nil {
		t.Errorf("真PNG应通过: %v", err)
	}
	// 文本伪装 .png → 拒绝
	if err := sniffImageFormat(bytes.NewReader([]byte("<script>alert(1)</script>")), ".png"); err == nil {
		t.Error("文本伪装png应被拒")
	}
	// 真 PNG + .jpg 扩展名 → 格式不符拒绝
	if err := sniffImageFormat(bytes.NewReader(pngBytes), ".jpg"); err == nil {
		t.Error("PNG内容配jpg扩展名应被拒")
	}
	// webp 无解码支持：维持扩展名校验（任何内容都放行，由 nosniff 兜底）
	if err := sniffImageFormat(bytes.NewReader([]byte("whatever")), ".webp"); err != nil {
		t.Errorf("webp应维持扩展名校验: %v", err)
	}
}

func TestUploadFakeImageRejected(t *testing.T) {
	setupLogClearDB(t, "") // 复用 global.DB/Log 初始化

	// multipart 上传"伪 PNG"（文本内容 + .png 文件名）→ 内容嗅探拒绝
	var buf strings.Builder
	boundary := "----fakeimg"
	buf.WriteString("--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"evil.png\"\r\nContent-Type: image/png\r\n\r\n")
	buf.WriteString("<html><script>alert(1)</script></html>")
	buf.WriteString("\r\n--" + boundary + "--\r\n")

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/system/upload", strings.NewReader(buf.String()))
	c.Request.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)

	a := &SystemUploadApi{}
	a.Upload(c)

	var resp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应解析失败: %v", err)
	}
	if resp.Code == 200 {
		t.Error("伪造图片应被内容嗅探拒绝")
	}
}

func TestValidateUploadFileRejectsDangerousEvenIfWhitelisted(t *testing.T) {
	// 手工改库把危险扩展名混入白名单 → 消费侧 validateUploadFile 直接拒绝
	poisoned := map[string]bool{".svg": true, ".html": true, ".png": true}
	for _, name := range []string{"x.svg", "x.html"} {
		if _, err := validateUploadFile(name, 1024, 2<<20, poisoned); err == nil {
			t.Errorf("%s 即使混入白名单也应被拒", name)
		}
	}
	if _, err := validateUploadFile("ok.png", 1024, 2<<20, poisoned); err != nil {
		t.Errorf("安全扩展名不应受影响: %v", err)
	}
}
