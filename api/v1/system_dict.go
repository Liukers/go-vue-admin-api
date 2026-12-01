package v1

import (
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
)

// SystemDictApi 数据字典接口
type SystemDictApi struct{}

// GetDictTypeList
// @Tags 系统管理-数据字典
// @Summary 获取字典类型列表
// @Description 分页查询字典类型，keyword 模糊匹配名称/编码
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param keyword query string false "关键词（字典名称/类型编码）"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemDictType}} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/dict-types [get]
func (a *SystemDictApi) GetDictTypeList(c *gin.Context) {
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

	types, total, err := systemDictService.ListDictTypes(page, pageSize, c.Query("keyword"))
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, types, total, page, pageSize)
}

// CreateDictType
// @Tags 系统管理-数据字典
// @Summary 新增字典类型
// @Description 新增字典类型（编码以小写字母开头，只含小写字母/数字/下划线，唯一）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemDictTypeReq true "字典类型"
// @Success 200 {object} res.Response "创建成功"
// @Failure 400 {object} res.Response "请求参数错误/编码已存在"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/dict-types [post]
func (a *SystemDictApi) CreateDictType(c *gin.Context) {
	var req models.SystemDictTypeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}
	if req.DictType == "" {
		res.FailWithMessage(c, res.ErrorCodeParamInvalid, "类型编码不能为空")
		return
	}

	if err := systemDictService.CreateDictType(&req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// UpdateDictType
// @Tags 系统管理-数据字典
// @Summary 更新字典类型
// @Description 更新字典类型（内置字典不允许修改类型编码；改编码会级联更新其数据项）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "类型ID"
// @Param data body models.SystemDictTypeReq true "字典类型"
// @Success 200 {object} res.Response "更新成功"
// @Failure 400 {object} res.Response "请求参数错误/内置禁改编码"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "类型不存在"
// @Router /api/v1/system/dict-types/{id} [put]
func (a *SystemDictApi) UpdateDictType(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	var req models.SystemDictTypeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemDictService.UpdateDictType(id, &req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// DeleteDictType
// @Tags 系统管理-数据字典
// @Summary 删除字典类型
// @Description 删除字典类型及其全部数据项（内置字典不允许删除）
// @Produce json
// @Security BearerAuth
// @Param id path int true "类型ID"
// @Success 200 {object} res.Response "删除成功"
// @Failure 400 {object} res.Response "内置字典不允许删除"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "类型不存在"
// @Router /api/v1/system/dict-types/{id} [delete]
func (a *SystemDictApi) DeleteDictType(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := systemDictService.DeleteDictType(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// GetDictDataList
// @Tags 系统管理-数据字典
// @Summary 获取字典数据项
// @Description 查询某类型的全部数据项（管理用，含禁用项，按 sort 排序）
// @Produce json
// @Security BearerAuth
// @Param dictType query string true "类型编码"
// @Success 200 {object} res.Response{data=[]models.SystemDictData} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/dict-data [get]
func (a *SystemDictApi) GetDictDataList(c *gin.Context) {
	dictType := c.Query("dictType")
	if dictType == "" {
		res.FailWithMessage(c, res.ErrorCodeParamInvalid, "dictType 不能为空")
		return
	}

	data, err := systemDictService.ListDictData(dictType)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, data)
}

// CreateDictData
// @Tags 系统管理-数据字典
// @Summary 新增字典数据项
// @Description 新增数据项（类型必须存在，同类型内键值唯一）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemDictDataReq true "数据项"
// @Success 200 {object} res.Response "创建成功"
// @Failure 400 {object} res.Response "请求参数错误/键值已存在/类型不存在"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/dict-data [post]
func (a *SystemDictApi) CreateDictData(c *gin.Context) {
	var req models.SystemDictDataReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemDictService.CreateDictData(&req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// UpdateDictData
// @Tags 系统管理-数据字典
// @Summary 更新字典数据项
// @Description 更新数据项（内置项不允许修改键值；不允许移动到其他类型）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "数据项ID"
// @Param data body models.SystemDictDataReq true "数据项"
// @Success 200 {object} res.Response "更新成功"
// @Failure 400 {object} res.Response "请求参数错误/内置禁改键值"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "数据项不存在"
// @Router /api/v1/system/dict-data/{id} [put]
func (a *SystemDictApi) UpdateDictData(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	var req models.SystemDictDataReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemDictService.UpdateDictData(id, &req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// DeleteDictData
// @Tags 系统管理-数据字典
// @Summary 删除字典数据项
// @Description 删除数据项（内置项不允许删除）
// @Produce json
// @Security BearerAuth
// @Param id path int true "数据项ID"
// @Success 200 {object} res.Response "删除成功"
// @Failure 400 {object} res.Response "内置项不允许删除"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "数据项不存在"
// @Router /api/v1/system/dict-data/{id} [delete]
func (a *SystemDictApi) DeleteDictData(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := systemDictService.DeleteDictData(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// GetDictsByType
// @Tags 系统管理-数据字典
// @Summary 运行时查询字典
// @Description 查询某类型的启用数据项（按 sort 排序），供前端任意页面渲染枚举；类型不存在/被禁用返回空数组
// @Produce json
// @Security BearerAuth
// @Param type path string true "类型编码（如 sys_user_status）"
// @Success 200 {object} res.Response{data=[]models.DictDataItem} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/dicts/{type} [get]
func (a *SystemDictApi) GetDictsByType(c *gin.Context) {
	dictType := c.Param("type")
	res.Success(c, systemDictService.GetDictItems(dictType))
}
