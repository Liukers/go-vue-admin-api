package v1

import (
	"go-vue-admin/global"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	servicesv1 "go-vue-admin/services/v1"
	"go-vue-admin/util"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type SystemLogApi struct{}

// GetOperationLogList
// @Tags 系统管理-日志
// @Summary 获取操作日志列表
// @Description 分页获取操作日志，支持按用户、状态、时间筛选
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param username query string false "用户名"
// @Param status query int false "状态：1成功 2失败"
// @Param startTime query string false "开始时间（格式：2006-01-02）"
// @Param endTime query string false "结束时间（格式：2006-01-02）"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.OperationLog}} "成功"
// @Router /api/v1/system/operation-logs [get]
func (a *SystemLogApi) GetOperationLogList(c *gin.Context) {
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))
	username := c.Query("username")
	status := c.Query("status")
	startTime := c.Query("startTime")
	endTime := c.Query("endTime")

	if pageSize > 100 {
		pageSize = 100
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if page < 1 {
		page = 1
	}

	logs, total, err := systemLogService.GetOperationLogList(page, pageSize, username, status, startTime, endTime)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, logs, total, page, pageSize)
}

// GetLoginLogList
// @Tags 系统管理-日志
// @Summary 获取登录日志列表
// @Description 分页获取登录日志，支持按用户名、状态、时间筛选
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param username query string false "用户名"
// @Param status query int false "状态：1成功 2失败"
// @Param startTime query string false "开始时间（格式：2006-01-02）"
// @Param endTime query string false "结束时间（格式：2006-01-02）"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.LoginLog}} "成功"
// @Router /api/v1/system/login-logs [get]
func (a *SystemLogApi) GetLoginLogList(c *gin.Context) {
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))
	username := c.Query("username")
	status := c.Query("status")
	startTime := c.Query("startTime")
	endTime := c.Query("endTime")

	if pageSize > 100 {
		pageSize = 100
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if page < 1 {
		page = 1
	}

	logs, total, err := systemLogService.GetLoginLogList(page, pageSize, username, status, startTime, endTime)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, logs, total, page, pageSize)
}

// DeleteOperationLog
// @Tags 系统管理-日志
// @Summary 删除操作日志
// @Description 根据ID删除操作日志
// @Produce json
// @Security BearerAuth
// @Param id path int true "日志ID"
// @Success 200 {object} res.Response "删除成功"
// @Router /api/v1/system/operation-logs/{id} [delete]
func (a *SystemLogApi) DeleteOperationLog(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := systemLogService.DeleteOperationLog(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// DeleteLoginLog
// @Tags 系统管理-日志
// @Summary 删除登录日志
// @Description 根据ID删除登录日志
// @Produce json
// @Security BearerAuth
// @Param id path int true "日志ID"
// @Success 200 {object} res.Response "删除成功"
// @Router /api/v1/system/login-logs/{id} [delete]
func (a *SystemLogApi) DeleteLoginLog(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := systemLogService.DeleteLoginLog(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// BatchDeleteLogsReq 批量删除日志请求参数
type BatchDeleteLogsReq struct {
	IDs []uint `json:"ids" binding:"required,min=1"`
}

// BatchDeleteOperationLogs
// @Tags 系统管理-日志
// @Summary 批量删除操作日志
// @Description 按ID列表批量删除操作日志（全部存在才执行，任一缺失整体不删）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body BatchDeleteLogsReq true "日志ID列表"
// @Success 200 {object} res.Response "删除成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Router /api/v1/system/operation-logs/batch [delete]
func (a *SystemLogApi) BatchDeleteOperationLogs(c *gin.Context) {
	var req BatchDeleteLogsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemLogService.BatchDeleteOperationLogs(req.IDs); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// BatchDeleteLoginLogs
// @Tags 系统管理-日志
// @Summary 批量删除登录日志
// @Description 按ID列表批量删除登录日志（全部存在才执行，任一缺失整体不删）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body BatchDeleteLogsReq true "日志ID列表"
// @Success 200 {object} res.Response "删除成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Router /api/v1/system/login-logs/batch [delete]
func (a *SystemLogApi) BatchDeleteLoginLogs(c *gin.Context) {
	var req BatchDeleteLogsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemLogService.BatchDeleteLoginLogs(req.IDs); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// ClearOperationLog
// @Tags 系统管理-日志
// @Summary 清空操作日志
// @Description 按保留天数清理操作日志（默认保留天数取参数配置 sys.log.retentionDays，days=0时清空所有）
// @Produce json
// @Security BearerAuth
// @Param days query int false "保留最近多少天的日志，默认取参数配置 sys.log.retentionDays"
// @Success 200 {object} res.Response "清空成功"
// @Router /api/v1/system/operation-logs [delete]
func (a *SystemLogApi) ClearOperationLog(c *gin.Context) {
	// 默认保留天数读参数配置 sys.log.retentionDays；
	// days 解析失败/负数回退默认（StringToInt 失败得 0 = 清空全部，危险），仅显式 days=0 才清空
	defaultDays := systemConfigService.GetIntConfigClamped(constants.ConfigKeyLogRetentionDays, 30,
		constants.BuiltinConfigValueRules[constants.ConfigKeyLogRetentionDays].Min,
		constants.BuiltinConfigValueRules[constants.ConfigKeyLogRetentionDays].Max)
	days := defaultDays
	if raw := c.Query("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			days = n
		}
	}
	if err := systemLogService.ClearOperationLog(days); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// ClearLoginLog
// @Tags 系统管理-日志
// @Summary 清空登录日志
// @Description 按保留天数清理登录日志（默认保留天数取参数配置 sys.log.retentionDays，days=0时清空所有）
// @Produce json
// @Security BearerAuth
// @Param days query int false "保留最近多少天的日志，默认取参数配置 sys.log.retentionDays"
// @Success 200 {object} res.Response "清空成功"
// @Router /api/v1/system/login-logs [delete]
func (a *SystemLogApi) ClearLoginLog(c *gin.Context) {
	// 默认保留天数读参数配置 sys.log.retentionDays；
	// days 解析失败/负数回退默认（StringToInt 失败得 0 = 清空全部，危险），仅显式 days=0 才清空
	defaultDays := systemConfigService.GetIntConfigClamped(constants.ConfigKeyLogRetentionDays, 30,
		constants.BuiltinConfigValueRules[constants.ConfigKeyLogRetentionDays].Min,
		constants.BuiltinConfigValueRules[constants.ConfigKeyLogRetentionDays].Max)
	days := defaultDays
	if raw := c.Query("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			days = n
		}
	}
	if err := systemLogService.ClearLoginLog(days); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

func logExportFilter(c *gin.Context) servicesv1.LogExportFilter {
	return servicesv1.LogExportFilter{
		Username:  c.Query("username"),
		Status:    c.Query("status"),
		StartTime: c.Query("startTime"),
		EndTime:   c.Query("endTime"),
	}
}

// ExportOperationLogs
// @Tags 系统管理-日志
// @Summary 流式导出操作日志 XLSX
// @Description 按列表相同条件筛选，逐行查询并写入 Excel，避免大结果集占用内存
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Security BearerAuth
// @Param username query string false "用户名"
// @Param status query int false "状态：1成功 2失败"
// @Param startTime query string false "开始时间（格式：2006-01-02）"
// @Param endTime query string false "结束时间（格式：2006-01-02）"
// @Success 200 {file} file "XLSX 文件"
// @Router /api/v1/system/operation-logs/export [get]
func (a *SystemLogApi) ExportOperationLogs(c *gin.Context) {
	rows, err := systemLogService.OpenOperationLogRows(logExportFilter(c))
	if err != nil {
		res.Error(c, err)
		return
	}
	defer rows.Close()

	filename := "operation_logs_" + time.Now().Format("20060102_150405") + ".xlsx"
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	if err := servicesv1.WriteOperationLogsXLSX(c.Writer, rows); err != nil {
		global.Log.Errorf("导出操作日志失败: %v", err)
	}
}

// ExportLoginLogs
// @Tags 系统管理-日志
// @Summary 流式导出登录日志 XLSX
// @Description 按列表相同条件筛选，逐行查询并写入 Excel，避免大结果集占用内存
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Security BearerAuth
// @Param username query string false "用户名"
// @Param status query int false "状态：1成功 2失败"
// @Param startTime query string false "开始时间（格式：2006-01-02）"
// @Param endTime query string false "结束时间（格式：2006-01-02）"
// @Success 200 {file} file "XLSX 文件"
// @Router /api/v1/system/login-logs/export [get]
func (a *SystemLogApi) ExportLoginLogs(c *gin.Context) {
	rows, err := systemLogService.OpenLoginLogRows(logExportFilter(c))
	if err != nil {
		res.Error(c, err)
		return
	}
	defer rows.Close()

	filename := "login_logs_" + time.Now().Format("20060102_150405") + ".xlsx"
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	if err := servicesv1.WriteLoginLogsXLSX(c.Writer, rows); err != nil {
		global.Log.Errorf("导出登录日志失败: %v", err)
	}
}
