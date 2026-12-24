package v1

import (
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	v1 "go-vue-admin/services/v1"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
)

// SystemTaskApi 定时任务接口
type SystemTaskApi struct{}

// parseSystemPagination 统一系统模块分页参数解析（默认 1/10，上限 100）
func parseSystemPagination(c *gin.Context) (int, int) {
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))
	if pageSize > 100 {
		pageSize = 100
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if page < 1 {
		page = 1
	}
	return page, pageSize
}

// GetTaskList
// @Tags 系统管理-定时任务
// @Summary 获取定时任务列表
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param keyword query string false "关键词（任务标识/名称）"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemScheduledTask}} "成功"
// @Router /api/v1/system/tasks [get]
func (a *SystemTaskApi) GetTaskList(c *gin.Context) {
	page, pageSize := parseSystemPagination(c)
	tasks, total, err := systemTaskService.ListTasks(page, pageSize, c.Query("keyword"))
	if err != nil {
		res.Error(c, err)
		return
	}
	res.PageSuccess(c, tasks, total, page, pageSize)
}

// GetTaskRegistry
// @Tags 系统管理-定时任务
// @Summary 获取已注册任务列表
// @Description 返回代码注册的任务标识与名称（供新增任务下拉，禁止任意shell/SQL）
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response{data=[]models.TaskRegistryItem} "成功"
// @Router /api/v1/system/tasks/registry [get]
func (a *SystemTaskApi) GetTaskRegistry(c *gin.Context) {
	res.Success(c, v1.ListTaskRegistry())
}

// CreateTask
// @Tags 系统管理-定时任务
// @Summary 挂载定时任务
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemTaskCreateReq true "任务信息"
// @Success 200 {object} res.Response "创建成功"
// @Failure 400 {object} res.Response "参数错误/任务未注册/CRON不合法"
// @Router /api/v1/system/tasks [post]
func (a *SystemTaskApi) CreateTask(c *gin.Context) {
	var req models.SystemTaskCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}
	if err := systemTaskService.CreateTask(&req); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// UpdateTask
// @Tags 系统管理-定时任务
// @Summary 更新定时任务
// @Description 更新CRON表达式/启停状态/备注（内置任务不允许修改任务标识）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "任务ID"
// @Param data body models.SystemTaskUpdateReq true "任务信息"
// @Success 200 {object} res.Response "更新成功"
// @Router /api/v1/system/tasks/{id} [put]
func (a *SystemTaskApi) UpdateTask(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	var req models.SystemTaskUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}
	if err := systemTaskService.UpdateTask(id, &req); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// DeleteTask
// @Tags 系统管理-定时任务
// @Summary 删除定时任务
// @Description 删除任务并摘除调度（内置任务不允许删除）
// @Produce json
// @Security BearerAuth
// @Param id path int true "任务ID"
// @Success 200 {object} res.Response "删除成功"
// @Router /api/v1/system/tasks/{id} [delete]
func (a *SystemTaskApi) DeleteTask(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemTaskService.DeleteTask(id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// RunTaskNow
// @Tags 系统管理-定时任务
// @Summary 手动触发任务
// @Description 异步执行任务；同一任务运行中重复触发会被跳过（防并发重入）
// @Produce json
// @Security BearerAuth
// @Param id path int true "任务ID"
// @Success 200 {object} res.Response "已触发执行"
// @Router /api/v1/system/tasks/{id}/run [post]
func (a *SystemTaskApi) RunTaskNow(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemTaskService.RunTaskNow(id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// GetTaskLogs
// @Tags 系统管理-定时任务
// @Summary 获取任务执行日志
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param taskKey query string false "按任务标识过滤"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemScheduledTaskLog}} "成功"
// @Router /api/v1/system/tasks/logs [get]
func (a *SystemTaskApi) GetTaskLogs(c *gin.Context) {
	page, pageSize := parseSystemPagination(c)
	logs, total, err := systemTaskService.ListTaskLogs(page, pageSize, c.Query("taskKey"))
	if err != nil {
		res.Error(c, err)
		return
	}
	res.PageSuccess(c, logs, total, page, pageSize)
}
