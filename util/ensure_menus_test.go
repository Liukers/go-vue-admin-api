package util_test

import (
	"io"
	"strings"
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/util"

	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupMenuDB 准备菜单/角色/关联表，并预置一个旧版"删除用户"按钮（单 api_path），
// 用于验证 EnsureDefaultMenus 的幂等补齐与多路径合并
func setupMenuDB(t *testing.T) *gorm.DB {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)
	global.Log = log

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开sqlite失败: %v", err)
	}
	if err := db.AutoMigrate(&models.SystemMenu{}, &models.SystemRole{}, &models.SystemRoleMenu{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}

	// 旧库结构：用户管理菜单 + 单路径的删除按钮 + admin 角色
	userMenu := models.SystemMenu{MenuName: "用户管理", MenuType: 2, Path: "/system/user", Perm: "system:user:view", Status: 1, Visible: 1}
	if err := db.Create(&userMenu).Error; err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}
	oldDelete := models.SystemMenu{MenuName: "删除用户", MenuType: 3, ParentID: userMenu.ID,
		Perm: "system:user:delete", ApiPath: "/api/v1/system/users/:id", Method: "DELETE", Status: 1, Visible: 1}
	if err := db.Create(&oldDelete).Error; err != nil {
		t.Fatalf("创建按钮失败: %v", err)
	}
	adminRole := models.SystemRole{RoleName: "超级管理员", RoleCode: constants.RoleCodeAdmin, Status: 1}
	if err := db.Create(&adminRole).Error; err != nil {
		t.Fatalf("创建角色失败: %v", err)
	}
	return db
}

func TestEnsureDefaultMenusMergeAndIdempotent(t *testing.T) {
	db := setupMenuDB(t)

	// 第一次执行：应新建缺失的种子菜单，并把批量端点合并进旧的删除按钮
	if _, err := util.EnsureDefaultMenus(db); err != nil {
		t.Fatalf("第一次执行失败: %v", err)
	}

	var deleteBtn models.SystemMenu
	if err := db.Where("perm = ? AND menu_type = 3", "system:user:delete").First(&deleteBtn).Error; err != nil {
		t.Fatalf("查询删除按钮失败: %v", err)
	}
	paths := strings.Split(deleteBtn.ApiPath, ",")
	hasOld, hasBatch := false, false
	for _, p := range paths {
		if p == "/api/v1/system/users/:id" {
			hasOld = true
		}
		if p == "/api/v1/system/users/batch" {
			hasBatch = true
		}
	}
	if !hasOld || !hasBatch {
		t.Errorf("删除按钮 api_path = %q, 期望同时包含旧路径与 /users/batch", deleteBtn.ApiPath)
	}

	// 新增的种子项应已创建（解锁按钮、在线用户菜单及按钮）
	for _, perm := range []string{"system:user:unlock", "system:online:kick"} {
		var cnt int64
		db.Model(&models.SystemMenu{}).Where("perm = ? AND menu_type = 3", perm).Count(&cnt)
		if cnt != 1 {
			t.Errorf("按钮种子 %s 数量 = %d, 期望 1", perm, cnt)
		}
	}
	var onlineMenuCnt int64
	db.Model(&models.SystemMenu{}).Where("path = ? AND menu_type = 2", "/system/online").Count(&onlineMenuCnt)
	if onlineMenuCnt != 1 {
		t.Errorf("在线用户菜单数量 = %d, 期望 1", onlineMenuCnt)
	}

	// 第二次执行：幂等，菜单总数不变、api_path 不重复合并
	var total1 int64
	db.Model(&models.SystemMenu{}).Count(&total1)
	if _, err := util.EnsureDefaultMenus(db); err != nil {
		t.Fatalf("第二次执行失败: %v", err)
	}
	var total2 int64
	db.Model(&models.SystemMenu{}).Count(&total2)
	if total1 != total2 {
		t.Errorf("重复执行后菜单数 %d → %d, 期望不变", total1, total2)
	}
	var deleteBtn2 models.SystemMenu
	db.Where("perm = ? AND menu_type = 3", "system:user:delete").First(&deleteBtn2)
	if deleteBtn2.ApiPath != deleteBtn.ApiPath {
		t.Errorf("重复执行后 api_path 变化: %q → %q", deleteBtn.ApiPath, deleteBtn2.ApiPath)
	}

	// admin 角色应拥有全部默认菜单（含新增的在线用户）
	var adminRole models.SystemRole
	db.Where("role_code = ?", constants.RoleCodeAdmin).First(&adminRole)
	var onlineMenu models.SystemMenu
	db.Where("path = ?", "/system/online").First(&onlineMenu)
	var rm int64
	db.Model(&models.SystemRoleMenu{}).Where("role_id = ? AND menu_id = ?", adminRole.ID, onlineMenu.ID).Count(&rm)
	if rm != 1 {
		t.Error("admin 角色应被分配在线用户菜单")
	}
}

// TestMigrateConfigMenuIntoSetting 构造"老库状态"（参数配置菜单+按钮已种、按钮挂在
// 参数配置菜单下、角色已关联），验证菜单收敛迁移与幂等
func TestMigrateConfigMenuIntoSetting(t *testing.T) {
	db := setupMenuDB(t)

	// 老库状态：系统设置菜单 + 参数配置菜单 + 4 个 config 按钮挂在参数配置下
	settingMenu := models.SystemMenu{MenuName: "系统设置", MenuType: 2, Path: "/system/setting", Perm: "system:setting:view", Status: 1, Visible: 1}
	if err := db.Create(&settingMenu).Error; err != nil {
		t.Fatalf("创建系统设置菜单失败: %v", err)
	}
	configMenu := models.SystemMenu{MenuName: "参数配置", MenuType: 2, Path: "/system/config", Perm: "system:config:view", Status: 1, Visible: 1}
	if err := db.Create(&configMenu).Error; err != nil {
		t.Fatalf("创建参数配置菜单失败: %v", err)
	}
	for _, perm := range []string{"system:config:view", "system:config:add", "system:config:edit", "system:config:delete"} {
		btn := models.SystemMenu{MenuName: perm, MenuType: 3, ParentID: configMenu.ID, Perm: perm, Status: 1, Visible: 1}
		if err := db.Create(&btn).Error; err != nil {
			t.Fatalf("创建按钮失败: %v", err)
		}
	}
	// admin 角色已关联参数配置菜单
	var adminRole models.SystemRole
	db.Where("role_code = ?", constants.RoleCodeAdmin).First(&adminRole)
	if err := db.Create(&models.SystemRoleMenu{RoleID: adminRole.ID, MenuID: configMenu.ID}).Error; err != nil {
		t.Fatalf("创建角色关联失败: %v", err)
	}

	// 第一次迁移
	if _, err := util.EnsureDefaultMenus(db); err != nil {
		t.Fatalf("第一次迁移失败: %v", err)
	}

	// 4 个按钮已改挂系统设置
	var buttons []models.SystemMenu
	db.Where("menu_type = 3 AND perm LIKE ?", "system:config:%").Find(&buttons)
	if len(buttons) != 4 {
		t.Fatalf("config 按钮数 = %d, 期望 4", len(buttons))
	}
	for _, btn := range buttons {
		if btn.ParentID != settingMenu.ID {
			t.Errorf("按钮 %s parent = %d, 期望系统设置 %d", btn.Perm, btn.ParentID, settingMenu.ID)
		}
	}
	// 参数配置菜单已删除
	var menuCnt int64
	db.Model(&models.SystemMenu{}).Where("path = ?", "/system/config").Count(&menuCnt)
	if menuCnt != 0 {
		t.Error("参数配置菜单应已删除")
	}
	// 旧菜单的角色关联已清理
	var rmCnt int64
	db.Model(&models.SystemRoleMenu{}).Where("menu_id = ?", configMenu.ID).Count(&rmCnt)
	if rmCnt != 0 {
		t.Error("参数配置菜单的角色关联应已清理")
	}

	// 第二次执行：幂等（按钮数、父级、菜单数均不变）
	if _, err := util.EnsureDefaultMenus(db); err != nil {
		t.Fatalf("第二次迁移失败: %v", err)
	}
	var buttons2 []models.SystemMenu
	db.Where("menu_type = 3 AND perm LIKE ?", "system:config:%").Find(&buttons2)
	if len(buttons2) != 4 {
		t.Errorf("重复执行后按钮数 = %d, 期望 4", len(buttons2))
	}
	for _, btn := range buttons2 {
		if btn.ParentID != settingMenu.ID {
			t.Errorf("重复执行后按钮 %s parent 漂移", btn.Perm)
		}
	}
	db.Model(&models.SystemMenu{}).Where("path = ?", "/system/config").Count(&menuCnt)
	if menuCnt != 0 {
		t.Error("重复执行后参数配置菜单不应复活")
	}
}

// TestDemoAndMonitorMenuSeeds 示例模块与服务监控菜单种子（新装全量 + 幂等）
func TestDemoAndMonitorMenuSeeds(t *testing.T) {
	db := setupMenuDB(t)

	if _, err := util.EnsureDefaultMenus(db); err != nil {
		t.Fatalf("第一次执行失败: %v", err)
	}

	// 示例模块目录 + 文章管理菜单 + 4 按钮
	for _, path := range []string{"/demo", "/demo/article", "/system/monitor"} {
		var cnt int64
		db.Model(&models.SystemMenu{}).Where("path = ?", path).Count(&cnt)
		if cnt != 1 {
			t.Errorf("菜单 %s 数量 = %d, 期望 1", path, cnt)
		}
	}
	for _, perm := range []string{"demo:article:view", "demo:article:add", "demo:article:edit", "demo:article:delete"} {
		var cnt int64
		db.Model(&models.SystemMenu{}).Where("perm = ? AND menu_type = 3", perm).Count(&cnt)
		if cnt != 1 {
			t.Errorf("按钮 %s 数量 = %d, 期望 1", perm, cnt)
		}
	}
	// 按钮挂在文章管理菜单下
	var articleMenu models.SystemMenu
	db.Where("path = ?", "/demo/article").First(&articleMenu)
	var orphan int64
	db.Model(&models.SystemMenu{}).
		Where("perm LIKE ? AND menu_type = 3 AND parent_id != ?", "demo:article:%", articleMenu.ID).Count(&orphan)
	if orphan != 0 {
		t.Errorf("demo 按钮父级错误: %d 个", orphan)
	}
	// 监控菜单无按钮（策略由菜单自身 api_path 生成）
	var monitorMenu models.SystemMenu
	db.Where("path = ?", "/system/monitor").First(&monitorMenu)
	if monitorMenu.ApiPath != "/api/v1/system/monitor/server" {
		t.Errorf("监控菜单 api_path = %q", monitorMenu.ApiPath)
	}
	var monitorBtns int64
	db.Model(&models.SystemMenu{}).Where("parent_id = ? AND menu_type = 3", monitorMenu.ID).Count(&monitorBtns)
	if monitorBtns != 0 {
		t.Errorf("监控菜单不应有按钮, 实际 %d", monitorBtns)
	}

	// 幂等
	if _, err := util.EnsureDefaultMenus(db); err != nil {
		t.Fatalf("第二次执行失败: %v", err)
	}
	var total int64
	db.Model(&models.SystemMenu{}).Where("path IN ?", []string{"/demo", "/demo/article", "/system/monitor"}).Count(&total)
	if total != 3 {
		t.Errorf("重复执行后菜单数 = %d, 期望 3", total)
	}
}
