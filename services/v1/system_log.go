package v1

import (
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"

	"gorm.io/gorm"
)

type SystemLogService struct{}

// GetOperationLogList 获取操作日志列表
func (s *SystemLogService) GetOperationLogList(page, pageSize int, username, status, startTime, endTime string) ([]models.OperationLog, int64, error) {
	var logs []models.OperationLog
	var total int64

	db := global.DB.Model(&models.OperationLog{})

	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}

	if status != "" {
		db = db.Where("status = ?", status)
	}

	if startTime != "" {
		db = db.Where("created_at >= ?", startTime)
	}
	if endTime != "" {
		db = db.Where("created_at <= ?", endTime+" 23:59:59")
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error

	return logs, total, err
}

// GetLoginLogList 获取登录日志列表
func (s *SystemLogService) GetLoginLogList(page, pageSize int, username, status, startTime, endTime string) ([]models.LoginLog, int64, error) {
	var logs []models.LoginLog
	var total int64

	db := global.DB.Model(&models.LoginLog{})

	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}

	if status != "" {
		db = db.Where("status = ?", status)
	}

	if startTime != "" {
		db = db.Where("created_at >= ?", startTime)
	}
	if endTime != "" {
		db = db.Where("created_at <= ?", endTime+" 23:59:59")
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := db.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error

	return logs, total, err
}

// DeleteOperationLog 删除操作日志
func (s *SystemLogService) DeleteOperationLog(id uint) error {
	return global.DB.Delete(&models.OperationLog{}, id).Error
}

// DeleteLoginLog 删除登录日志
func (s *SystemLogService) DeleteLoginLog(id uint) error {
	return global.DB.Delete(&models.LoginLog{}, id).Error
}

// BatchDeleteOperationLogs 批量删除操作日志（全部存在才执行，任一缺失整体不删）
func (s *SystemLogService) BatchDeleteOperationLogs(ids []uint) error {
	var count int64
	if err := global.DB.Model(&models.OperationLog{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if count != int64(len(uniqueUint(ids))) {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	return global.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Delete(&models.OperationLog{}, ids).Error
	})
}

// BatchDeleteLoginLogs 批量删除登录日志（全部存在才执行，任一缺失整体不删）
func (s *SystemLogService) BatchDeleteLoginLogs(ids []uint) error {
	var count int64
	if err := global.DB.Model(&models.LoginLog{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if count != int64(len(uniqueUint(ids))) {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	return global.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Delete(&models.LoginLog{}, ids).Error
	})
}

// ClearOperationLog 按保留天数清理操作日志（days=0 时清理全部）
func (s *SystemLogService) ClearOperationLog(days int) error {
	if days <= 0 {
		return global.DB.Where("1 = 1").Delete(&models.OperationLog{}).Error
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02 15:04:05")
	return global.DB.Where("created_at < ?", cutoff).Delete(&models.OperationLog{}).Error
}

// ClearLoginLog 按保留天数清理登录日志（days=0 时清理全部）
func (s *SystemLogService) ClearLoginLog(days int) error {
	if days <= 0 {
		return global.DB.Where("1 = 1").Delete(&models.LoginLog{}).Error
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02 15:04:05")
	return global.DB.Where("created_at < ?", cutoff).Delete(&models.LoginLog{}).Error
}
