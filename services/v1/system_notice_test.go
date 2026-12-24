package v1

import (
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
)

func setupNoticeDB(t *testing.T) {
	t.Helper()
	setupUserDB(t)
	if err := global.DB.AutoMigrate(&models.SystemNotice{}, &models.SystemNoticeRead{}); err != nil {
		t.Fatalf("公告表迁移失败: %v", err)
	}
}

func createPublishedNotice(t *testing.T, s *SystemNoticeService, title string) uint {
	t.Helper()
	id, err := s.CreateNotice(&models.SystemNoticeReq{Title: title, Content: title + "正文"}, 1)
	if err != nil {
		t.Fatalf("创建公告失败: %v", err)
	}
	if err := s.PublishNotice(id, 1); err != nil {
		t.Fatalf("发布公告失败: %v", err)
	}
	return id
}

func TestNoticeLifecycle(t *testing.T) {
	setupNoticeDB(t)
	s := &SystemNoticeService{}
	id, err := s.CreateNotice(&models.SystemNoticeReq{Title: "系统维护", Content: "今晚维护"}, 99)
	if err != nil {
		t.Fatalf("创建公告失败: %v", err)
	}

	list, total, err := s.ListNotices(1, 10, "维护", constants.NoticeStatusDraft)
	if err != nil || total != 1 || len(list) != 1 || list[0].Status != constants.NoticeStatusDraft {
		t.Fatalf("草稿列表异常: total=%d list=%+v err=%v", total, list, err)
	}
	if err := s.PublishNotice(id, 99); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	assertAppErrCode(t, s.PublishNotice(id, 99), res.ErrorCodeBusinessError)
	assertAppErrCode(t, s.UpdateNotice(id, &models.SystemNoticeReq{Title: "新标题", Content: "新正文"}), res.ErrorCodeBusinessError)
	assertAppErrCode(t, s.DeleteNotice(id), res.ErrorCodeBusinessError)

	if err := s.OfflineNotice(id); err != nil {
		t.Fatalf("下线失败: %v", err)
	}
	if err := s.UpdateNotice(id, &models.SystemNoticeReq{Title: "更新标题", Content: "更新正文"}); err != nil {
		t.Fatalf("下线后编辑失败: %v", err)
	}
	if err := s.PublishNotice(id, 99); err != nil {
		t.Fatalf("重新发布失败: %v", err)
	}
	if err := s.OfflineNotice(id); err != nil {
		t.Fatalf("再次下线失败: %v", err)
	}
	if err := s.DeleteNotice(id); err != nil {
		t.Fatalf("下线后删除失败: %v", err)
	}
	assertAppErrCode(t, s.DeleteNotice(id), res.ErrorCodeNotFound)
}

func TestNoticeMessageReadIsolationAndIdempotency(t *testing.T) {
	setupNoticeDB(t)
	s := &SystemNoticeService{}
	firstID := createPublishedNotice(t, s, "第一条")
	secondID := createPublishedNotice(t, s, "第二条")

	for _, userID := range []uint{101, 102} {
		count, err := s.UnreadCount(userID)
		if err != nil || count != 2 {
			t.Fatalf("用户%d 初始未读 = %d, 期望 2 (err=%v)", userID, count, err)
		}
	}
	if err := s.MarkMessageRead(101, firstID); err != nil {
		t.Fatalf("标记已读失败: %v", err)
	}
	if err := s.MarkMessageRead(101, firstID); err != nil {
		t.Fatalf("重复已读应幂等: %v", err)
	}
	count, _ := s.UnreadCount(101)
	if count != 1 {
		t.Errorf("用户101 未读 = %d, 期望 1", count)
	}
	count, _ = s.UnreadCount(102)
	if count != 2 {
		t.Errorf("用户102 未读 = %d, 期望 2", count)
	}
	var readRows int64
	global.DB.Model(&models.SystemNoticeRead{}).Where("notice_id = ? AND user_id = ?", firstID, 101).Count(&readRows)
	if readRows != 1 {
		t.Errorf("重复已读记录数 = %d, 期望 1", readRows)
	}

	messages, _, err := s.ListMessages(101, 1, 10, false)
	if err != nil || len(messages) != 2 {
		t.Fatalf("消息列表异常: %+v err=%v", messages, err)
	}
	byID := make(map[uint]models.SystemNoticeMessageRes)
	for _, message := range messages {
		byID[message.ID] = message
	}
	if !byID[firstID].IsRead || byID[secondID].IsRead {
		t.Errorf("用户101 已读状态错误: %+v", byID)
	}
	unreadMessages, _, _ := s.ListMessages(101, 1, 10, true)
	if len(unreadMessages) != 1 || unreadMessages[0].ID != secondID {
		t.Errorf("仅未读过滤错误: %+v", unreadMessages)
	}

	if err := s.MarkAllMessagesRead(101); err != nil {
		t.Fatalf("全部已读失败: %v", err)
	}
	count, _ = s.UnreadCount(101)
	if count != 0 {
		t.Errorf("全部已读后未读 = %d, 期望 0", count)
	}
	count, _ = s.UnreadCount(102)
	if count != 2 {
		t.Errorf("其他用户未读被串改: %d", count)
	}
	if err := s.OfflineNotice(secondID); err != nil {
		t.Fatalf("下线公告失败: %v", err)
	}
	count, _ = s.UnreadCount(102)
	if count != 1 {
		t.Errorf("下线后未读 = %d, 期望 1", count)
	}
	assertAppErrCode(t, s.MarkMessageRead(102, secondID), res.ErrorCodeBusinessError)
}

func TestNoticeDeleteCascadesReadRows(t *testing.T) {
	setupNoticeDB(t)
	s := &SystemNoticeService{}
	id := createPublishedNotice(t, s, "待删除")
	if err := s.MarkMessageRead(101, id); err != nil {
		t.Fatalf("标记已读失败: %v", err)
	}
	if err := s.OfflineNotice(id); err != nil {
		t.Fatalf("下线失败: %v", err)
	}
	if err := s.DeleteNotice(id); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	var count int64
	global.DB.Model(&models.SystemNoticeRead{}).Where("notice_id = ?", id).Count(&count)
	if count != 0 {
		t.Errorf("公告删除后已读记录数 = %d, 期望 0", count)
	}
}

func TestNoticeContentValidation(t *testing.T) {
	setupNoticeDB(t)
	s := &SystemNoticeService{}
	for _, req := range []models.SystemNoticeReq{
		{Title: " ", Content: "正文"},
		{Title: "标题", Content: "\n"},
	} {
		if _, err := s.CreateNotice(&req, 1); err == nil {
			t.Errorf("空白标题或正文应被拒绝: %+v", req)
		}
	}
}
