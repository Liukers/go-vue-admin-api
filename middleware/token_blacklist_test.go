package middleware

import (
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupBlacklistDB 用 sqlite 内存库替代全局依赖，并建出与生产一致的 blacklist 表结构
// （生产建表语句是 MySQL 方言，不能直接跑在 sqlite 上，此处用等价 DDL）
func setupBlacklistDB(t *testing.T) *gorm.DB {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	// 每个测试用独立的共享内存库，避免跨用例的表/数据残留
	dsn := "file:" + strings.NewReplacer("/", "_", " ", "_").Replace(t.Name()) + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db

	createSQL := `
	CREATE TABLE token_blacklist (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		token VARCHAR(512) NOT NULL UNIQUE,
		token_type VARCHAR(32) NOT NULL DEFAULT 'access',
		user_id INTEGER DEFAULT 0,
		expires_at DATETIME NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`
	if err := db.Exec(createSQL).Error; err != nil {
		t.Fatalf("建表失败: %v", err)
	}

	blacklistTableReady.Store(true)
	t.Cleanup(func() {
		blacklistTableReady.Store(false)
		global.DB = nil
	})
	return db
}

// insertBlacklist sqlite 方言的等价写入（生产代码用 MySQL 的 INSERT IGNORE，sqlite 不支持该语法）
func insertBlacklist(t *testing.T, token, tokenType string, userID uint, expiresAt time.Time) {
	t.Helper()
	err := global.DB.Exec(
		"INSERT OR IGNORE INTO token_blacklist (token, token_type, user_id, expires_at) VALUES (?, ?, ?, ?)",
		token, tokenType, userID, expiresAt,
	).Error
	if err != nil {
		t.Fatalf("造数据失败: %v", err)
	}
}

func TestAddToBlacklistAndCheck(t *testing.T) {
	setupBlacklistDB(t)
	tb := &TokenBlacklist{}

	mustBlacklisted := func(token string) bool {
		t.Helper()
		got, err := tb.IsBlacklisted(token)
		if err != nil {
			t.Fatalf("查询黑名单失败: %v", err)
		}
		return got
	}

	if mustBlacklisted("token-a") {
		t.Fatal("初始不应命中任何token")
	}

	expires := time.Now().Add(time.Hour)
	insertBlacklist(t, "token-a", "access", 0, expires)
	if !mustBlacklisted("token-a") {
		t.Error("加入黑名单后应命中")
	}
	if mustBlacklisted("token-b") {
		t.Error("未加入的token不应命中")
	}
}

func TestIsBlacklistedDBError(t *testing.T) {
	db := setupBlacklistDB(t)
	tb := &TokenBlacklist{}

	// 表被删除后查询出错：必须返回 error 由调用方 fail-close 拒绝，
	// 静默放行会让被注销的 token 在故障窗口内复活
	if err := db.Exec("DROP TABLE token_blacklist").Error; err != nil {
		t.Fatalf("删表失败: %v", err)
	}
	if _, err := tb.IsBlacklisted("any-token"); err == nil {
		t.Error("查询出错时应返回 error（fail-close）")
	}

	// 表未初始化同样返回 error
	blacklistTableReady.Store(false)
	if _, err := tb.IsBlacklisted("any-token"); err == nil {
		t.Error("黑名单表未初始化应返回 error")
	}
}

func TestAddToBlacklistRequiresInit(t *testing.T) {
	setupBlacklistDB(t)
	blacklistTableReady.Store(false)

	tb := &TokenBlacklist{}
	if err := tb.AddToBlacklist("t", time.Now().Add(time.Hour)); err == nil {
		t.Error("黑名单表未初始化时应报错")
	}
}

// setupBlacklistMock 用 sqlmock 拦截驱动，验证生产代码发出的 SQL 本身
func setupBlacklistMock(t *testing.T) sqlmock.Sqlmock {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("创建sqlmock失败: %v", err)
	}
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开gorm失败: %v", err)
	}
	global.DB = db

	blacklistTableReady.Store(true)
	t.Cleanup(func() {
		blacklistTableReady.Store(false)
		global.DB = nil
		sqlDB.Close()
	})
	return mock
}

func TestAddToBlacklistEmitsIdempotentInsert(t *testing.T) {
	mock := setupBlacklistMock(t)
	tb := &TokenBlacklist{}

	// GORM Create 默认包事务；OnConflict(DoNothing) 在 MySQL 方言下生成
	// ON DUPLICATE KEY UPDATE 主键=主键（等价 INSERT IGNORE 的幂等语义）
	expires := time.Now().Add(time.Hour)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `token_blacklist` .+ ON DUPLICATE KEY UPDATE").
		WithArgs("tok-a", "access", uint(0), expires).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := tb.AddToBlacklist("tok-a", expires); err != nil {
		t.Fatalf("AddToBlacklist 失败: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("SQL与预期不符: %v", err)
	}
}

func TestAddToBlacklistWithTypeEmitsIdempotentInsert(t *testing.T) {
	mock := setupBlacklistMock(t)
	tb := &TokenBlacklist{}

	expires := time.Now().Add(2 * time.Hour)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `token_blacklist` .+ ON DUPLICATE KEY UPDATE").
		WithArgs("tok-r", "refresh", uint(7), expires).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := tb.AddToBlacklistWithType("tok-r", "refresh", 7, expires); err != nil {
		t.Fatalf("AddToBlacklistWithType 失败: %v", err)
	}
	// 空 tokenType 应回落为 access
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `token_blacklist` .+ ON DUPLICATE KEY UPDATE").
		WithArgs("tok-default", "access", uint(0), expires).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if err := tb.AddToBlacklistWithType("tok-default", "", 0, expires); err != nil {
		t.Fatalf("空tokenType应回落为access, 实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("SQL与预期不符: %v", err)
	}
}

func TestAddToBlacklistPropagatesDBError(t *testing.T) {
	mock := setupBlacklistMock(t)
	tb := &TokenBlacklist{}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `token_blacklist`").
		WillReturnError(errors.New("db connection lost"))
	mock.ExpectRollback()

	if err := tb.AddToBlacklist("tok-err", time.Now()); err == nil {
		t.Error("数据库错误应向上传播")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("SQL与预期不符: %v", err)
	}
}

func TestCleanupExpired(t *testing.T) {
	setupBlacklistDB(t)
	tb := &TokenBlacklist{}

	old := time.Now().Add(-25 * time.Hour) // 超出 24h 保留期
	fresh := time.Now().Add(time.Hour)
	insertBlacklist(t, "expired-token", "access", 0, old)
	insertBlacklist(t, "fresh-token", "access", 0, fresh)

	if err := tb.CleanupExpired(); err != nil {
		t.Fatalf("清理失败: %v", err)
	}

	if got, _ := tb.IsBlacklisted("expired-token"); got {
		t.Error("超期记录应被清理")
	}
	if got, _ := tb.IsBlacklisted("fresh-token"); !got {
		t.Error("未超期记录不应被清理")
	}
}

func TestInvalidateUserTokens(t *testing.T) {
	db := setupBlacklistDB(t)

	// 建用户表并插入一个密码版本为 0 的用户
	if err := db.AutoMigrate(&models.SystemUser{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	user := models.SystemUser{Username: "kickme", Password: "x", PasswordVersion: 0}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}

	// 先给该用户留一条黑名单记录，验证踢出后会顺带清理
	insertBlacklist(t, "old-token", "access", user.ID, time.Now().Add(time.Hour))

	if err := InvalidateUserTokens(user.ID); err != nil {
		t.Fatalf("踢人下线失败: %v", err)
	}

	var version int
	db.Raw("SELECT password_version FROM system_user WHERE id = ?", user.ID).Scan(&version)
	if version != 1 {
		t.Errorf("password_version = %d, 期望 1（递增后旧token全部失效）", version)
	}

	var cnt int64
	db.Raw("SELECT COUNT(*) FROM token_blacklist WHERE user_id = ?", user.ID).Scan(&cnt)
	if cnt != 0 {
		t.Errorf("踢出后黑名单残留 %d 条, 期望 0", cnt)
	}
}

func TestInvalidateUserTokensNotExist(t *testing.T) {
	db := setupBlacklistDB(t)

	if err := db.AutoMigrate(&models.SystemUser{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	// 用户不存在时不应报错（仅告警），保持幂等可重入
	if err := InvalidateUserTokens(999999); err != nil {
		t.Errorf("踢不存在用户不应报错: %v", err)
	}
}

func TestInvalidateUserTokensWithoutBlacklistTable(t *testing.T) {
	// 黑名单表未就绪（blacklistTableReady=false）时踢人仍应生效：
	// 主操作是递增 system_user.password_version，与黑名单表无关
	db := setupBlacklistDB(t)
	blacklistTableReady.Store(false)

	if err := db.AutoMigrate(&models.SystemUser{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	user := models.SystemUser{Username: "kick_no_table", Password: "x", PasswordVersion: 0}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}

	if err := InvalidateUserTokens(user.ID); err != nil {
		t.Fatalf("黑名单表未就绪时踢人不应报错: %v", err)
	}
	var version int
	db.Raw("SELECT password_version FROM system_user WHERE id = ?", user.ID).Scan(&version)
	if version != 1 {
		t.Errorf("password_version = %d, 期望 1", version)
	}
}

func TestBlacklistMiddlewareFailClose(t *testing.T) {
	db := setupBlacklistDB(t)

	// 表被删除（查询故障）→ 中间件必须拒绝（500），不放行
	if err := db.Exec("DROP TABLE token_blacklist").Error; err != nil {
		t.Fatalf("删表失败: %v", err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/system/users", nil)
	c.Request.Header.Set("Authorization", "Bearer some-token")

	TokenBlacklistMiddleware()(c)
	if !c.IsAborted() {
		t.Error("黑名单查询故障时中间件应中止请求（fail-close）")
	}
}
