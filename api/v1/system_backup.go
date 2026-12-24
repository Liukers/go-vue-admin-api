package v1

import (
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
)

// SystemBackupApi 数据备份与恢复接口
type SystemBackupApi struct{}

// GetBackupList
// @Tags 系统管理-备份恢复
// @Summary 获取备份记录列表
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemBackupRecord}} "成功"
// @Router /api/v1/system/backups [get]
func (a *SystemBackupApi) GetBackupList(c *gin.Context) {
	page, pageSize := parseSystemPagination(c)
	records, total, err := systemBackupService.ListBackups(page, pageSize)
	if err != nil {
		res.Error(c, err)
		return
	}
	res.PageSuccess(c, records, total, page, pageSize)
}

// GetOperationLogs
// @Tags 系统管理-备份恢复
// @Summary 获取备份与恢复操作记录
// @Description 复用操作日志，展示备份创建、下载、删除与恢复的时间、用户、耗时及失败原因；需开启操作日志
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.OperationLog}} "成功"
// @Router /api/v1/system/backups/operations [get]
func (a *SystemBackupApi) GetOperationLogs(c *gin.Context) {
	page, pageSize := parseSystemPagination(c)
	logs, total, err := systemBackupService.ListOperationLogs(page, pageSize)
	if err != nil {
		res.Error(c, err)
		return
	}
	res.PageSuccess(c, logs, total, page, pageSize)
}

// CreateBackup
// @Tags 系统管理-备份恢复
// @Summary 手动备份数据库
// @Description 纯Go导出全库结构与数据到 ./backups/YYYYMM/（不依赖mysqldump CLI），同步执行
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response{data=models.SystemBackupRecord} "备份成功"
// @Failure 500 {object} res.Response "备份失败"
// @Router /api/v1/system/backups [post]
func (a *SystemBackupApi) CreateBackup(c *gin.Context) {
	record, err := systemBackupService.CreateBackup(1)
	if err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, record)
}

// DownloadBackup
// @Tags 系统管理-备份恢复
// @Summary 下载备份文件
// @Produce text/plain
// @Security BearerAuth
// @Param id path int true "备份记录ID"
// @Success 200 {file} file "SQL 备份文件附件"
// @Router /api/v1/system/backups/{id}/download [get]
func (a *SystemBackupApi) DownloadBackup(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	record, path, err := systemBackupService.GetBackupFile(id)
	if err != nil {
		res.Error(c, err)
		return
	}
	// Content-Disposition 附件下载（file_name 已严格白名单校验，无路径穿越/CRLF 风险）
	c.FileAttachment(path, record.FileName)
}

// DeleteBackup
// @Tags 系统管理-备份恢复
// @Summary 删除备份记录
// @Description 删除备份记录与对应文件（严格校验文件名防路径穿越）
// @Produce json
// @Security BearerAuth
// @Param id path int true "备份记录ID"
// @Success 200 {object} res.Response "删除成功"
// @Router /api/v1/system/backups/{id} [delete]
func (a *SystemBackupApi) DeleteBackup(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemBackupService.DeleteBackup(id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// RestoreBackup
// @Tags 系统管理-备份恢复
// @Summary 从备份恢复数据库
// @Description 危险操作（请在单实例维护窗口执行）：恢复前自动对当前库生成一份安全备份；逐语句执行，出错中止并返回失败，绝不假装成功
// @Produce json
// @Security BearerAuth
// @Param id path int true "备份记录ID"
// @Success 200 {object} res.Response "恢复成功"
// @Failure 400 {object} res.Response "备份文件无效"
// @Failure 500 {object} res.Response "恢复失败"
// @Router /api/v1/system/backups/{id}/restore [post]
func (a *SystemBackupApi) RestoreBackup(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemBackupService.RestoreBackup(id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}
