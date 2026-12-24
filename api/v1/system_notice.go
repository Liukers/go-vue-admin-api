package v1

import (
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
)

// SystemNoticeApi 通知公告与消息中心接口。
type SystemNoticeApi struct{}

func noticeUserID(c *gin.Context) (uint, bool) {
	value, exists := c.Get("userId")
	if !exists {
		return 0, false
	}
	userID, ok := value.(uint)
	return userID, ok && userID > 0
}

func requireNoticeUserID(c *gin.Context) (uint, bool) {
	userID, ok := noticeUserID(c)
	if !ok {
		res.Unauthorized(c, "无法识别当前用户")
	}
	return userID, ok
}

// GetNoticeList
// @Tags 系统管理-通知公告
// @Summary 获取公告列表
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param keyword query string false "标题关键词"
// @Param status query int false "状态：1草稿 2已发布 3已下线"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemNotice}} "成功"
// @Router /api/v1/system/notices [get]
func (a *SystemNoticeApi) GetNoticeList(c *gin.Context) {
	page, pageSize := parseSystemPagination(c)
	notices, total, err := systemNoticeService.ListNotices(page, pageSize, c.Query("keyword"), util.StringToInt(c.Query("status")))
	if err != nil {
		res.Error(c, err)
		return
	}
	res.PageSuccess(c, notices, total, page, pageSize)
}

// CreateNotice
// @Tags 系统管理-通知公告
// @Summary 新建公告（草稿）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemNoticeReq true "标题与纯文本正文"
// @Success 200 {object} res.Response{data=uint} "创建成功，返回公告ID"
// @Router /api/v1/system/notices [post]
func (a *SystemNoticeApi) CreateNotice(c *gin.Context) {
	userID, ok := requireNoticeUserID(c)
	if !ok {
		return
	}
	var req models.SystemNoticeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}
	id, err := systemNoticeService.CreateNotice(&req, userID)
	if err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, id)
}

// UpdateNotice
// @Tags 系统管理-通知公告
// @Summary 编辑草稿或已下线公告
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "公告ID"
// @Param data body models.SystemNoticeReq true "标题与纯文本正文"
// @Success 200 {object} res.Response "更新成功"
// @Router /api/v1/system/notices/{id} [put]
func (a *SystemNoticeApi) UpdateNotice(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	var req models.SystemNoticeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}
	if err := systemNoticeService.UpdateNotice(id, &req); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// DeleteNotice
// @Tags 系统管理-通知公告
// @Summary 删除草稿或已下线公告
// @Produce json
// @Security BearerAuth
// @Param id path int true "公告ID"
// @Success 200 {object} res.Response "删除成功"
// @Router /api/v1/system/notices/{id} [delete]
func (a *SystemNoticeApi) DeleteNotice(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemNoticeService.DeleteNotice(id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// PublishNotice
// @Tags 系统管理-通知公告
// @Summary 发布公告
// @Produce json
// @Security BearerAuth
// @Param id path int true "公告ID"
// @Success 200 {object} res.Response "发布成功"
// @Router /api/v1/system/notices/{id}/publish [put]
func (a *SystemNoticeApi) PublishNotice(c *gin.Context) {
	userID, ok := requireNoticeUserID(c)
	if !ok {
		return
	}
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemNoticeService.PublishNotice(id, userID); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// OfflineNotice
// @Tags 系统管理-通知公告
// @Summary 下线公告
// @Produce json
// @Security BearerAuth
// @Param id path int true "公告ID"
// @Success 200 {object} res.Response "下线成功"
// @Router /api/v1/system/notices/{id}/offline [put]
func (a *SystemNoticeApi) OfflineNotice(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemNoticeService.OfflineNotice(id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// GetMessages
// @Tags 系统管理-通知公告
// @Summary 获取当前用户公告消息
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param unread query int false "仅未读：1是 0否"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemNoticeMessageRes}} "成功"
// @Router /api/v1/system/messages [get]
func (a *SystemNoticeApi) GetMessages(c *gin.Context) {
	userID, ok := requireNoticeUserID(c)
	if !ok {
		return
	}
	page, pageSize := parseSystemPagination(c)
	messages, total, err := systemNoticeService.ListMessages(userID, page, pageSize, c.Query("unread") == "1")
	if err != nil {
		res.Error(c, err)
		return
	}
	res.PageSuccess(c, messages, total, page, pageSize)
}

// GetUnreadCount
// @Tags 系统管理-通知公告
// @Summary 获取当前用户未读公告数
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response{data=map[string]int64} "成功"
// @Router /api/v1/system/messages/unread-count [get]
func (a *SystemNoticeApi) GetUnreadCount(c *gin.Context) {
	userID, ok := requireNoticeUserID(c)
	if !ok {
		return
	}
	count, err := systemNoticeService.UnreadCount(userID)
	if err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, map[string]int64{"count": count})
}

// MarkMessageRead
// @Tags 系统管理-通知公告
// @Summary 标记单条公告已读（幂等）
// @Produce json
// @Security BearerAuth
// @Param id path int true "公告ID"
// @Success 200 {object} res.Response "已读成功"
// @Router /api/v1/system/messages/{id}/read [put]
func (a *SystemNoticeApi) MarkMessageRead(c *gin.Context) {
	userID, ok := requireNoticeUserID(c)
	if !ok {
		return
	}
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}
	if err := systemNoticeService.MarkMessageRead(userID, id); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}

// MarkAllMessagesRead
// @Tags 系统管理-通知公告
// @Summary 全部公告标记已读（幂等）
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response "全部已读成功"
// @Router /api/v1/system/messages/read-all [put]
func (a *SystemNoticeApi) MarkAllMessagesRead(c *gin.Context) {
	userID, ok := requireNoticeUserID(c)
	if !ok {
		return
	}
	if err := systemNoticeService.MarkAllMessagesRead(userID); err != nil {
		res.Error(c, err)
		return
	}
	res.Success(c, nil)
}
