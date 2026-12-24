package v1

import (
	"bytes"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"

	"github.com/xuri/excelize/v2"
)

func setupLogExportDB(t *testing.T) {
	t.Helper()
	setupUserDB(t)
	if err := global.DB.AutoMigrate(&models.OperationLog{}, &models.LoginLog{}); err != nil {
		t.Fatalf("日志表迁移失败: %v", err)
	}
	now := models.LocalTime(time.Now())
	logs := []models.OperationLog{
		{Username: "admin", Method: "POST", Path: "/api/v1/system/backups", Status: 1, CreatedAt: now},
		{Username: "admin", Method: "POST", Path: "/api/v1/system/backups/1/restore", Status: 2, ErrorMessage: "恢复失败", CreatedAt: models.LocalTime(time.Now().Add(time.Second))},
		{Username: "other", Method: "GET", Path: "/api/v1/system/users", Status: 1, CreatedAt: now},
	}
	for i := range logs {
		if err := global.DB.Create(&logs[i]).Error; err != nil {
			t.Fatalf("写入操作日志失败: %v", err)
		}
	}
	loginLogs := []models.LoginLog{
		{Username: "admin", IP: "127.0.0.1", Status: 1, Message: "登录成功", CreatedAt: now},
		{Username: "admin", IP: "10.0.0.1", Status: 2, Message: "密码错误", UserAgent: "PostmanRuntime/7.36.0", CreatedAt: models.LocalTime(time.Now().Add(time.Second))},
		{Username: "other", IP: "10.0.0.2", Status: 1, Message: "登录成功", CreatedAt: now},
	}
	for i := range loginLogs {
		if err := global.DB.Create(&loginLogs[i]).Error; err != nil {
			t.Fatalf("写入登录日志失败: %v", err)
		}
	}
}

func TestOperationLogsXLSXExport(t *testing.T) {
	setupLogExportDB(t)
	s := &SystemLogService{}
	rows, err := s.OpenOperationLogRows(LogExportFilter{Username: "admin"})
	if err != nil {
		t.Fatalf("打开导出查询失败: %v", err)
	}
	defer rows.Close()

	var output bytes.Buffer
	if err := WriteOperationLogsXLSX(&output, rows); err != nil {
		t.Fatalf("生成 XLSX 失败: %v", err)
	}
	if !bytes.HasPrefix(output.Bytes(), []byte("PK")) {
		t.Fatal("导出内容不是 XLSX 压缩包")
	}
	book, err := excelize.OpenReader(bytes.NewReader(output.Bytes()))
	if err != nil {
		t.Fatalf("解析 XLSX 失败: %v", err)
	}
	defer book.Close()
	rowsXLSX, err := book.GetRows("Sheet1")
	if err != nil {
		t.Fatalf("读取工作表失败: %v", err)
	}
	if len(rowsXLSX) != 3 {
		t.Fatalf("工作表行数 = %d, 期望表头加 2 条记录", len(rowsXLSX))
	}
	if rowsXLSX[1][3] != "POST" || rowsXLSX[1][4] != "/api/v1/system/backups/1/restore" || rowsXLSX[1][5] != "失败" {
		t.Errorf("首条导出记录错误: %v", rowsXLSX[1])
	}
}

func TestLoginLogsXLSXExportWithStatusFilter(t *testing.T) {
	setupLogExportDB(t)
	s := &SystemLogService{}
	rows, err := s.OpenLoginLogRows(LogExportFilter{Username: "admin", Status: "2"})
	if err != nil {
		t.Fatalf("打开导出查询失败: %v", err)
	}
	defer rows.Close()

	var output bytes.Buffer
	if err := WriteLoginLogsXLSX(&output, rows); err != nil {
		t.Fatalf("生成 XLSX 失败: %v", err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(output.Bytes()))
	if err != nil {
		t.Fatalf("解析 XLSX 失败: %v", err)
	}
	defer book.Close()
	rowsXLSX, err := book.GetRows("Sheet1")
	if err != nil {
		t.Fatalf("读取工作表失败: %v", err)
	}
	if len(rowsXLSX) != 2 {
		t.Fatalf("工作表行数 = %d, 期望表头加 1 条失败记录", len(rowsXLSX))
	}
	if rowsXLSX[1][6] != "失败" || rowsXLSX[1][7] != "密码错误" || rowsXLSX[1][9] != "PostmanRuntime/7.36.0" {
		t.Errorf("导出失败记录错误: %v", rowsXLSX[1])
	}
}
