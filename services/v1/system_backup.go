package v1

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SystemBackupService 数据备份与恢复服务
type SystemBackupService struct{}

const backupRoot = "./backups"

// 备份与恢复共享同一互斥锁，避免同秒文件名冲突及恢复期间并发导出。
var backupMu sync.Mutex

// backupRelPattern 严格相对路径白名单（YYYYMM/backup_YYYYMMDD_HHMMSS[_N].sql），
// 禁止 .. / 绝对路径 / 反斜杠穿越
var backupRelPattern = regexp.MustCompile(`^(\d{6}/)?backup_\d{8}_\d{6}(_\d+)?\.sql$`)

// resolveBackupPath 把相对路径约束在 ./backups/ 内，拒绝任何越界路径
func resolveBackupPath(rel string) (string, error) {
	if !backupRelPattern.MatchString(rel) || strings.Contains(rel, "..") || filepath.IsAbs(rel) || strings.Contains(rel, "\\") {
		return "", res.NewAppError(res.ErrorCodeParamInvalid, "非法的备份文件路径")
	}
	baseAbs, err := filepath.Abs(backupRoot)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(backupRoot, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(targetAbs, baseAbs+string(filepath.Separator)) {
		return "", res.NewAppError(res.ErrorCodeParamInvalid, "非法的备份文件路径")
	}
	return targetAbs, nil
}

func (s *SystemBackupService) ListBackups(page, pageSize int) ([]models.SystemBackupRecord, int64, error) {
	var records []models.SystemBackupRecord
	var total int64
	if err := global.DB.Model(&models.SystemBackupRecord{}).Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := global.DB.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&records).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return records, total, nil
}

func backupSuccessMessage(triggerType int) string {
	switch triggerType {
	case 2:
		return "定时备份成功"
	case 3:
		return "恢复前安全备份成功"
	default:
		return "手动备份成功"
	}
}

// ListOperationLogs 复用操作日志中的备份相关记录，排除列表与操作记录查询本身。
func (s *SystemBackupService) ListOperationLogs(page, pageSize int) ([]models.OperationLog, int64, error) {
	var logs []models.OperationLog
	var total int64
	query := global.DB.Model(&models.OperationLog{}).
		Where("path LIKE ? AND NOT (method = ? AND path IN ?)", "/api/v1/system/backups%", "GET",
			[]string{"/api/v1/system/backups", "/api/v1/system/backups/operations"})
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := query.Order("created_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return logs, total, nil
}

// CreateBackup 生成 SQL 备份文件并写记录（同步执行；triggerType 1手动 2定时 3恢复前安全备份）
func (s *SystemBackupService) CreateBackup(triggerType int) (*models.SystemBackupRecord, error) {
	backupMu.Lock()
	defer backupMu.Unlock()
	return s.createBackup(triggerType)
}

// createBackup 是调用方已持有 backupMu 时的内部实现。
func (s *SystemBackupService) createBackup(triggerType int) (*models.SystemBackupRecord, error) {
	if err := os.MkdirAll(backupRoot, 0750); err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "创建备份目录失败", err)
	}

	fileName := uniqueBackupFileName()
	relPath := time.Now().Format("200601") + "/" + fileName
	filePath, err := resolveBackupPath(relPath)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(filePath), 0750); err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "创建月份备份目录失败", err)
	}
	// 先写临时文件，全部导出成功后再改名，避免留下半截备份被误用于恢复
	tmpPath := filePath + ".tmp"
	out, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "创建备份文件失败", err)
	}
	exportErr := exportSQL(global.DB, out)
	closeErr := out.Close()
	if exportErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		cause := exportErr
		if cause == nil {
			cause = closeErr
		}
		msg := cause.Error()
		if _, recordErr := s.saveBackupRecord(fileName, filepath.ToSlash(relPath), 0, 2, triggerType, msg); recordErr != nil {
			global.Log.Errorf("写入失败备份记录失败: %v", recordErr)
		}
		return nil, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "备份失败: "+msg, cause)
	}

	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "备份文件落盘失败", err)
	}
	info, err := os.Stat(filePath)
	if err != nil {
		_ = os.Remove(filePath)
		return nil, res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "读取备份文件信息失败", err)
	}

	record, err := s.saveBackupRecord(fileName, filepath.ToSlash(relPath), info.Size(), 1, triggerType, backupSuccessMessage(triggerType))
	if err != nil {
		if removeErr := os.Remove(filePath); removeErr != nil {
			global.Log.Errorf("备份记录写入失败后清理文件失败: %v", removeErr)
		}
		return nil, err
	}
	return record, nil
}

// DeleteBackup 删除备份记录与文件（严格校验文件名防路径穿越）
func (s *SystemBackupService) DeleteBackup(id uint) error {
	backupMu.Lock()
	defer backupMu.Unlock()

	var record models.SystemBackupRecord
	if err := global.DB.First(&record, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	path, err := resolveBackupPath(record.FilePath)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "删除备份文件失败", err)
	}
	if err := global.DB.Delete(&record).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return nil
}

// GetBackupFile 下载前校验记录与文件
func (s *SystemBackupService) GetBackupFile(id uint) (*models.SystemBackupRecord, string, error) {
	var record models.SystemBackupRecord
	if err := global.DB.First(&record, id).Error; err != nil {
		return nil, "", res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if record.Status != 1 {
		return nil, "", res.NewAppError(res.ErrorCodeBusinessError, "失败的备份记录不可下载")
	}
	path, err := resolveBackupPath(record.FilePath)
	if err != nil {
		return nil, "", err
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return nil, "", res.NewAppError(res.ErrorCodeNotFound, "备份文件不存在")
	}
	return &record, path, nil
}

// RestoreBackup 危险操作：恢复前自动对当前库做一份安全备份（便于误操作回滚），
// 然后校验目标文件并按语句逐条在单连接上执行。
// 注意 MySQL 限制：DDL 语句（CREATE/DROP TABLE 等）会隐式提交，无法整体事务回滚，
// 因此出错即中止并返回已执行语句位置与错误，绝不假装成功；单实例维护窗口执行。
func (s *SystemBackupService) RestoreBackup(id uint) error {
	backupMu.Lock()
	defer backupMu.Unlock()

	var record models.SystemBackupRecord
	if err := global.DB.First(&record, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if record.Status != 1 {
		return res.NewAppError(res.ErrorCodeBusinessError, "失败的备份记录不可用于恢复")
	}
	path, err := resolveBackupPath(record.FilePath)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return res.NewAppError(res.ErrorCodeBusinessError, "目标备份文件不存在或不可读")
	}
	hasStatements, scanErr := hasSQLStatements(file)
	_ = file.Close()
	if scanErr != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeBusinessError, "备份文件解析失败", scanErr)
	}
	if !hasStatements {
		return res.NewAppError(res.ErrorCodeBusinessError, "目标备份文件不含可执行 SQL")
	}

	// 1. 恢复前自动安全备份
	safetyRecord, err := s.createBackup(3)
	if err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "恢复前安全备份失败，已中止恢复", err)
	}

	// 2. 单连接执行恢复（MySQL 临时关外键检查；DDL 隐式提交限制见注释）
	statementCount := 0
	restoreErr := global.DB.Connection(func(tx *gorm.DB) (err error) {
		isMySQL := tx.Dialector.Name() == "mysql"
		if isMySQL {
			if err := tx.Exec("SET FOREIGN_KEY_CHECKS=0").Error; err != nil {
				return err
			}
			defer func() {
				if resetErr := tx.Exec("SET FOREIGN_KEY_CHECKS=1").Error; resetErr != nil && err == nil {
					err = fmt.Errorf("恢复外键检查失败: %w", resetErr)
				}
			}()
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		return streamSQLStatements(file, func(stmt string) error {
			statementCount++
			if err := tx.Exec(stmt).Error; err != nil {
				return fmt.Errorf("第 %d 条语句执行失败: %v", statementCount, err)
			}
			return nil
		})
	})

	// 全量恢复会重建备份记录表，目标备份与安全备份记录都要补回；已存在时保持原记录。
	recordErr := errors.Join(ensureBackupRecord(&record), ensureBackupRecord(safetyRecord))
	if recordErr != nil {
		if restoreErr != nil {
			return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "恢复失败，且备份记录重建失败", errors.Join(restoreErr, recordErr))
		}
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "数据库已恢复，但备份记录重建失败", recordErr)
	}
	if restoreErr != nil {
		global.Log.Errorf("备份恢复失败(record=%d): %v", record.ID, restoreErr)
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "恢复失败: "+restoreErr.Error(), restoreErr)
	}
	if err := refreshRuntimeAfterRestore(); err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeInternalServer, "数据库已恢复，但运行时状态刷新失败，请重启服务", err)
	}
	global.Log.Warnf("数据库已从备份 %s 恢复（共 %d 条语句）", record.FileName, statementCount)
	return nil
}

func ensureBackupRecord(record *models.SystemBackupRecord) error {
	record.ID = 0
	return global.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(record).Error
}

func refreshRuntimeAfterRestore() error {
	invalidateConfigCache()
	invalidateDictCache()
	util.ClearRoleNameCache()

	var refreshErrors []error
	if global.Casbin != nil {
		if err := global.Casbin.LoadPolicy(); err != nil {
			refreshErrors = append(refreshErrors, fmt.Errorf("重载Casbin策略失败: %w", err))
		}
	}
	if err := (&SystemTaskService{}).ReloadTasks(); err != nil {
		refreshErrors = append(refreshErrors, fmt.Errorf("重载定时任务失败: %w", err))
	}
	return errors.Join(refreshErrors...)
}

func (s *SystemBackupService) saveBackupRecord(fileName, filePath string, size int64, status, triggerType int, msg string) (*models.SystemBackupRecord, error) {
	record := models.SystemBackupRecord{
		FileName: fileName, FilePath: filePath, FileSize: size,
		Status: status, Message: msg, TriggerType: triggerType,
		CreatedAt: models.LocalTime(time.Now()),
	}
	if err := global.DB.Create(&record).Error; err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeDBError, "写入备份记录失败", err)
	}
	return &record, nil
}

func uniqueBackupFileName() string {
	base := time.Now().Format("backup_20060102_150405")
	for i := 0; ; i++ {
		name := base + ".sql"
		if i > 0 {
			name = fmt.Sprintf("%s_%d.sql", base, i)
		}
		var count int64
		global.DB.Model(&models.SystemBackupRecord{}).Where("file_name = ?", name).Count(&count)
		if _, err := os.Stat(filepath.Join(backupRoot, time.Now().Format("200601"), name)); count == 0 && os.IsNotExist(err) {
			return name
		}
	}
}

// ==================== 纯 Go SQL 导出 ====================

// exportSQL 在单连接只读快照中导出，避免在线写入造成表间数据不一致。
func exportSQL(db *gorm.DB, w io.Writer) error {
	return db.Connection(func(conn *gorm.DB) error {
		if conn.Dialector.Name() == "mysql" {
			if err := conn.Exec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ").Error; err != nil {
				return fmt.Errorf("设置备份事务隔离级别失败: %w", err)
			}
			if err := conn.Exec("START TRANSACTION WITH CONSISTENT SNAPSHOT").Error; err != nil {
				return fmt.Errorf("开启备份一致性快照失败: %w", err)
			}
			defer func() { _ = conn.Exec("ROLLBACK").Error }()
			return exportSQLFromDB(conn, w)
		}

		tx := conn.Begin()
		if tx.Error != nil {
			return fmt.Errorf("开启备份只读事务失败: %w", tx.Error)
		}
		defer func() { _ = tx.Rollback().Error }()
		return exportSQLFromDB(tx, w)
	})
}

// backupExportWriter 保留第一次写入错误，防止截断文件被当成成功备份。
type backupExportWriter struct {
	writer io.Writer
	err    error
}

func (w *backupExportWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.err = err
	}
	return n, err
}

// exportSQLFromDB 纯 Go 导出全库结构与数据（不依赖 mysqldump CLI，Docker alpine 可直接用）。
// 同时支持 MySQL 与 sqlite（测试环境走同一套导出逻辑）
func exportSQLFromDB(db *gorm.DB, w io.Writer) error {
	writer := &backupExportWriter{writer: w}
	dialect := db.Dialector.Name()
	var listSQL string
	switch dialect {
	case "mysql":
		// 用 information_schema 取单列（SHOW FULL TABLES 返回 表名+Table_type 两列，
		// 且列名随库名动态变化，Scan(&[]string) 会报 destination not a pointer）
		listSQL = "SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME"
	case "sqlite":
		listSQL = "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
	default:
		return fmt.Errorf("不支持的导出数据库类型: %s", dialect)
	}

	// 表名列表：MySQL SHOW 的列名是动态的 Tables_in_<db>，GORM Scan(&[]string)
	// 无法按列名映射（报 destination not a pointer），必须手动逐行 Scan
	tables, err := scanSingleColumnStrings(db, listSQL)
	if err != nil {
		return fmt.Errorf("查询表列表失败: %w", err)
	}

	fmt.Fprintf(writer, "-- go-vue-admin pure-Go SQL backup (%s)\n-- generated at %s\n\n", dialect, time.Now().Format(time.RFC3339))
	if dialect == "mysql" {
		fmt.Fprintln(writer, "SET NAMES utf8mb4;")
	}
	if writer.err != nil {
		return fmt.Errorf("写入备份头失败: %w", writer.err)
	}

	for _, table := range tables {
		var ddl string
		if dialect == "mysql" {
			// SHOW CREATE TABLE 固定返回两列（Table, Create Table），用 database/sql 的 Row.Scan
			// 直接接收（不走 GORM 结构体映射）；表名已做反引号转义
			row := db.Raw(fmt.Sprintf("SHOW CREATE TABLE `%s`", escapeIdent(table))).Row()
			var tblName string
			if err := row.Scan(&tblName, &ddl); err != nil {
				return fmt.Errorf("读取表 %s 建表语句失败: %w", table, err)
			}
		} else {
			vals, err := scanSingleColumnStrings(db,
				"SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?", table)
			if err != nil {
				return err
			}
			if len(vals) == 0 {
				return fmt.Errorf("表 %s 无建表语句", table)
			}
			ddl = vals[0]
		}
		fmt.Fprintf(writer, "\n-- table: %s\nDROP TABLE IF EXISTS %s;\n%s;\n\n", table, quoteIdent(table, dialect), strings.TrimSpace(ddl))
		if writer.err != nil {
			return fmt.Errorf("写入表 %s 结构失败: %w", table, writer.err)
		}
		if dialect == "sqlite" {
			indexes, err := scanSingleColumnStrings(db,
				"SELECT sql FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL", table)
			if err != nil {
				return fmt.Errorf("读取表 %s 索引失败: %w", table, err)
			}
			for _, indexDDL := range indexes {
				fmt.Fprintf(writer, "%s;\n\n", strings.TrimSpace(indexDDL))
				if writer.err != nil {
					return fmt.Errorf("写入表 %s 索引失败: %w", table, writer.err)
				}
			}
		}
		if err := exportTableData(db, writer, table, dialect); err != nil {
			return err
		}
	}
	return nil
}

// scanSingleColumnStrings 手动逐行读取单列字符串结果（兼容 SHOW 动态列名）
func scanSingleColumnStrings(db *gorm.DB, query string, args ...interface{}) ([]string, error) {
	rows, err := db.Raw(query, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var val sql.NullString
		if err := rows.Scan(&val); err != nil {
			return nil, err
		}
		out = append(out, val.String)
	}
	return out, rows.Err()
}

// exportTableData 分批 SELECT 导出 INSERT 语句（每批 500 行）
func exportTableData(db *gorm.DB, w *backupExportWriter, table, dialect string) error {
	orderColumns, err := tableOrderColumns(db, table, dialect)
	if err != nil {
		return fmt.Errorf("读取表 %s 排序字段失败: %w", table, err)
	}
	quotedOrderColumns := make([]string, len(orderColumns))
	for i, column := range orderColumns {
		quotedOrderColumns[i] = quoteIdent(column, dialect)
	}

	const batchSize = 500
	for offset := 0; ; offset += batchSize {
		rows, err := db.Raw(fmt.Sprintf("SELECT * FROM %s ORDER BY %s LIMIT ? OFFSET ?",
			quoteIdent(table, dialect), strings.Join(quotedOrderColumns, ", ")), batchSize, offset).Rows()
		if err != nil {
			return err
		}
		cols, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return err
		}

		count := 0
		for rows.Next() {
			if count == 0 {
				quotedCols := make([]string, len(cols))
				for i, c := range cols {
					quotedCols[i] = quoteIdent(c, dialect)
				}
				fmt.Fprintf(w, "INSERT INTO %s (%s) VALUES ", quoteIdent(table, dialect), strings.Join(quotedCols, ", "))
			} else {
				fmt.Fprint(w, ", ")
			}
			vals := make([]interface{}, len(cols))
			ptrs := make([]interface{}, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				_ = rows.Close()
				return err
			}
			formatted := make([]string, len(vals))
			for i, v := range vals {
				formatted[i] = formatSQLValue(v, dialect)
			}
			fmt.Fprintf(w, "(%s)", strings.Join(formatted, ", "))
			count++
		}
		rowsErr := rows.Err()
		_ = rows.Close()
		if rowsErr != nil {
			return rowsErr
		}
		if count > 0 {
			fmt.Fprintln(w, ";")
		}
		if w.err != nil {
			return fmt.Errorf("写入表 %s 数据失败: %w", table, w.err)
		}
		if count < batchSize {
			return nil
		}
	}
}

// tableOrderColumns 优先使用主键保证跨批顺序；无主键表退化为全字段排序。
func tableOrderColumns(db *gorm.DB, table, dialect string) ([]string, error) {
	if dialect == "mysql" {
		columns, err := scanSingleColumnStrings(db, `SELECT COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND CONSTRAINT_NAME = 'PRIMARY'
			ORDER BY ORDINAL_POSITION`, table)
		if err != nil || len(columns) > 0 {
			return columns, err
		}
		return scanSingleColumnStrings(db, `SELECT COLUMN_NAME FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, table)
	}

	type sqliteColumn struct {
		Name string `gorm:"column:name"`
		PK   int    `gorm:"column:pk"`
	}
	var columns []sqliteColumn
	if err := db.Raw(fmt.Sprintf("PRAGMA table_info(%s)", quoteIdent(table, dialect))).Scan(&columns).Error; err != nil {
		return nil, err
	}
	allColumns := make([]string, 0, len(columns))
	for _, column := range columns {
		allColumns = append(allColumns, column.Name)
	}
	primaryColumns := make([]string, 0, len(columns))
	for pk := 1; pk <= len(columns); pk++ {
		for _, column := range columns {
			if column.PK == pk {
				primaryColumns = append(primaryColumns, column.Name)
			}
		}
	}
	if len(primaryColumns) > 0 {
		return primaryColumns, nil
	}
	return allColumns, nil
}

func quoteIdent(name, dialect string) string {
	if dialect == "mysql" {
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func escapeIdent(name string) string { return strings.ReplaceAll(name, "`", "``") }

var mysqlStringEscaper = strings.NewReplacer(
	"\\", "\\\\",
	"'", "''",
	"\x00", "\\0",
	"\n", "\\n",
	"\r", "\\r",
	"\x1a", "\\Z",
)

// formatSQLValue 按目标方言转义字面量；字节串使用十六进制，避免编码与二进制内容破坏 SQL。
func formatSQLValue(v interface{}, dialect string) string {
	quoteString := func(value string) string {
		if dialect == "mysql" {
			value = mysqlStringEscaper.Replace(value)
		} else {
			value = strings.ReplaceAll(value, "'", "''")
		}
		return "'" + value + "'"
	}

	switch val := v.(type) {
	case nil:
		return "NULL"
	case bool:
		if val {
			return "1"
		}
		return "0"
	case int64:
		return fmt.Sprintf("%d", val)
	case float64:
		return fmt.Sprintf("%g", val)
	case time.Time:
		return quoteString(val.Format("2006-01-02 15:04:05.999999"))
	case []byte:
		return fmt.Sprintf("X'%x'", val)
	case string:
		return quoteString(val)
	default:
		return quoteString(fmt.Sprintf("%v", val))
	}
}

const maxSQLStatementSize = 64 << 20

// streamSQLStatements 逐语句解析并回调，内存只保留当前语句，适用于大 SQL 文件恢复。
func streamSQLStatements(r io.Reader, fn func(string) error) error {
	reader := bufio.NewReader(r)
	var buf strings.Builder
	inSingle := false
	inBacktick := false

	writeByte := func(ch byte) error {
		if buf.Len() >= maxSQLStatementSize {
			return fmt.Errorf("单条 SQL 语句超过 %d MB 上限", maxSQLStatementSize/(1<<20))
		}
		return buf.WriteByte(ch)
	}
	emit := func() error {
		stmt := strings.TrimSpace(buf.String())
		buf.Reset()
		if stmt == "" {
			return nil
		}
		return fn(stmt)
	}
	peek := func() byte {
		values, _ := reader.Peek(1)
		if len(values) == 0 {
			return 0
		}
		return values[0]
	}

	for {
		ch, err := reader.ReadByte()
		if err == io.EOF {
			return emit()
		}
		if err != nil {
			return err
		}

		if !inSingle && !inBacktick && ch == '-' && peek() == '-' {
			for {
				ch, err = reader.ReadByte()
				if err == io.EOF {
					return emit()
				}
				if err != nil {
					return err
				}
				if ch == '\n' {
					break
				}
			}
			continue
		}

		if inSingle {
			if err := writeByte(ch); err != nil {
				return err
			}
			if ch == '\'' {
				if peek() == '\'' {
					_, _ = reader.ReadByte()
					if err := writeByte('\''); err != nil {
						return err
					}
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inBacktick {
			if err := writeByte(ch); err != nil {
				return err
			}
			if ch == '`' {
				if peek() == '`' {
					_, _ = reader.ReadByte()
					if err := writeByte('`'); err != nil {
						return err
					}
				} else {
					inBacktick = false
				}
			}
			continue
		}

		switch ch {
		case '\'':
			inSingle = true
			if err := writeByte(ch); err != nil {
				return err
			}
		case '`':
			inBacktick = true
			if err := writeByte(ch); err != nil {
				return err
			}
		case ';':
			if err := emit(); err != nil {
				return err
			}
		default:
			if err := writeByte(ch); err != nil {
				return err
			}
		}
	}
}

func splitSQLStatements(content string) []string {
	statements := make([]string, 0)
	_ = streamSQLStatements(strings.NewReader(content), func(stmt string) error {
		statements = append(statements, stmt)
		return nil
	})
	return statements
}

var errStopSQLScan = errors.New("stop SQL scan")

func hasSQLStatements(r io.Reader) (bool, error) {
	found := false
	err := streamSQLStatements(r, func(string) error {
		found = true
		return errStopSQLScan
	})
	if errors.Is(err, errStopSQLScan) {
		return true, nil
	}
	return found, err
}
