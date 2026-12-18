package v1

import (
	"errors"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	"go-vue-admin/util"
)

// setupBatchDB 迁移用户/角色/会话表，并造出：内置admin(id=1)、普通操作人、普通用户、另一个超管
func setupBatchDB(t *testing.T) (admin models.SystemUser, operator models.SystemUser, normal models.SystemUser) {
	t.Helper()
	setupUserDB(t)
	if err := global.DB.AutoMigrate(&models.SystemRole{}, &models.SystemLoginSession{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}

	adminRole := models.SystemRole{RoleName: "超级管理员", RoleCode: constants.RoleCodeAdmin, Status: 1}
	if err := global.DB.Create(&adminRole).Error; err != nil {
		t.Fatalf("创建角色失败: %v", err)
	}
	userRole := models.SystemRole{RoleName: "普通用户", RoleCode: "user", Status: 1}
	if err := global.DB.Create(&userRole).Error; err != nil {
		t.Fatalf("创建角色失败: %v", err)
	}

	// 内置 admin 必须是 id=1（批量删除的保护锚点）
	admin = models.SystemUser{Username: "admin", Password: "x", RoleID: adminRole.ID}
	if err := global.DB.Create(&admin).Error; err != nil {
		t.Fatalf("创建admin失败: %v", err)
	}
	if admin.ID != 1 {
		t.Fatalf("内置admin的id = %d, 期望 1", admin.ID)
	}
	operator = models.SystemUser{Username: "operator", Password: "x", RoleID: userRole.ID}
	if err := global.DB.Create(&operator).Error; err != nil {
		t.Fatalf("创建操作人失败: %v", err)
	}
	normal = models.SystemUser{Username: "normal", Password: "x", RoleID: userRole.ID}
	if err := global.DB.Create(&normal).Error; err != nil {
		t.Fatalf("创建普通用户失败: %v", err)
	}
	return admin, operator, normal
}

func TestBatchDeleteUsersSuccess(t *testing.T) {
	_, operator, normal := setupBatchDB(t)
	s := &SystemUserService{}

	if err := s.BatchDeleteUsers([]uint{normal.ID}, operator.ID); err != nil {
		t.Fatalf("批量删除失败: %v", err)
	}
	var count int64
	global.DB.Model(&models.SystemUser{}).Where("id = ?", normal.ID).Count(&count)
	if count != 0 {
		t.Error("软删后普通查询不应命中")
	}
	var unscoped int64
	global.DB.Unscoped().Model(&models.SystemUser{}).Where("id = ?", normal.ID).Count(&unscoped)
	if unscoped != 1 {
		t.Error("软删记录应保留（deleted_at 非空）")
	}
}

func TestBatchDeleteUsersProtections(t *testing.T) {
	admin, operator, normal := setupBatchDB(t)
	s := &SystemUserService{}

	tests := []struct {
		name string
		ids  []uint
	}{
		{"禁止删除内置admin(id=1)", []uint{admin.ID, normal.ID}},
		{"禁止删除自己", []uint{operator.ID}},
		{"禁止删除不存在的用户", []uint{999999}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.BatchDeleteUsers(tt.ids, operator.ID)
			if err == nil {
				t.Fatal("应报错")
			}
			var appErr *res.AppError
			if !errors.As(err, &appErr) {
				t.Errorf("err = %v, 期望 AppError", err)
			}
			// 整体不删：normal 必须仍然存在
			var count int64
			global.DB.Model(&models.SystemUser{}).Where("id = ?", normal.ID).Count(&count)
			if count != 1 {
				t.Error("校验失败时不得删除任何用户（事务性）")
			}
		})
	}
}

func TestBatchUpdateUserStatus(t *testing.T) {
	admin, operator, normal := setupBatchDB(t)
	s := &SystemUserService{}

	// 批量禁用成功
	if err := s.BatchUpdateUserStatus([]uint{normal.ID}, constants.UserStatusDisabled, operator.ID); err != nil {
		t.Fatalf("批量禁用失败: %v", err)
	}
	var got models.SystemUser
	global.DB.First(&got, normal.ID)
	if got.Status != constants.UserStatusDisabled {
		t.Errorf("status = %d, 期望禁用", got.Status)
	}

	// 批量启用成功
	if err := s.BatchUpdateUserStatus([]uint{normal.ID}, constants.UserStatusEnabled, operator.ID); err != nil {
		t.Fatalf("批量启用失败: %v", err)
	}

	// 禁用保护：内置admin与自己
	if err := s.BatchUpdateUserStatus([]uint{admin.ID}, constants.UserStatusDisabled, operator.ID); err == nil {
		t.Error("禁用内置admin应被拒")
	}
	if err := s.BatchUpdateUserStatus([]uint{operator.ID}, constants.UserStatusDisabled, operator.ID); err == nil {
		t.Error("禁用自己应被拒")
	}
	// 启用场景无保护限制（允许启用 admin）
	if err := s.BatchUpdateUserStatus([]uint{admin.ID}, constants.UserStatusEnabled, operator.ID); err != nil {
		t.Errorf("启用admin不应被拒: %v", err)
	}
	// 不存在用户
	if err := s.BatchUpdateUserStatus([]uint{999999}, constants.UserStatusDisabled, operator.ID); err == nil {
		t.Error("操作不存在用户应被拒")
	}
}

// createSessions 给用户造 n 条会话（每条不同 UA = 不同设备，
// 同设备重登会被顶替，见 CreateSession 语义）
func createSessions(t *testing.T, userID uint, username string, n int) {
	t.Helper()
	s := &SystemOnlineService{}
	for i := 0; i < n; i++ {
		suffix := string(rune('a' + i))
		s.CreateSession(
			"jti-"+username+"-"+suffix,
			userID, username, "ip", "ua-"+suffix, time.Now().Add(time.Hour))
	}
}

func sessionCount(t *testing.T, userID uint) int64 {
	t.Helper()
	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Where("user_id = ?", userID).Count(&count)
	return count
}

func TestBatchDeleteUsersCascadesSessions(t *testing.T) {
	_, operator, normal := setupBatchDB(t)
	s := &SystemUserService{}

	createSessions(t, normal.ID, normal.Username, 3)
	createSessions(t, operator.ID, operator.Username, 2)

	if err := s.BatchDeleteUsers([]uint{normal.ID}, operator.ID); err != nil {
		t.Fatalf("批量删除失败: %v", err)
	}
	// 被删用户的 3 条会话应随删除事务一并清除
	if got := sessionCount(t, normal.ID); got != 0 {
		t.Errorf("被删用户剩余会话 %d 条, 期望 0", got)
	}
	// 未涉及的用户会话不受影响
	if got := sessionCount(t, operator.ID); got != 2 {
		t.Errorf("操作人会话 %d 条, 期望 2（不应误删）", got)
	}
}

func TestDeleteUserCascadesSessions(t *testing.T) {
	_, _, normal := setupBatchDB(t)
	s := &SystemUserService{}

	createSessions(t, normal.ID, normal.Username, 3)

	if err := s.DeleteUser(normal.ID); err != nil {
		t.Fatalf("删除用户失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 0 {
		t.Errorf("删除用户后剩余会话 %d 条, 期望 0", got)
	}
}

func TestUpdateUserDisableCascadesSessions(t *testing.T) {
	_, _, normal := setupBatchDB(t)
	s := &SystemUserService{}

	createSessions(t, normal.ID, normal.Username, 3)

	// 禁用：会话级联清除
	if err := s.UpdateUser(&models.SystemUserUpdateReq{ID: normal.ID, Status: 2}); err != nil {
		t.Fatalf("禁用用户失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 0 {
		t.Errorf("禁用后剩余会话 %d 条, 期望 0", got)
	}

	// 重新造会话后启用：启用路径不得触碰会话
	createSessions(t, normal.ID, normal.Username, 2)
	if err := s.UpdateUser(&models.SystemUserUpdateReq{ID: normal.ID, Status: 1}); err != nil {
		t.Fatalf("启用用户失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 2 {
		t.Errorf("启用后剩余会话 %d 条, 期望 2（启用不清理会话）", got)
	}
}

func TestBatchUpdateUserStatusCascadesSessions(t *testing.T) {
	_, operator, normal := setupBatchDB(t)
	s := &SystemUserService{}

	createSessions(t, normal.ID, normal.Username, 3)
	createSessions(t, operator.ID, operator.Username, 1)

	// 批量禁用：目标用户会话清除
	if err := s.BatchUpdateUserStatus([]uint{normal.ID}, constants.UserStatusDisabled, operator.ID); err != nil {
		t.Fatalf("批量禁用失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 0 {
		t.Errorf("批量禁用后剩余会话 %d 条, 期望 0", got)
	}

	// 批量启用：会话保留
	createSessions(t, normal.ID, normal.Username, 2)
	if err := s.BatchUpdateUserStatus([]uint{normal.ID}, constants.UserStatusEnabled, operator.ID); err != nil {
		t.Fatalf("批量启用失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 2 {
		t.Errorf("批量启用后剩余会话 %d 条, 期望 2（启用不清理会话）", got)
	}
	// 未涉及的用户不受影响
	if got := sessionCount(t, operator.ID); got != 1 {
		t.Errorf("操作人会话 %d 条, 期望 1（不应误删）", got)
	}
}

func TestUpdateUserPasswordCascadesSessions(t *testing.T) {
	_, _, normal := setupBatchDB(t)
	s := &SystemUserService{}

	createSessions(t, normal.ID, normal.Username, 3)

	// 管理员改密（递增 password_version）→ 会话级联清除
	if err := s.UpdateUser(&models.SystemUserUpdateReq{ID: normal.ID, Password: "New#12345"}); err != nil {
		t.Fatalf("改密失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 0 {
		t.Errorf("改密后剩余会话 %d 条, 期望 0", got)
	}
}

func TestUpdateCurrentUserPasswordCascadesSessions(t *testing.T) {
	_, _, normal := setupBatchDB(t)
	s := &SystemUserService{}

	// 给 normal 设置已知密码
	oldHash := util.BcryptHash("Old#12345")
	global.DB.Model(&models.SystemUser{}).Where("id = ?", normal.ID).Update("password", oldHash)
	createSessions(t, normal.ID, normal.Username, 2)

	if err := s.UpdateCurrentUserPassword(normal.ID, "Old#12345", "New#67890"); err != nil {
		t.Fatalf("改密失败: %v", err)
	}
	if got := sessionCount(t, normal.ID); got != 0 {
		t.Errorf("自助改密后剩余会话 %d 条, 期望 0", got)
	}
}

func TestUnlockUserIdempotent(t *testing.T) {
	_, _, normal := setupBatchDB(t)
	s := &SystemUserService{}

	// 解锁一个本就未锁定的用户：MySQL RowsAffected=0（无实际变更），
	// 不得误判"用户不存在"，应幂等成功
	if err := s.UnlockUser(normal.ID); err != nil {
		t.Errorf("解锁未锁定用户应幂等成功: %v", err)
	}
}

func TestMenuToRouteShowLink(t *testing.T) {
	s := &SystemUserService{}

	// visible=1（显示）→ showLink=true
	route := s.menuToRoute(map[string]interface{}{
		"menuType": 2, "path": "/system/user", "menuName": "用户管理", "icon": "", "component": "x", "visible": 1,
	}, "admin")
	meta := route["meta"].(map[string]interface{})
	if meta["showLink"] != true {
		t.Errorf("visible=1 showLink = %v, 期望 true", meta["showLink"])
	}

	// visible=2（隐藏）→ showLink=false（路由仍生成，可 URL 直达）
	route = s.menuToRoute(map[string]interface{}{
		"menuType": 2, "path": "/system/hidden", "menuName": "隐藏页", "icon": "", "component": "x", "visible": 2,
	}, "admin")
	if route == nil {
		t.Fatal("隐藏菜单仍应生成路由")
	}
	meta = route["meta"].(map[string]interface{})
	if meta["showLink"] != false {
		t.Errorf("visible=2 showLink = %v, 期望 false", meta["showLink"])
	}
}

func TestCasbinSyncFailureReturnsError(t *testing.T) {
	setupBatchDB(t)
	if err := global.DB.AutoMigrate(&models.SystemMenu{}, &models.SystemRoleMenu{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	// global.Casbin 为 nil：单角色同步与全量重建重试都必然失败
	old := global.Casbin
	global.Casbin = nil
	t.Cleanup(func() { global.Casbin = old })

	s := &SystemRoleService{}

	// 建一个非 admin 角色 + 一个菜单，SetRoleMenus 走到策略同步阶段
	var userRole models.SystemRole
	global.DB.Where("role_code = ?", "user").First(&userRole)
	menu := models.SystemMenu{MenuName: "测试菜单", MenuType: 2, Path: "/t", Status: 1, Visible: 1}
	if err := global.DB.Create(&menu).Error; err != nil {
		t.Fatalf("创建菜单失败: %v", err)
	}

	err := s.SetRoleMenus(&SetRoleMenusReq{RoleID: userRole.ID, MenuIDs: []uint{menu.ID}})
	assertAppErrCode(t, err, res.ErrorCodeInternalServer)

	// UpdateMenu：菜单已关联角色（上一步 SetRoleMenus 写入），策略同步失败同样报错
	menu.Perm = "t:view"
	err = s.UpdateMenu(&menu)
	assertAppErrCode(t, err, res.ErrorCodeInternalServer)

	// DeleteMenu 的策略同步失败同样报错（口径统一）
	err = s.DeleteMenu(menu.ID)
	assertAppErrCode(t, err, res.ErrorCodeInternalServer)
}
