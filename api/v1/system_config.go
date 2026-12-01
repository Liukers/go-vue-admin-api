package v1

import (
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	"go-vue-admin/util"
	"strings"

	"github.com/gin-gonic/gin"
)

// SystemConfigApi 参数配置接口
type SystemConfigApi struct{}

// GetConfigList
// @Tags 系统管理-参数配置
// @Summary 获取参数配置列表
// @Description 分页查询参数配置，keyword 模糊匹配配置键/名称
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param keyword query string false "关键词（配置键/名称）"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemConfig}} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/configs [get]
func (a *SystemConfigApi) GetConfigList(c *gin.Context) {
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))

	const maxPageSize = 100
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if page < 1 {
		page = 1
	}

	configs, total, err := systemConfigService.ListConfigs(page, pageSize, c.Query("keyword"))
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, configs, total, page, pageSize)
}

// CreateConfig
// @Tags 系统管理-参数配置
// @Summary 新增参数配置
// @Description 新增键值对配置（键由字母、数字、点号分段组成，唯一）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemConfigReq true "配置数据"
// @Success 200 {object} res.Response "创建成功"
// @Failure 400 {object} res.Response "请求参数错误/键已存在"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/configs [post]
func (a *SystemConfigApi) CreateConfig(c *gin.Context) {
	var req models.SystemConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}
	if req.ConfigKey == "" {
		res.FailWithMessage(c, res.ErrorCodeParamInvalid, "配置键不能为空")
		return
	}

	if err := systemConfigService.CreateConfig(&req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// UpdateConfig
// @Tags 系统管理-参数配置
// @Summary 更新参数配置
// @Description 更新配置值/名称/备注；内置键不允许修改键名
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "配置ID"
// @Param data body models.SystemConfigReq true "配置数据"
// @Success 200 {object} res.Response "更新成功"
// @Failure 400 {object} res.Response "请求参数错误/内置键改键名"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "配置不存在"
// @Router /api/v1/system/configs/{id} [put]
func (a *SystemConfigApi) UpdateConfig(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	var req models.SystemConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemConfigService.UpdateConfig(id, &req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// DeleteConfig
// @Tags 系统管理-参数配置
// @Summary 删除参数配置
// @Description 删除指定配置（内置配置不允许删除）
// @Produce json
// @Security BearerAuth
// @Param id path int true "配置ID"
// @Success 200 {object} res.Response "删除成功"
// @Failure 400 {object} res.Response "内置配置不允许删除"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "配置不存在"
// @Router /api/v1/system/configs/{id} [delete]
func (a *SystemConfigApi) DeleteConfig(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := systemConfigService.DeleteConfig(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// runtimeConfigKeyPrefix 运行时读取端点允许的键前缀：
// 这两个端点面向全体认证用户（baseRolePolicies），限定 sys. 前缀防止未来
// 有人把 secret 类配置存进 system_config 后被任意登录用户读走
const runtimeConfigKeyPrefix = "sys."

// GetConfigValues
// @Tags 系统管理-参数配置
// @Summary 批量按键读取配置
// @Description 按逗号分隔的键列表批量读取配置值（仅限 sys. 前缀键，缺失的键跳过不报错），供可视化设置表单一次拉取
// @Produce json
// @Security BearerAuth
// @Param keys query string true "配置键列表，逗号分隔（如 sys.login.maxRetry,sys.login.lockMinutes）"
// @Success 200 {object} res.Response{data=[]map[string]string} "成功，data=[{configKey, configValue}]"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/configs/values [get]
func (a *SystemConfigApi) GetConfigValues(c *gin.Context) {
	result := make([]map[string]string, 0)
	for _, key := range strings.Split(c.Query("keys"), ",") {
		key = strings.TrimSpace(key)
		if key == "" || !strings.HasPrefix(key, runtimeConfigKeyPrefix) {
			continue
		}
		if value, found := systemConfigService.GetConfigValue(key); found {
			result = append(result, map[string]string{
				"configKey":   key,
				"configValue": value,
			})
		}
	}
	res.Success(c, result)
}

// UpdateConfigByKey
// @Tags 系统管理-参数配置
// @Summary 按键更新配置值
// @Description 按配置键更新配置值（可视化设置表单用；键不存在报业务错误，不自动创建）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param key path string true "配置键（如 sys.login.maxRetry）"
// @Param data body models.SystemConfigValueReq true "配置值"
// @Success 200 {object} res.Response "更新成功"
// @Failure 400 {object} res.Response "请求参数错误/配置键不存在"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/configs/key/{key} [put]
func (a *SystemConfigApi) UpdateConfigByKey(c *gin.Context) {
	key := c.Param("key")

	var req models.SystemConfigValueReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemConfigService.UpdateConfigValueByKey(key, req.ConfigValue); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// GetConfigByKey
// @Tags 系统管理-参数配置
// @Summary 按键查询配置
// @Description 按配置键查询配置值（认证用户即可，供前端任意页面读取运行时配置）
// @Produce json
// @Security BearerAuth
// @Param key path string true "配置键（如 sys.log.operation）"
// @Success 200 {object} res.Response{data=map[string]string} "成功，data={configKey, configValue}"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "配置不存在"
// @Router /api/v1/system/configs/key/{key} [get]
func (a *SystemConfigApi) GetConfigByKey(c *gin.Context) {
	key := c.Param("key")
	// 仅允许 sys. 前缀（该端点全员可读，防止 secret 类配置被任意登录用户读走）
	if !strings.HasPrefix(key, runtimeConfigKeyPrefix) {
		res.FailWithMessage(c, res.ErrorCodeParamInvalid, "仅允许读取 sys. 前缀的配置键")
		return
	}
	value, found := systemConfigService.GetConfigValue(key)
	if !found {
		res.Fail(c, res.ErrorCodeNotFound)
		return
	}

	res.Success(c, map[string]string{
		"configKey":   key,
		"configValue": value,
	})
}
