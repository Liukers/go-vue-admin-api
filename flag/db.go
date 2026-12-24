package flag

import (
	"fmt"
	"go-vue-admin/core"
	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	servicesv1 "go-vue-admin/services/v1"
	"go-vue-admin/util"

	"gorm.io/gorm"
)

// migrateModels 全部业务模型清单（AutoMigrate 建表与 ResetDB 删表共用，
// 单一维护点——新增模型只改这里，防止两处清单漂移导致 reset 后残留旧表）
var migrateModels = []interface{}{
	&models.SystemUser{},
	&models.SystemRole{},
	&models.SystemRoleMenu{},
	&models.SystemMenu{},
	&models.SystemSetting{},
	&models.OperationLog{},
	&models.LoginLog{},
	&models.SystemLoginSession{},
	&models.SystemConfig{},
	&models.SystemDictType{},
	&models.SystemDictData{},
	&models.DemoArticle{},
	&models.SystemScheduledTask{},
	&models.SystemScheduledTaskLog{},
	&models.SystemBackupRecord{},
	&models.SystemNotice{},
	&models.SystemNoticeRead{},
}

// ResetAdminPassword 重置管理员密码为 admin123
func ResetAdminPassword() {
	db := global.DB
	if db == nil {
		fmt.Println("数据库连接失败")
		return
	}

	// 查找管理员账号
	var user models.SystemUser
	if err := db.Where("username = ?", "admin").First(&user).Error; err != nil {
		fmt.Println("未找到管理员账号(admin)")
		return
	}

	// 生成新密码哈希
	newPassword := "admin123"
	hash := util.BcryptHash(newPassword)

	// 更新密码并递增密码版本号，使该账号已签发的 token 全部失效
	if err := db.Model(&user).Updates(map[string]interface{}{
		"password":         hash,
		"password_version": user.PasswordVersion + 1,
	}).Error; err != nil {
		fmt.Printf("密码重置失败: %v\n", err)
		return
	}

	// 旧 token 已全部失效，级联清理会话避免"幽灵在线"（best-effort）
	servicesv1.CascadeDeleteUserSessions(user.ID)

	fmt.Println("✅ 管理员密码已重置为: admin123")
}

// ResetDB 重置数据库（删除所有表并重新创建）
func ResetDB() {
	fmt.Println("⚠️  警告: 即将删除所有数据表并重新初始化！")
	fmt.Println("开始重置数据库...")

	db := global.DB
	if db == nil {
		fmt.Println("数据库连接失败")
		return
	}

	if err := dropAllTables(db); err != nil {
		global.Log.Errorf("删除数据表失败，已中止重置（未执行重建）: %v", err)
		return
	}

	fmt.Println("所有数据表已删除")

	// 重新初始化
	MigrateDB()
}

// dropAllTables 删除全部业务表（模型清单与 MigrateDB 共用 migrateModels）
// 固定单连接执行：FOREIGN_KEY_CHECKS 是会话级变量，若用连接池跨连接执行，
// 恢复语句可能落到另一条连接上，污染连接池。任一删表失败立即中止返回错误
func dropAllTables(db *gorm.DB) error {
	return db.Connection(func(tx *gorm.DB) error {
		// SET FOREIGN_KEY_CHECKS 是 MySQL 语法；sqlite 等测试库不支持，
		// 按驱动类型跳过（sqlite 默认不强制外键，倒序删表已足够）
		isMySQL := tx.Dialector.Name() != "sqlite"
		if isMySQL {
			if err := tx.Exec("SET FOREIGN_KEY_CHECKS=0").Error; err != nil {
				return fmt.Errorf("关闭外键检查失败: %w", err)
			}
			// 确保同连接恢复，即使中途出错也恢复，不污染连接池
			defer func() {
				if err := tx.Exec("SET FOREIGN_KEY_CHECKS=1").Error; err != nil {
					global.Log.Errorf("恢复外键检查失败: %v", err)
				}
			}()
		}

		for i := len(migrateModels) - 1; i >= 0; i-- {
			if err := tx.Migrator().DropTable(migrateModels[i]); err != nil {
				return fmt.Errorf("删除表 %T 失败: %w", migrateModels[i], err)
			}
		}
		// 非模型管理的表：token 黑名单（启动时裸 SQL 建表）与 Casbin 规则表
		if err := tx.Migrator().DropTable("token_blacklist"); err != nil {
			return fmt.Errorf("删除 token_blacklist 失败: %w", err)
		}
		if err := tx.Migrator().DropTable("casbin_rule"); err != nil {
			return fmt.Errorf("删除 casbin_rule 失败: %w", err)
		}
		return nil
	})
}

// MigrateDB 数据库迁移
func MigrateDB() {
	fmt.Println("开始初始化数据库...")

	db := global.DB
	if db == nil {
		fmt.Println("数据库连接失败")
		return
	}

	// 设置数据库字符集为 utf8mb4
	db.Exec("SET NAMES utf8mb4")
	db.Exec("SET CHARACTER SET utf8mb4")
	db.Exec("SET character_set_connection=utf8mb4")

	// 自动迁移表结构（模型清单与 ResetDB 共用，见 migrateModels）
	err := db.AutoMigrate(migrateModels...)
	if err != nil {
		fmt.Printf("数据库迁移失败: %v\n", err)
		return
	}

	// 旧库 username 唯一索引残留会拦截软删重建同名用户，显式降级（原因见函数文档）
	downgradeUsernameUniqueIndex()

	// 修复表字符集
	fixCharset()

	fmt.Println("数据库迁移完成")

	// 内置参数配置键迁移（从 system_setting 平移老库配置，幂等）
	if err := servicesv1.EnsureBuiltinConfigs(db); err != nil {
		fmt.Printf("内置配置键迁移失败: %v\n", err)
	}

	// 内置数据字典种子（幂等）
	if err := servicesv1.EnsureBuiltinDicts(db); err != nil {
		fmt.Printf("内置字典迁移失败: %v\n", err)
	}

	// 初始化基础数据
	initBaseData()

	fmt.Println("数据库初始化完成")
}

// downgradeUsernameUniqueIndex 将 system_user 表 username 列上残留的唯一索引降级为普通索引
// GORM AutoMigrate 只增不删索引，models 中 username 已从 uniqueIndex 改为 index 后，
// 旧库的唯一索引（GORM 命名 uk_system_user_username，或任何仅覆盖 username 列的唯一索引）
// 仍会拦截软删除后重建同名用户（duplicate entry），这里显式 DROP 后重建为普通索引。
// 只处理列集合恰好为 {username} 的唯一索引，绝不动其他唯一索引/联合索引/主键。
func downgradeUsernameUniqueIndex() {
	db := global.DB

	// 找出 system_user 表上所有"唯一且仅覆盖 username 一列"的索引
	type uniqueIndexRow struct {
		IndexName string
		ColumnCnt int
		OtherCnt  int
	}
	var rows []uniqueIndexRow
	err := db.Raw(`
		SELECT INDEX_NAME, COUNT(*) AS column_cnt, SUM(COLUMN_NAME != 'username') AS other_cnt
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'system_user' AND NON_UNIQUE = 0
		GROUP BY INDEX_NAME
		HAVING column_cnt = 1 AND other_cnt = 0
	`).Scan(&rows).Error
	if err != nil {
		global.Log.Warnf("检查 username 唯一索引失败（跳过降级，软删除重建同名用户可能报唯一冲突）: %v", err)
		return
	}

	if len(rows) == 0 {
		global.Log.Info("username 列无唯一索引残留，无需降级")
	} else {
		for _, row := range rows {
			global.Log.Infof("发现 username 唯一索引 %s，执行降级为普通索引...", row.IndexName)
			if err := db.Exec(fmt.Sprintf("ALTER TABLE system_user DROP INDEX %s", row.IndexName)).Error; err != nil {
				global.Log.Errorf("删除唯一索引 %s 失败: %v", row.IndexName, err)
				continue
			}
			global.Log.Infof("唯一索引 %s 已删除", row.IndexName)
		}
	}

	// 提示被跳过的联合唯一索引（包含 username 但还覆盖其他列），由人工确认，避免误删
	var skipped []string
	if err := db.Raw(`
		SELECT INDEX_NAME FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'system_user' AND NON_UNIQUE = 0
		  AND INDEX_NAME != 'PRIMARY' AND COLUMN_NAME = 'username'
		  AND INDEX_NAME NOT IN (
			  SELECT INDEX_NAME FROM information_schema.STATISTICS
			  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'system_user' AND NON_UNIQUE = 0
			  GROUP BY INDEX_NAME HAVING COUNT(*) = 1 AND SUM(COLUMN_NAME != 'username') = 0
		  )
		GROUP BY INDEX_NAME
	`).Scan(&skipped).Error; err != nil {
		global.Log.Warnf("检查 username 联合唯一索引失败: %v", err)
	}
	for _, name := range skipped {
		global.Log.Warnf("唯一索引 %s 同时包含 username 与其他列，为避免误删未自动处理；如确认需降级请手动执行", name)
	}

	// 确保降级后 username 上仍有普通索引（AutoMigrate 通常已建好 idx_system_user_username，这里兜底）
	var normalCnt int64
	if err := db.Raw(`
		SELECT COUNT(DISTINCT INDEX_NAME) FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'system_user'
		  AND COLUMN_NAME = 'username' AND NON_UNIQUE = 1
	`).Scan(&normalCnt).Error; err != nil {
		global.Log.Warnf("检查 username 普通索引失败: %v", err)
		return
	}
	if normalCnt == 0 {
		if err := db.Exec("ALTER TABLE system_user ADD INDEX idx_system_user_username (username)").Error; err != nil {
			global.Log.Warnf("重建 username 普通索引失败: %v", err)
		} else {
			global.Log.Info("已为 username 重建普通索引 idx_system_user_username")
		}
	}
	global.Log.Info("username 唯一索引降级完成")
}

// fixCharset 修复所有表的字符集为 utf8mb4
func fixCharset() {
	fmt.Println("开始修复表字符集...")
	db := global.DB
	tables := []string{
		"system_user",
		"system_role",
		"system_role_menu",
		"system_menu",
		"system_setting",
		"system_operation_log",
		"system_login_log",
	}

	for _, table := range tables {
		sql := fmt.Sprintf("ALTER TABLE %s CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", table)
		if err := db.Exec(sql).Error; err != nil {
			fmt.Printf("  修复表 %s 字符集失败: %v\n", table, err)
		} else {
			fmt.Printf("  表 %s 字符集已设置为 utf8mb4\n", table)
		}
	}

	// 修复长文本列字符集
	columns := []struct {
		table  string
		column string
		ctype  string
	}{
		{"system_operation_log", "response_data", "LONGTEXT"},
		{"system_operation_log", "request_data", "LONGTEXT"},
		{"system_operation_log", "error_message", "TEXT"},
		{"system_login_log", "message", "VARCHAR(255)"},
	}

	for _, col := range columns {
		sql := fmt.Sprintf("ALTER TABLE %s MODIFY %s %s CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
			col.table, col.column, col.ctype)
		if err := db.Exec(sql).Error; err != nil {
			fmt.Printf("  修复列 %s.%s 字符集失败: %v\n", col.table, col.column, err)
		} else {
			fmt.Printf("  列 %s.%s 字符集已设置为 utf8mb4\n", col.table, col.column)
		}
	}

	fmt.Println("表字符集修复完成")
}

// initBaseData 初始化基础数据
func initBaseData() {
	db := global.DB

	// 检查是否已存在角色数据
	var count int64
	db.Model(&models.SystemRole{}).Count(&count)
	if count > 0 {
		fmt.Println("基础数据已存在，跳过初始化")
		// 但菜单数据可能需要初始化（兼容旧数据）
		initMenuData()
		fmt.Println("正在同步所有角色的权限策略...")
		initCasbinPolicy()
		return
	}

	// 创建超级管理员角色
	adminRole := models.SystemRole{
		RoleName:    "超级管理员",
		RoleCode:    constants.RoleCodeAdmin,
		Description: "系统超级管理员，拥有所有权限",
		Status:      1,
		Sort:        0,
	}
	if err := db.Create(&adminRole).Error; err != nil {
		fmt.Printf("创建管理员角色失败: %v\n", err)
		return
	}

	// 创建普通用户角色
	userRole := models.SystemRole{
		RoleName:    "普通用户",
		RoleCode:    "user",
		Description: "普通用户角色",
		Status:      1,
		Sort:        1,
	}
	if err := db.Create(&userRole).Error; err != nil {
		fmt.Printf("创建用户角色失败: %v\n", err)
		return
	}

	// 创建默认管理员账号
	adminUser := models.SystemUser{
		Username:    "admin",
		Password:    util.BcryptHash("admin123"),
		Nickname:    "管理员",
		Email:       "admin@go-vue-admin.com",
		Phone:       "13800138000",
		Status:      1,
		RoleID:      adminRole.ID,
		LastLoginIP: "",
		LastLoginAt: nil,
	}
	if err := db.Create(&adminUser).Error; err != nil {
		fmt.Printf("创建管理员账号失败: %v\n", err)
		return
	}

	fmt.Printf("基础数据初始化完成\n")
	fmt.Printf("管理员账号: admin, 密码: admin123\n")

	// 初始化菜单数据及权限
	initMenuData()

	// 初始化Casbin权限
	initCasbinPolicy()
}

// initMenuData 初始化菜单数据（目录/菜单/按钮，幂等，兼容老库升级补齐）
func initMenuData() {
	created, err := util.EnsureDefaultMenus(global.DB)
	if err != nil {
		fmt.Printf("初始化菜单数据失败: %v\n", err)
		return
	}
	if created > 0 {
		fmt.Printf("已创建 %d 个默认菜单/按钮\n", created)
	} else {
		fmt.Println("菜单数据已存在，无需创建")
	}
	fmt.Println("菜单数据初始化完成")
}

// initCasbinPolicy 初始化Casbin策略（按角色菜单为所有角色全量重建）
func initCasbinPolicy() {
	e, err := core.NewCasbinEnforcer()
	if err != nil {
		fmt.Printf("%v\n", err)
		return
	}
	if err := util.SyncAllRolesCasbinPolicies(e); err != nil {
		fmt.Printf("同步Casbin策略失败: %v\n", err)
		return
	}
	fmt.Println("Casbin权限初始化完成")
}
