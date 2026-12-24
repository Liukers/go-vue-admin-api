package v1

import (
	"errors"
	"strings"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SystemNoticeService 通知公告与当前用户已读消息。
type SystemNoticeService struct{}

func (s *SystemNoticeService) ListNotices(page, pageSize int, keyword string, status int) ([]models.SystemNotice, int64, error) {
	var notices []models.SystemNotice
	var total int64
	query := global.DB.Model(&models.SystemNotice{})
	if keyword != "" {
		query = query.Where("title LIKE ?", "%"+keyword+"%")
	}
	if status != 0 {
		query = query.Where("status = ?", status)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, noticeDBError(err)
	}
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&notices).Error; err != nil {
		return nil, 0, noticeDBError(err)
	}
	return notices, total, nil
}

func noticeDBError(err error) error {
	return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
}

func validateNoticeContent(req *models.SystemNoticeReq) (string, string, error) {
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if title == "" || content == "" {
		return "", "", res.NewAppError(res.ErrorCodeParamInvalid, "标题和正文不能为空")
	}
	return title, content, nil
}

func (s *SystemNoticeService) CreateNotice(req *models.SystemNoticeReq, publisherID uint) (uint, error) {
	title, content, err := validateNoticeContent(req)
	if err != nil {
		return 0, err
	}
	now := models.LocalTime(time.Now())
	notice := models.SystemNotice{
		Title: title, Content: content, Status: constants.NoticeStatusDraft,
		PublisherID: publisherID, CreatedAt: now, UpdatedAt: now,
	}
	if err := global.DB.Create(&notice).Error; err != nil {
		return 0, noticeDBError(err)
	}
	return notice.ID, nil
}

func (s *SystemNoticeService) getNotice(id uint) (*models.SystemNotice, error) {
	var notice models.SystemNotice
	if err := global.DB.First(&notice, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, res.NewAppErrorByCode(res.ErrorCodeNotFound)
		}
		return nil, noticeDBError(err)
	}
	return &notice, nil
}

func (s *SystemNoticeService) UpdateNotice(id uint, req *models.SystemNoticeReq) error {
	notice, err := s.getNotice(id)
	if err != nil {
		return err
	}
	if notice.Status == constants.NoticeStatusPublished {
		return res.NewAppError(res.ErrorCodeBusinessError, "已发布公告请先下线再编辑")
	}
	title, content, err := validateNoticeContent(req)
	if err != nil {
		return err
	}
	if err := global.DB.Model(notice).Updates(map[string]interface{}{
		"title": title, "content": content, "updated_at": time.Now(),
	}).Error; err != nil {
		return noticeDBError(err)
	}
	return nil
}

func (s *SystemNoticeService) DeleteNotice(id uint) error {
	notice, err := s.getNotice(id)
	if err != nil {
		return err
	}
	if notice.Status == constants.NoticeStatusPublished {
		return res.NewAppError(res.ErrorCodeBusinessError, "已发布公告请先下线再删除")
	}
	err = global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("notice_id = ?", id).Delete(&models.SystemNoticeRead{}).Error; err != nil {
			return err
		}
		result := tx.Delete(&models.SystemNotice{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if err != nil {
		return noticeDBError(err)
	}
	return nil
}

func (s *SystemNoticeService) PublishNotice(id uint, publisherID uint) error {
	notice, err := s.getNotice(id)
	if err != nil {
		return err
	}
	if notice.Status == constants.NoticeStatusPublished {
		return res.NewAppError(res.ErrorCodeBusinessError, "公告已发布")
	}
	now := time.Now()
	result := global.DB.Model(notice).Updates(map[string]interface{}{
		"status": constants.NoticeStatusPublished, "publisher_id": publisherID,
		"published_at": now, "updated_at": now,
	})
	if result.Error != nil {
		return noticeDBError(result.Error)
	}
	return nil
}

func (s *SystemNoticeService) OfflineNotice(id uint) error {
	notice, err := s.getNotice(id)
	if err != nil {
		return err
	}
	if notice.Status != constants.NoticeStatusPublished {
		return res.NewAppError(res.ErrorCodeBusinessError, "仅已发布公告可下线")
	}
	if err := global.DB.Model(notice).Updates(map[string]interface{}{
		"status": constants.NoticeStatusOffline, "updated_at": time.Now(),
	}).Error; err != nil {
		return noticeDBError(err)
	}
	return nil
}

func (s *SystemNoticeService) ListMessages(userID uint, page, pageSize int, onlyUnread bool) ([]models.SystemNoticeMessageRes, int64, error) {
	var messages []models.SystemNoticeMessageRes
	var total int64
	query := global.DB.Model(&models.SystemNotice{}).
		Where("system_notice.status = ?", constants.NoticeStatusPublished)
	if onlyUnread {
		query = query.Where("system_notice_read.id IS NULL")
	}
	if err := query.Joins("LEFT JOIN system_notice_read ON system_notice_read.notice_id = system_notice.id AND system_notice_read.user_id = ?", userID).
		Count(&total).Error; err != nil {
		return nil, 0, noticeDBError(err)
	}
	if err := query.Select("system_notice.id, system_notice.title, system_notice.content, system_notice.published_at, system_notice_read.read_at, system_notice_read.id IS NOT NULL AS is_read").
		Order("system_notice.published_at DESC, system_notice.id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&messages).Error; err != nil {
		return nil, 0, noticeDBError(err)
	}
	return messages, total, nil
}

func (s *SystemNoticeService) UnreadCount(userID uint) (int64, error) {
	var count int64
	if err := global.DB.Model(&models.SystemNotice{}).
		Joins("LEFT JOIN system_notice_read ON system_notice_read.notice_id = system_notice.id AND system_notice_read.user_id = ?", userID).
		Where("system_notice.status = ? AND system_notice_read.id IS NULL", constants.NoticeStatusPublished).
		Count(&count).Error; err != nil {
		return 0, noticeDBError(err)
	}
	return count, nil
}

func (s *SystemNoticeService) MarkMessageRead(userID, noticeID uint) error {
	notice, err := s.getNotice(noticeID)
	if err != nil {
		return err
	}
	if notice.Status != constants.NoticeStatusPublished {
		return res.NewAppError(res.ErrorCodeBusinessError, "仅已发布公告可标记已读")
	}
	record := models.SystemNoticeRead{NoticeID: noticeID, UserID: userID, ReadAt: time.Now()}
	if err := global.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&record).Error; err != nil {
		return noticeDBError(err)
	}
	return nil
}

func (s *SystemNoticeService) MarkAllMessagesRead(userID uint) error {
	var noticeIDs []uint
	if err := global.DB.Model(&models.SystemNotice{}).
		Where("status = ?", constants.NoticeStatusPublished).
		Pluck("id", &noticeIDs).Error; err != nil {
		return noticeDBError(err)
	}
	if len(noticeIDs) == 0 {
		return nil
	}
	now := time.Now()
	records := make([]models.SystemNoticeRead, 0, len(noticeIDs))
	for _, noticeID := range noticeIDs {
		records = append(records, models.SystemNoticeRead{NoticeID: noticeID, UserID: userID, ReadAt: now})
	}
	if err := global.DB.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(records, 500).Error; err != nil {
		return noticeDBError(err)
	}
	return nil
}
