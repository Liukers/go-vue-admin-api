package v1

import (
	"fmt"
	"go-vue-admin/global"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	"go-vue-admin/util"
	"image"
	_ "image/jpeg" // 注册 jpeg 解码（内容嗅探用）
	_ "image/png"  // 注册 png 解码（内容嗅探用）
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// SystemUploadApi 文件上传接口
type SystemUploadApi struct{}

const (
	// uploadRoot 上传文件存储根目录（相对服务启动目录）
	uploadRoot = "./uploads"
	// 默认上限/白名单（实际值读参数配置 sys.upload.maxSizeMB / sys.upload.allowedExts）
	defaultUploadMaxSizeMB   = 2
	defaultUploadAllowedExts = "jpg,jpeg,png,webp"
)

// parseAllowedExts 解析逗号分隔的扩展名白名单为集合（小写、含点）；
// 配置为空/解析后为空时回退默认白名单；
// 危险扩展名（html/svg/js/php 等，见 constants.DangerousUploadExts）硬性排除——
// 双保险：即使配置里混入也不生效
func parseAllowedExts(value string) map[string]bool {
	exts := make(map[string]bool)
	for _, e := range strings.Split(value, ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		if constants.DangerousUploadExts[strings.TrimPrefix(e, ".")] {
			global.Log.Warnf("上传白名单配置含危险扩展名 %s，已硬性排除", e)
			continue
		}
		exts[e] = true
	}
	if len(exts) == 0 {
		return parseAllowedExts(defaultUploadAllowedExts)
	}
	return exts
}

// imageFormatByExt 扩展名与真实图片格式的对应（内容嗅探用）。
// png/jpeg 走标准库解码；webp 无标准库支持且未引入 x/image 依赖，
// 维持扩展名校验（风险说明：伪造 webp 扩展名的非图片文件会被静态服务
// 以图片 Content-Type 返回，但 nosniff 头阻止浏览器当作 HTML/JS 执行）
var imageFormatByExt = map[string]string{
	".png":  "png",
	".jpg":  "jpeg",
	".jpeg": "jpeg",
}

// sniffImageFormat 读取文件头嗅探真实图片格式（png/jpeg），
// 非图片或格式与扩展名不符时拒绝——防止把脚本/HTML 改名成 .png 上传
func sniffImageFormat(src io.ReadSeeker, ext string) error {
	wantFormat, ok := imageFormatByExt[ext]
	if !ok {
		return nil // webp 等无解码支持的格式：维持扩展名校验
	}
	cfg, format, err := image.DecodeConfig(src)
	if _, seekErr := src.Seek(0, io.SeekStart); seekErr != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "读取上传文件失败", seekErr)
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return res.NewAppError(res.ErrorCodeParamInvalid, "文件内容不是有效的图片")
	}
	if format != wantFormat {
		return res.NewAppError(res.ErrorCodeParamInvalid,
			fmt.Sprintf("文件真实格式(%s)与扩展名(%s)不符", format, ext))
	}
	return nil
}

// validateUploadFile 校验上传文件类型与大小，返回规范化扩展名（小写、含点）
// 上限与白名单由调用方从参数配置读入（纯函数便于测试）
func validateUploadFile(filename string, size, maxBytes int64, allowedExts map[string]bool) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	// 双保险第一关：危险扩展名在应用层直接拒绝（即使手工改库把它混入
	// 配置白名单也不生效，与 config_rules.go 注释承诺的消费侧拦截一致）
	if constants.DangerousUploadExts[strings.TrimPrefix(ext, ".")] {
		return "", res.NewAppError(res.ErrorCodeParamInvalid, fmt.Sprintf("不允许上传 %s 类型文件", ext))
	}
	if !allowedExts[ext] {
		// 错误提示列出当前允许的扩展名，便于前端/用户修正
		allowed := make([]string, 0, len(allowedExts))
		for e := range allowedExts {
			allowed = append(allowed, strings.TrimPrefix(e, "."))
		}
		sort.Strings(allowed)
		return "", res.NewAppError(res.ErrorCodeParamInvalid,
			fmt.Sprintf("仅支持 %s 格式图片", strings.Join(allowed, "/")))
	}
	if size <= 0 {
		return "", res.NewAppError(res.ErrorCodeParamInvalid, "文件内容为空")
	}
	if size > maxBytes {
		return "", res.NewAppError(res.ErrorCodeParamInvalid,
			fmt.Sprintf("文件大小不能超过 %dMB", maxBytes/(1<<20)))
	}
	return ext, nil
}

// Upload
// @Tags 系统管理-上传
// @Summary 上传文件
// @Description 上传单个图片文件（jpg/jpeg/png/webp，最大2MB），返回可访问的 URL；文件名使用 UUID 不可枚举
// @Accept multipart/form-data
// @Produce json
// @Security BearerAuth
// @Param file formData file true "图片文件"
// @Success 200 {object} res.Response{data=map[string]string} "上传成功，data.url 为访问路径"
// @Failure 400 {object} res.Response "文件类型不允许/大小超限"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/upload [post]
func (a *SystemUploadApi) Upload(c *gin.Context) {
	// 上限与白名单读参数配置（改配置即时生效），非法值由读取方回退默认
	maxMB := systemConfigService.GetIntConfigClamped(constants.ConfigKeyUploadMaxSizeMB,
		defaultUploadMaxSizeMB,
		constants.BuiltinConfigValueRules[constants.ConfigKeyUploadMaxSizeMB].Min,
		constants.BuiltinConfigValueRules[constants.ConfigKeyUploadMaxSizeMB].Max)
	maxBytes := int64(maxMB) * (1 << 20)

	// 解析 multipart 前先限制请求体大小（上限+1MB 余量覆盖 multipart 边界开销），
	// 防止超大 body 在 FormFile 解析阶段耗尽内存/磁盘
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+(1<<20))

	file, err := c.FormFile("file")
	if err != nil {
		res.FailWithMessage(c, res.ErrorCodeParamInvalid, "缺少上传文件或文件超出大小限制（字段名 file）")
		return
	}

	allowedExts := parseAllowedExts(systemConfigService.GetStringConfig(constants.ConfigKeyUploadAllowedExts, defaultUploadAllowedExts))

	ext, err := validateUploadFile(file.Filename, file.Size, maxBytes, allowedExts)
	if err != nil {
		res.Error(c, err)
		return
	}

	// 打开源文件并做内容嗅探（在写盘前拦截伪造图片）
	src, err := file.Open()
	if err != nil {
		res.Error(c, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "读取上传文件失败", err))
		return
	}
	defer src.Close()
	if err := sniffImageFormat(src, ext); err != nil {
		res.Error(c, err)
		return
	}

	// 按月份分目录存储，文件名用 UUID（不可枚举，公开访问无需鉴权）
	subDir := time.Now().Format("200601")
	dir := filepath.Join(uploadRoot, subDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		res.Error(c, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "创建上传目录失败", err))
		return
	}

	filename := util.GenerateUUID() + ext
	dst := filepath.Join(dir, filename)

	out, err := os.Create(dst)
	if err != nil {
		res.Error(c, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "保存文件失败", err))
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		// 写入失败清理半截文件，避免残留不可用的损坏文件
		out.Close()
		os.Remove(dst)
		res.Error(c, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "写入文件失败", err))
		return
	}

	res.Success(c, map[string]string{
		"url": fmt.Sprintf("/uploads/%s/%s", subDir, filename),
	})
}
