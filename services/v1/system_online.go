package v1

import (
	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	"time"

	"gorm.io/gorm"
)

// SystemOnlineService 在线用户会话服务
type SystemOnlineService struct{}

// CreateSession 登录签发 refreshToken 时写入会话记录。
// 必须返回 error：会话表同时是 RT 白名单，插入失败会让新 RT"出生即死"，
// 调用方必须中止登录而不是把无法刷新的 RT 发给用户
func (s *SystemOnlineService) CreateSession(jti string, userID uint, username, ip, userAgent string, expiresAt time.Time) error {
	return global.DB.Transaction(func(tx *gorm.DB) error {
		return insertSessionReplacingDevice(tx, newSession(jti, userID, username, ip, userAgent, expiresAt))
	})
}

// RotateSessionTx 在调用方事务内完成会话旋转：删除旧 jti 会话 + 插入新会话
// （含同设备顶替）。与拉黑旧 RT 放在同一事务中，任一步失败整体回滚，
// 旧 RT 未被消费、旧会话仍在，用户可直接重试，不会产生半状态
func (s *SystemOnlineService) RotateSessionTx(tx *gorm.DB, oldJTI, newJTI string, userID uint, username, ip, userAgent string, expiresAt time.Time) error {
	if oldJTI != "" {
		if err := tx.Where("jti = ?", oldJTI).Delete(&models.SystemLoginSession{}).Error; err != nil {
			return err
		}
	}
	return insertSessionReplacingDevice(tx, newSession(newJTI, userID, username, ip, userAgent, expiresAt))
}

func newSession(jti string, userID uint, username, ip, userAgent string, expiresAt time.Time) models.SystemLoginSession {
	now := models.LocalTime(time.Now())
	return models.SystemLoginSession{
		JTI:       jti,
		UserID:    userID,
		Username:  username,
		IP:        ip,
		UserAgent: userAgent,
		LoginTime: now,
		ExpiresAt: models.LocalTime(expiresAt),
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// insertSessionReplacingDevice 同设备（同用户+同IP+同UA）重新登录时顶替旧会话
// 而非新增，避免废弃会话无限累积；先删后插在同一事务内，失败整体回滚
func insertSessionReplacingDevice(tx *gorm.DB, session models.SystemLoginSession) error {
	if err := tx.Where("user_id = ? AND ip = ? AND user_agent = ?",
		session.UserID, session.IP, session.UserAgent).
		Delete(&models.SystemLoginSession{}).Error; err != nil {
		return err
	}
	return tx.Create(&session).Error
}

// SessionExistsByJTI 检查会话是否存在（refresh-token 端点的 RT 白名单校验：
// 会话表升级为白名单语义——旋转/登出/顶替删行后，旧 refreshToken 即使签名
// 有效、未被拉黑也一律拒绝，从根上解决"废弃凭证仍可用"问题）
func (s *SystemOnlineService) SessionExistsByJTI(jti string) (bool, error) {
	var count int64
	if err := global.DB.Model(&models.SystemLoginSession{}).
		Where("jti = ?", jti).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteSessionByJTI 登出/旋转时按 jti 删除会话记录
func (s *SystemOnlineService) DeleteSessionByJTI(jti string) {
	if jti == "" {
		return
	}
	if err := global.DB.Where("jti = ?", jti).Delete(&models.SystemLoginSession{}).Error; err != nil {
		global.Log.Errorf("删除登录会话失败(jti=%s): %v", jti, err)
	}
}

// GetOnlineUsers 分页查询有效会话（未过期）
func (s *SystemOnlineService) GetOnlineUsers(page, pageSize int) ([]models.SystemLoginSession, int64, error) {
	var sessions []models.SystemLoginSession
	var total int64

	query := global.DB.Model(&models.SystemLoginSession{}).Where("expires_at > ?", time.Now())
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := query.Order("login_time DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&sessions).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return sessions, total, nil
}

// GetKickTarget 校验踢人目标并返回目标用户ID（不执行踢出动作）：
// 会话存在性 + 最后一个超管保护（与 DeleteUser/UpdateUser 的判定一致）。
// 踢出动作由 api 层按"先递增 password_version、后删会话"的顺序编排——
// 若先删会话再递增失败，被踢者 token 仍有效却从在线列表消失（隐身在线）；
// 反向失败只是会话多留一行（无害，且本会话已随递增失效）
func (s *SystemOnlineService) GetKickTarget(sessionID uint) (uint, error) {
	var session models.SystemLoginSession
	if err := global.DB.First(&session, sessionID).Error; err != nil {
		return 0, res.NewAppError(res.ErrorCodeNotFound, "会话不存在或已下线")
	}

	// 最后一个超管保护（与 DeleteUser/UpdateUser 的判定一致）
	var targetUser models.SystemUser
	if err := global.DB.Preload("Role").First(&targetUser, session.UserID).Error; err == nil {
		if targetUser.Role.RoleCode == constants.RoleCodeAdmin {
			var adminRole models.SystemRole
			if err := global.DB.Where("role_code = ?", constants.RoleCodeAdmin).First(&adminRole).Error; err == nil {
				var adminCount int64
				global.DB.Model(&models.SystemUser{}).Where("role_id = ?", adminRole.ID).Count(&adminCount)
				if adminCount <= 1 {
					return 0, res.NewAppError(res.ErrorCodeBusinessError, "不能强制下线最后一个超级管理员")
				}
			}
		}
	}
	return session.UserID, nil
}

// CascadeDeleteSessions 删除指定用户的全部登录会话（踢人编排的第二步）
func (s *SystemOnlineService) CascadeDeleteSessions(userIDs ...uint) {
	cascadeDeleteSessions(userIDs...)
}

// cascadeDeleteSessions 级联删除用户的全部登录会话（best-effort）
// 用于踢人/删除/禁用/改密后清理"幽灵会话"：这些操作已使 token 失效（软删/禁用被
// JWTAuth 拒绝、踢人/改密递增 password_version），会话行残留只会让在线列表显示
// 已下线的用户。清理失败仅告警，不影响已成功的主操作。
func cascadeDeleteSessions(userIDs ...uint) {
	if len(userIDs) == 0 {
		return
	}
	if err := global.DB.Where("user_id IN ?", userIDs).Delete(&models.SystemLoginSession{}).Error; err != nil {
		global.Log.Warnf("级联清理登录会话失败(userIDs=%v): %v", userIDs, err)
	}
}

// CascadeDeleteUserSessions 导出版级联清理（供 services 包外的改密路径使用，
// 如 flag 的重置管理员密码）
func CascadeDeleteUserSessions(userIDs ...uint) {
	cascadeDeleteSessions(userIDs...)
}

// CleanExpiredSessions 清理已过期会话（由定期清理任务调用）
func (s *SystemOnlineService) CleanExpiredSessions() error {
	return global.DB.Where("expires_at <= ?", time.Now()).Delete(&models.SystemLoginSession{}).Error
}
