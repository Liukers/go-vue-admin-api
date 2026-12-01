package v1

import (
	"go-vue-admin/middleware"
	"go-vue-admin/models/res"
	"go-vue-admin/util"

	"github.com/gin-gonic/gin"
)

// SystemOnlineApi 在线用户接口
type SystemOnlineApi struct{}

// GetOnlineUsers
// @Tags 系统管理-在线用户
// @Summary 获取在线用户列表
// @Description 分页查询有效登录会话（未过期），包含用户、IP、UA、登录时间
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemLoginSession}} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/online-users [get]
func (a *SystemOnlineApi) GetOnlineUsers(c *gin.Context) {
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))

	const maxPageSize = 100
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if page < 1 {
		page = 1
	}

	sessions, total, err := systemOnlineService.GetOnlineUsers(page, pageSize)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, sessions, total, page, pageSize)
}

// KickUser
// @Tags 系统管理-在线用户
// @Summary 强制用户下线
// @Description 删除该用户的全部登录会话并递增其密码版本号，使其所有 token 立即失效（多端同时下线）；最后一个超级管理员不可被踢
// @Produce json
// @Security BearerAuth
// @Param id path int true "会话ID"
// @Success 200 {object} res.Response "已强制下线"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "会话不存在或已下线"
// @Router /api/v1/system/online-users/{id} [delete]
func (a *SystemOnlineApi) KickUser(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	userID, err := systemOnlineService.GetKickTarget(id)
	if err != nil {
		res.Error(c, err)
		return
	}

	// 先递增 password_version 使该用户所有 token 立即失效（踢人生效的关键）：
	// 若这步失败，会话原样保留、用户仍在线可见，不会出现"隐身在线"
	if err := middleware.InvalidateUserTokens(userID); err != nil {
		res.Error(c, err)
		return
	}

	// 再清理该用户全部会话（best-effort：失败仅多留一行已失效的会话记录）
	systemOnlineService.CascadeDeleteSessions(userID)

	res.Success(c, nil)
}
