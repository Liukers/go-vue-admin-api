package v1

import (
	"errors"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
)

// setupSessionDB 在用户表基础上补迁移会话表与角色表
func setupSessionDB(t *testing.T) {
	t.Helper()
	setupUserDB(t)
	if err := global.DB.AutoMigrate(&models.SystemLoginSession{}, &models.SystemRole{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	// 登录写入会话
	s.CreateSession("jti-login", 1, "alice", "127.0.0.1", "test-agent", time.Now().Add(7*24*time.Hour))

	var session models.SystemLoginSession
	if err := global.DB.Where("jti = ?", "jti-login").First(&session).Error; err != nil {
		t.Fatalf("会话未写入: %v", err)
	}
	if session.UserID != 1 || session.Username != "alice" || session.IP != "127.0.0.1" {
		t.Errorf("会话字段不符: %+v", session)
	}

	// 在线列表只含未过期会话
	s.CreateSession("jti-expired", 2, "bob", "127.0.0.1", "ua", time.Now().Add(-time.Hour))
	list, total, err := s.GetOnlineUsers(1, 10)
	if err != nil {
		t.Fatalf("查询在线用户失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].JTI != "jti-login" {
		t.Errorf("在线列表 = %v(total=%d), 期望仅 jti-login", list, total)
	}

	// 登出/旋转删除会话
	s.DeleteSessionByJTI("jti-login")
	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Where("jti = ?", "jti-login").Count(&count)
	if count != 0 {
		t.Error("删除后会话应不存在")
	}
}

func TestCleanExpiredSessions(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	s.CreateSession("jti-old", 1, "alice", "ip", "ua", time.Now().Add(-time.Hour))
	s.CreateSession("jti-fresh", 1, "alice", "ip", "ua", time.Now().Add(time.Hour))

	if err := s.CleanExpiredSessions(); err != nil {
		t.Fatalf("清理失败: %v", err)
	}

	var remaining []models.SystemLoginSession
	global.DB.Find(&remaining)
	if len(remaining) != 1 || remaining[0].JTI != "jti-fresh" {
		t.Errorf("剩余会话 = %v, 期望仅 jti-fresh", remaining)
	}
}

func TestKickUser(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	// 普通用户（无角色，Preload Role 查不到时保护逻辑跳过）
	user := models.SystemUser{Username: "kick_target", Password: "x"}
	if err := global.DB.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	// 多端登录：同一用户 3 条会话（不同 UA = 不同设备，同设备重登会顶替）
	for _, jti := range []string{"jti-kick-1", "jti-kick-2", "jti-kick-3"} {
		s.CreateSession(jti, user.ID, user.Username, "ip", "ua-"+jti, time.Now().Add(time.Hour))
	}

	var session models.SystemLoginSession
	global.DB.Where("jti = ?", "jti-kick-1").First(&session)

	// 踢人编排（与 api 层一致）：先校验目标，再递增 password_version（api 层职责），
	// 最后级联删除该用户全部会话
	userID, err := s.GetKickTarget(session.ID)
	if err != nil {
		t.Fatalf("校验踢人目标失败: %v", err)
	}
	if userID != user.ID {
		t.Errorf("返回 userID = %d, 期望 %d", userID, user.ID)
	}

	s.CascadeDeleteSessions(userID)
	// 踢人是让整个用户下线：3 条会话应全部清除，不留幽灵会话
	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Where("user_id = ?", user.ID).Count(&count)
	if count != 0 {
		t.Errorf("踢人后该用户剩余会话 %d 条, 期望 0（多端会话应全清）", count)
	}
}

func TestKickUserLastAdminProtected(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	adminRole := models.SystemRole{RoleName: "超级管理员", RoleCode: constants.RoleCodeAdmin, Status: 1}
	if err := global.DB.Create(&adminRole).Error; err != nil {
		t.Fatalf("创建角色失败: %v", err)
	}
	admin := models.SystemUser{Username: "admin", Password: "x", RoleID: adminRole.ID}
	if err := global.DB.Create(&admin).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	s.CreateSession("jti-admin", admin.ID, admin.Username, "ip", "ua", time.Now().Add(time.Hour))

	var session models.SystemLoginSession
	global.DB.Where("jti = ?", "jti-admin").First(&session)

	_, err := s.GetKickTarget(session.ID)
	if err == nil {
		t.Fatal("踢最后一个超管应被拒")
	}
	var appErr *res.AppError
	if !errors.As(err, &appErr) || appErr.Code != res.ErrorCodeBusinessError {
		t.Errorf("err = %v, 期望 AppError code=%d", err, res.ErrorCodeBusinessError)
	}

	// 会话应保留（拒绝时不删）
	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Where("id = ?", session.ID).Count(&count)
	if count != 1 {
		t.Error("拒绝踢人时会话不应被删除")
	}
}

func TestKickUserSessionNotExist(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	_, err := s.GetKickTarget(999999)
	if err == nil {
		t.Fatal("踢不存在会话应报错")
	}
	var appErr *res.AppError
	if !errors.As(err, &appErr) || appErr.Code != res.ErrorCodeNotFound {
		t.Errorf("err = %v, 期望 AppError code=%d", err, res.ErrorCodeNotFound)
	}
}

func TestCreateSessionSameDeviceReplaces(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	// 同用户+同IP+同UA 连续登录 2 次：仅保留 1 条，且是新的 jti（旧凭证被顶替）
	s.CreateSession("jti-device-1", 1, "alice", "10.0.0.1", "Chrome", time.Now().Add(time.Hour))
	s.CreateSession("jti-device-2", 1, "alice", "10.0.0.1", "Chrome", time.Now().Add(time.Hour))

	var sessions []models.SystemLoginSession
	global.DB.Where("user_id = ?", 1).Find(&sessions)
	if len(sessions) != 1 {
		t.Fatalf("同设备重登后会话数 = %d, 期望 1（旧会话被顶替）", len(sessions))
	}
	if sessions[0].JTI != "jti-device-2" {
		t.Errorf("保留的会话 jti = %q, 期望新会话 jti-device-2", sessions[0].JTI)
	}
}

func TestCreateSessionDifferentDeviceCoexists(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	// 同用户不同 UA（不同设备）→ 2 条并存
	s.CreateSession("jti-pc", 1, "alice", "10.0.0.1", "Chrome", time.Now().Add(time.Hour))
	s.CreateSession("jti-mobile", 1, "alice", "10.0.0.1", "Mobile-Safari", time.Now().Add(time.Hour))
	// 同用户同 UA 不同 IP → 也并存
	s.CreateSession("jti-other-ip", 1, "alice", "10.0.0.2", "Chrome", time.Now().Add(time.Hour))

	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Where("user_id = ?", 1).Count(&count)
	if count != 3 {
		t.Errorf("不同设备会话数 = %d, 期望 3（互不影响）", count)
	}
}

func TestCreateSessionDifferentUserIsolated(t *testing.T) {
	setupSessionDB(t)
	s := &SystemOnlineService{}

	// 不同用户同 IP 同 UA → 互不影响（顶替键含 user_id）
	s.CreateSession("jti-alice", 1, "alice", "10.0.0.1", "Chrome", time.Now().Add(time.Hour))
	s.CreateSession("jti-bob", 2, "bob", "10.0.0.1", "Chrome", time.Now().Add(time.Hour))

	var count int64
	global.DB.Model(&models.SystemLoginSession{}).Count(&count)
	if count != 2 {
		t.Errorf("不同用户会话数 = %d, 期望 2（同IP同UA互不影响）", count)
	}
}
