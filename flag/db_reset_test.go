package flag

import (
	"testing"

	"go-vue-admin/global"

	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestDropAllTables 重置删除全部业务表（含 v2.x 新表与裸 SQL 表），
// 模型清单与 MigrateDB 共用 migrateModels，防止清单漂移残留旧表
func TestDropAllTables(t *testing.T) {
	log := logrus.New()
	global.Log = log
	global.Log.SetOutput(discard{})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	t.Cleanup(func() { global.DB = nil })

	// 建出全部业务表 + 裸 SQL 表
	if err := db.AutoMigrate(migrateModels...); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	if err := db.Exec("CREATE TABLE token_blacklist (id INTEGER PRIMARY KEY, token VARCHAR(512))").Error; err != nil {
		t.Fatalf("建黑名单表失败: %v", err)
	}
	if err := db.Exec("CREATE TABLE casbin_rule (id INTEGER PRIMARY KEY, ptype VARCHAR(8))").Error; err != nil {
		t.Fatalf("建casbin表失败: %v", err)
	}

	if err := dropAllTables(db); err != nil {
		t.Fatalf("正常重置不应报错: %v", err)
	}

	// 全部表（含 v2.x 新表）应不存在
	for _, m := range migrateModels {
		if db.Migrator().HasTable(m) {
			t.Errorf("表 %T 重置后仍存在", m)
		}
	}
	for _, name := range []string{"token_blacklist", "casbin_rule", "system_login_session", "system_config", "system_dict_type", "system_dict_data", "demo_article"} {
		if db.Migrator().HasTable(name) {
			t.Errorf("表 %s 重置后仍存在", name)
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// TestResetDBAbortsOnDropFailure 删表失败时必须中止，不得继续 MigrateDB
func TestResetDBAbortsOnDropFailure(t *testing.T) {
	global.Log.SetOutput(discard{})
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	global.DB = db
	t.Cleanup(func() { global.DB = nil })

	// 建一个名为 system_user 的视图：DROP TABLE 视图必失败（注入删表故障）
	if err := db.Exec("CREATE VIEW system_user AS SELECT 1 AS id").Error; err != nil {
		t.Fatalf("创建视图失败: %v", err)
	}

	// ResetDB 应在 dropAllTables 失败后中止，不进入重建（重建会创建 admin 角色/账号）
	ResetDB()

	// system_user 仍是视图（未被重建为表），system_role 不存在 → 证明未继续迁移
	if db.Migrator().HasTable("system_role") {
		t.Error("删表失败时不应继续执行迁移重建")
	}
}
