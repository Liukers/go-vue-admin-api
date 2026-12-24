package v1

import (
	"database/sql"
	"fmt"
	"io"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// LogExportFilter 日志导出筛选条件，与列表接口保持一致。
type LogExportFilter struct {
	Username  string
	Status    string
	StartTime string
	EndTime   string
}

func applyLogExportFilter(db *gorm.DB, filter LogExportFilter) *gorm.DB {
	if filter.Username != "" {
		db = db.Where("username LIKE ?", "%"+filter.Username+"%")
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	if filter.StartTime != "" {
		db = db.Where("created_at >= ?", filter.StartTime)
	}
	if filter.EndTime != "" {
		db = db.Where("created_at <= ?", filter.EndTime+" 23:59:59")
	}
	return db
}

func (s *SystemLogService) OpenOperationLogRows(filter LogExportFilter) (*sql.Rows, error) {
	rows, err := applyLogExportFilter(global.DB.Model(&models.OperationLog{}), filter).
		Order("created_at DESC, id DESC").Rows()
	if err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return rows, nil
}

func (s *SystemLogService) OpenLoginLogRows(filter LogExportFilter) (*sql.Rows, error) {
	rows, err := applyLogExportFilter(global.DB.Model(&models.LoginLog{}), filter).
		Order("created_at DESC, id DESC").Rows()
	if err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return rows, nil
}

func logStatusText(status int) string {
	if status == 1 {
		return "成功"
	}
	return "失败"
}

func WriteOperationLogsXLSX(w io.Writer, rows *sql.Rows) error {
	file := excelize.NewFile()
	defer file.Close()
	stream, err := file.NewStreamWriter("Sheet1")
	if err != nil {
		return err
	}
	headers := []interface{}{"ID", "用户名", "角色", "方法", "路径", "状态", "错误信息", "IP", "耗时(ms)", "操作时间"}
	if err := stream.SetRow("A1", headers); err != nil {
		return err
	}
	rowIndex := 2
	for rows.Next() {
		var item models.OperationLog
		if err := global.DB.ScanRows(rows, &item); err != nil {
			return err
		}
		values := []interface{}{
			item.ID, item.Username, item.RoleName, item.Method, item.Path,
			logStatusText(item.Status), item.ErrorMessage, item.IP, item.OperationTime,
			time.Time(item.CreatedAt).Format("2006-01-02 15:04:05"),
		}
		if err := stream.SetRow(fmt.Sprintf("A%d", rowIndex), values); err != nil {
			return err
		}
		rowIndex++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := stream.Flush(); err != nil {
		return err
	}
	return file.Write(w)
}

func WriteLoginLogsXLSX(w io.Writer, rows *sql.Rows) error {
	file := excelize.NewFile()
	defer file.Close()
	stream, err := file.NewStreamWriter("Sheet1")
	if err != nil {
		return err
	}
	headers := []interface{}{"ID", "用户名", "IP", "登录地点", "浏览器", "操作系统", "状态", "消息", "登录时间", "原始User-Agent"}
	if err := stream.SetRow("A1", headers); err != nil {
		return err
	}
	rowIndex := 2
	for rows.Next() {
		var item models.LoginLog
		if err := global.DB.ScanRows(rows, &item); err != nil {
			return err
		}
		values := []interface{}{
			item.ID, item.Username, item.IP, item.Location, item.Browser, item.OS,
			logStatusText(item.Status), item.Message, time.Time(item.CreatedAt).Format("2006-01-02 15:04:05"), item.UserAgent,
		}
		if err := stream.SetRow(fmt.Sprintf("A%d", rowIndex), values); err != nil {
			return err
		}
		rowIndex++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := stream.Flush(); err != nil {
		return err
	}
	return file.Write(w)
}
