package v1

import (
	"errors"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
)

func TestUnlockUser(t *testing.T) {
	setupUserDB(t)
	s := &SystemUserService{}

	lockedUntil := models.LocalTime(time.Now().Add(30 * time.Minute))
	user := models.SystemUser{
		Username:       "locked_user",
		Password:       "x",
		LoginFailCount: 5,
		LockedUntil:    &lockedUntil,
	}
	if err := global.DB.Create(&user).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}

	if err := s.UnlockUser(user.ID); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}

	var got models.SystemUser
	if err := global.DB.First(&got, user.ID).Error; err != nil {
		t.Fatalf("查询用户失败: %v", err)
	}
	if got.LoginFailCount != 0 {
		t.Errorf("解锁后失败计数 = %d, 期望 0", got.LoginFailCount)
	}
	if got.LockedUntil != nil {
		t.Errorf("解锁后 LockedUntil 应为 nil, 实际 %v", got.LockedUntil)
	}
}

func TestUnlockUserNotExist(t *testing.T) {
	setupUserDB(t)
	s := &SystemUserService{}

	err := s.UnlockUser(999999)
	if err == nil {
		t.Fatal("解锁不存在用户应报错")
	}
	var appErr *res.AppError
	if !errors.As(err, &appErr) || appErr.Code != res.ErrorCodeUserNotExist {
		t.Errorf("err = %v, 期望 AppError code=%d", err, res.ErrorCodeUserNotExist)
	}
}
