package v1

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
)

// setupBackupTest 用 sqlite 内存库 + 临时工作目录（备份文件落在隔离目录）
func setupBackupTest(t *testing.T) {
	t.Helper()
	setupUserDB(t) // sqlite + global.Log/DB
	if err := global.DB.AutoMigrate(
		&models.SystemBackupRecord{},
		&models.OperationLog{},
		&models.SystemScheduledTask{},
		&models.SystemScheduledTaskLog{},
		&models.SystemConfig{},
		&models.SystemDictType{},
		&models.SystemDictData{},
	); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	t.Chdir(t.TempDir())
}

func TestBackupCreateWithDataRows(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}

	user := createUser(t, "backup_user")
	if err := global.DB.Model(&models.SystemUser{}).Where("id = ?", user.ID).Update("nickname", "O'Brien").Error; err != nil {
		t.Fatalf("更新昵称失败: %v", err)
	}

	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	if record.Status != 1 || record.FileSize <= 0 {
		t.Errorf("备份记录异常: %+v", record)
	}
	info, err := os.Stat(backupAbsPath(t, record))
	if err != nil {
		t.Fatalf("读取备份文件权限失败: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("备份文件权限 = %o, 期望 600", info.Mode().Perm())
	}

	content, err := os.ReadFile(backupAbsPath(t, record))
	if err != nil {
		t.Fatalf("读取备份文件失败: %v", err)
	}
	sqlText := string(content)
	if !strings.Contains(sqlText, "INSERT INTO") || !strings.Contains(sqlText, "backup_user") || !strings.Contains(sqlText, "O''Brien") {
		t.Errorf("备份应包含数据行且单引号转义为 '': %s", sqlText)
	}

	// 列表可查到
	_, total, err := s.ListBackups(1, 10)
	if err != nil || total != 1 {
		t.Errorf("列表 total = %d, 期望 1 (err=%v)", total, err)
	}
}

func TestBackupPathTraversalBlocked(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}

	for _, bad := range []string{"../../etc/passwd", "/tmp/backup_20260101_000000.sql", "backup_20260101_000000.sql.bak", "sub/backup_20260101_000000.sql", "..\\..\\escape.sql"} {
		if _, err := resolveBackupPath(bad); err == nil {
			t.Errorf("路径穿越/非法文件名 %q 应被拒", bad)
		}
	}
	if _, err := resolveBackupPath("backup_20260101_000000_1.sql"); err != nil {
		t.Errorf("合法文件名应通过: %v", err)
	}

	// 篡改 DB 中的 file_path 后删除 → 拒绝且不删记录
	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	global.DB.Model(&models.SystemBackupRecord{}).Where("id = ?", record.ID).Update("file_path", "../../escape.sql")
	assertAppErrCode(t, s.DeleteBackup(record.ID), res.ErrorCodeParamInvalid)
}

func TestBackupDeleteRemovesFile(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}

	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	if err := s.DeleteBackup(record.ID); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := os.Stat(backupAbsPath(t, record)); !os.IsNotExist(err) {
		t.Error("删除后备份文件应不存在")
	}
	_, total, _ := s.ListBackups(1, 10)
	if total != 0 {
		t.Error("删除后记录数应为 0")
	}
}

func TestRestoreWithAutoSafetyBackup(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}

	user := createUser(t, "restore_me")
	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}

	// 备份后破坏数据：删除该用户
	global.DB.Unscoped().Delete(&models.SystemUser{}, user.ID)
	var before int64
	global.DB.Unscoped().Model(&models.SystemUser{}).Where("username = ?", "restore_me").Count(&before)
	if before != 0 {
		t.Fatal("前置删除未生效")
	}

	configCache = map[string]string{"stale": "1"}
	dictCache = map[string][]models.DictDataItem{"stale": {}}

	// 恢复 → 数据还原 + 自动生成一份安全备份
	if err := s.RestoreBackup(record.ID); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	var after int64
	global.DB.Unscoped().Model(&models.SystemUser{}).Where("username = ?", "restore_me").Count(&after)
	if after != 1 {
		t.Errorf("恢复后数据应还原, 记录数 = %d", after)
	}
	if configCache != nil || dictCache != nil {
		t.Error("恢复后配置与字典缓存应失效")
	}

	// 全量恢复重建记录表后，目标备份与安全备份都必须仍可查询和下载。
	var records []models.SystemBackupRecord
	if err := global.DB.Order("id ASC").Find(&records).Error; err != nil {
		t.Fatalf("查询恢复后的备份记录失败: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("恢复后的备份记录数 = %d, 期望 2: %+v", len(records), records)
	}
	var safety *models.SystemBackupRecord
	for i := range records {
		if records[i].FileName != record.FileName {
			safety = &records[i]
		}
	}
	if safety == nil {
		t.Fatal("未找到恢复前安全备份记录")
	}
	if safety.TriggerType != 3 || safety.Message != "恢复前安全备份成功" {
		t.Errorf("安全备份来源或消息不正确: %+v", safety)
	}
	if filepath.IsAbs(safety.FilePath) {
		t.Errorf("安全备份路径应为相对路径: %s", safety.FilePath)
	}
	if _, _, err := s.GetBackupFile(safety.ID); err != nil {
		t.Errorf("安全备份应可下载: %v", err)
	}

	duplicate := *record
	duplicate.ID = 0
	if err := global.DB.Create(&duplicate).Error; err == nil {
		t.Error("恢复后文件名字唯一索引应仍然有效")
	}
}

func TestRestoreCorruptedSQLReturnsError(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}

	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	// 写入损坏 SQL（安全备份先执行成功，随后恢复必失败）
	if err := os.WriteFile(backupAbsPath(t, record), []byte("THIS IS NOT VALID SQL;"), 0644); err != nil {
		t.Fatalf("写入损坏文件失败: %v", err)
	}
	assertAppErrCode(t, s.RestoreBackup(record.ID), res.ErrorCodeInternalServer)
}

func TestSplitSQLStatements(t *testing.T) {
	content := `
-- comment with ; semicolon
CREATE TABLE "t" (id INTEGER PRIMARY KEY, note TEXT);
INSERT INTO "t" (note) VALUES ('a;b'), ('it''s ok');
`
	stmts := splitSQLStatements(content)
	if len(stmts) != 2 {
		t.Fatalf("语句数 = %d, 期望 2: %v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[1], "'it''s ok'") {
		t.Errorf("字符串内分号不应被切分: %s", stmts[1])
	}
	// 单引号内分号不误切
	if got := len(splitSQLStatements("SELECT 1; SELECT 'x;y';")); got != 2 {
		t.Errorf("误切分: %d", got)
	}
}

func backupAbsPath(t *testing.T, record *models.SystemBackupRecord) string {
	t.Helper()
	p, err := resolveBackupPath(record.FilePath)
	if err != nil {
		t.Fatalf("解析备份路径失败: %v", err)
	}
	return p
}

type failingBackupWriter struct{}

func (failingBackupWriter) Write([]byte) (int, error) {
	return 0, errors.New("disk full")
}

func TestExportSQLPropagatesWriteError(t *testing.T) {
	setupBackupTest(t)
	if err := exportSQL(global.DB, failingBackupWriter{}); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("导出应返回磁盘写入错误: %v", err)
	}
}

func TestBackupRecordWriteFailureReturnsError(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}
	if err := global.DB.Migrator().DropTable(&models.SystemBackupRecord{}); err != nil {
		t.Fatalf("删除备份记录表失败: %v", err)
	}

	record, err := s.CreateBackup(1)
	if err == nil || record != nil {
		t.Fatalf("记录写入失败时备份不得返回成功: record=%+v err=%v", record, err)
	}
	var artifacts []string
	_ = filepath.Walk(backupRoot, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			artifacts = append(artifacts, path)
		}
		return nil
	})
	if len(artifacts) != 0 {
		t.Errorf("记录写入失败后不应遗留备份文件: %v", artifacts)
	}
}

func TestFailedBackupRecordCanBeDeleted(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}
	record, err := s.saveBackupRecord(
		"backup_20260101_000000.sql",
		"202601/backup_20260101_000000.sql",
		0, 2, 1, "export failed",
	)
	if err != nil {
		t.Fatalf("写入失败备份记录失败: %v", err)
	}
	if filepath.IsAbs(record.FilePath) {
		t.Fatalf("失败记录不应保存绝对路径: %s", record.FilePath)
	}
	if err := s.DeleteBackup(record.ID); err != nil {
		t.Fatalf("失败备份记录应可删除: %v", err)
	}
}

func TestConcurrentBackupsUseUniqueFiles(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}
	const count = 3

	start := make(chan struct{})
	results := make(chan *models.SystemBackupRecord, count)
	errs := make(chan error, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			record, err := s.CreateBackup(1)
			if err != nil {
				errs <- err
				return
			}
			results <- record
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		t.Errorf("并发备份失败: %v", err)
	}
	names := make(map[string]bool)
	for record := range results {
		if names[record.FileName] {
			t.Errorf("并发备份文件名重复: %s", record.FileName)
		}
		names[record.FileName] = true
		content, err := os.ReadFile(backupAbsPath(t, record))
		if err != nil || len(splitSQLStatements(string(content))) == 0 {
			t.Errorf("备份文件 %s 内容无效: %v", record.FileName, err)
		}
	}
	if len(names) != count {
		t.Errorf("成功备份数 = %d, 期望 %d", len(names), count)
	}
}

func TestBackupRestoreBeyondSingleBatch(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}
	const rowCount = 1005
	for i := 0; i < rowCount; i++ {
		now := time.Now()
		if err := global.DB.Create(&models.SystemScheduledTaskLog{
			TaskKey: "batch_restore", TaskName: "分页恢复", TriggerType: 1, Status: 1,
			StartedAt: now, CreatedAt: now,
		}).Error; err != nil {
			t.Fatalf("写入分页测试数据失败: %v", err)
		}
	}

	record, err := s.CreateBackup(1)
	if err != nil {
		t.Fatalf("分页备份失败: %v", err)
	}
	if err := global.DB.Where("task_key = ?", "batch_restore").Delete(&models.SystemScheduledTaskLog{}).Error; err != nil {
		t.Fatalf("清理分页测试数据失败: %v", err)
	}
	if err := s.RestoreBackup(record.ID); err != nil {
		t.Fatalf("分页恢复失败: %v", err)
	}
	var restored int64
	global.DB.Model(&models.SystemScheduledTaskLog{}).Where("task_key = ?", "batch_restore").Count(&restored)
	if restored != rowCount {
		t.Errorf("跨批恢复行数 = %d, 期望 %d", restored, rowCount)
	}
}

func TestRestoreRejectsFailedBackup(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}
	record, err := s.saveBackupRecord(
		"backup_20260101_000000.sql",
		"202601/backup_20260101_000000.sql",
		0, 2, 1, "export failed",
	)
	if err != nil {
		t.Fatalf("写入失败备份记录失败: %v", err)
	}
	assertAppErrCode(t, s.RestoreBackup(record.ID), res.ErrorCodeBusinessError)
}

type shortBackupWriter struct{}

func (shortBackupWriter) Write(p []byte) (int, error) {
	return len(p) / 2, nil
}

func TestExportSQLRejectsShortWrite(t *testing.T) {
	setupBackupTest(t)
	if err := exportSQL(global.DB, shortBackupWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("导出应返回短写错误: %v", err)
	}
}

func TestBackupOperationLogsOnlyIncludeBackupPaths(t *testing.T) {
	setupBackupTest(t)
	s := &SystemBackupService{}
	logs := []models.OperationLog{
		{Username: "admin", Method: "POST", Path: "/api/v1/system/backups", Status: 1, CreatedAt: models.LocalTime(time.Now())},
		{Username: "admin", Method: "POST", Path: "/api/v1/system/backups/1/restore", Status: 2, ErrorMessage: "恢复失败", CreatedAt: models.LocalTime(time.Now().Add(time.Second))},
		{Username: "admin", Method: "GET", Path: "/api/v1/system/backups", Status: 1, CreatedAt: models.LocalTime(time.Now().Add(2 * time.Second))},
		{Username: "admin", Method: "GET", Path: "/api/v1/system/backups/operations", Status: 1, CreatedAt: models.LocalTime(time.Now().Add(3 * time.Second))},
		{Username: "admin", Method: "GET", Path: "/api/v1/system/backups/1/download", Status: 1, CreatedAt: models.LocalTime(time.Now().Add(4 * time.Second))},
		{Username: "admin", Method: "GET", Path: "/api/v1/system/users", Status: 1, CreatedAt: models.LocalTime(time.Now().Add(5 * time.Second))},
	}
	for i := range logs {
		if err := global.DB.Create(&logs[i]).Error; err != nil {
			t.Fatalf("写入操作日志失败: %v", err)
		}
	}

	result, total, err := s.ListOperationLogs(1, 10)
	if err != nil {
		t.Fatalf("查询备份操作日志失败: %v", err)
	}
	if total != 3 || len(result) != 3 {
		t.Fatalf("备份操作日志数量 = %d/%d, 期望 3/3: %+v", len(result), total, result)
	}
	if result[0].Path != "/api/v1/system/backups/1/download" {
		t.Errorf("下载日志未按时间倒序返回: %+v", result[0])
	}
	if result[1].Path != "/api/v1/system/backups/1/restore" || result[1].Status != 2 {
		t.Errorf("恢复失败日志未按时间倒序返回: %+v", result[1])
	}
}

func TestStreamSQLStatementsLargeInput(t *testing.T) {
	const statementCount = 2000
	var input strings.Builder
	for i := 0; i < statementCount; i++ {
		input.WriteString("INSERT INTO `large_table` (`id`, `note`) VALUES (")
		input.WriteString(fmt.Sprintf("%d", i))
		input.WriteString(", '包含;分号和''引号''的数据');\n")
	}

	count := 0
	last := ""
	err := streamSQLStatements(strings.NewReader(input.String()), func(stmt string) error {
		count++
		last = stmt
		return nil
	})
	if err != nil {
		t.Fatalf("流式解析失败: %v", err)
	}
	if count != statementCount {
		t.Errorf("语句数 = %d, 期望 %d", count, statementCount)
	}
	if !strings.Contains(last, fmt.Sprintf("%d", statementCount-1)) {
		t.Errorf("最后一条语句不完整: %s", last)
	}
}

func TestStreamSQLStatementsSizeLimit(t *testing.T) {
	reader := &repeatByteReader{remaining: maxSQLStatementSize + 1}
	if err := streamSQLStatements(reader, func(string) error { return nil }); err == nil {
		t.Fatal("超过单条语句上限应返回错误")
	}
}

type repeatByteReader struct {
	remaining int64
}

func (r *repeatByteReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	for i := range p {
		p[i] = 'a'
	}
	r.remaining -= int64(len(p))
	return len(p), nil
}
