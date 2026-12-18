package middleware

import (
	"context"
	"errors"
	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
	v1 "go-vue-admin/services/v1"
	"go-vue-admin/util"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// blacklistTableReady 标记黑名单表是否已在启动时初始化成功
var blacklistTableReady atomic.Bool

// createBlacklistTableSQL 黑名单建表语句
const createBlacklistTableSQL = `
CREATE TABLE IF NOT EXISTS token_blacklist (
	id BIGINT PRIMARY KEY AUTO_INCREMENT,
	token VARCHAR(512) NOT NULL UNIQUE COMMENT 'Token字符串',
	token_type VARCHAR(32) NOT NULL DEFAULT 'access' COMMENT 'Token类型: access/refresh',
	user_id BIGINT DEFAULT 0 COMMENT '所属用户ID，用于按用户批量踢出',
	expires_at DATETIME NOT NULL COMMENT 'Token过期时间',
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '加入黑名单时间',
	INDEX idx_expires (expires_at),
	INDEX idx_user_id (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='Token黑名单表';
`

// TokenBlacklist Token黑名单管理
type TokenBlacklist struct{}

// InitTokenBlacklistTable 启动时初始化token黑名单表
// 应在服务启动阶段调用且失败即退出（黑名单表不可用时继续运行会让黑名单静默失效）
func InitTokenBlacklistTable() error {
	if blacklistTableReady.Load() {
		return nil
	}
	if err := global.DB.Exec(createBlacklistTableSQL).Error; err != nil {
		return err
	}
	// 兼容旧表结构：尝试添加 token_type / user_id 列及索引，列已存在时忽略 MySQL 1060 错误
	upgradeColumns := []string{
		"ALTER TABLE token_blacklist ADD COLUMN token_type VARCHAR(32) NOT NULL DEFAULT 'access' COMMENT 'Token类型: access/refresh'",
		"ALTER TABLE token_blacklist ADD COLUMN user_id BIGINT DEFAULT 0 COMMENT '所属用户ID，用于按用户批量踢出'",
		"ALTER TABLE token_blacklist ADD INDEX idx_user_id (user_id)",
	}
	for _, sql := range upgradeColumns {
		if err := global.DB.Exec(sql).Error; err != nil {
			// 1060 = duplicate column, 1061 = duplicate key name; 视为已升级，忽略
			if !strings.Contains(err.Error(), "1060") && !strings.Contains(err.Error(), "1061") && !strings.Contains(err.Error(), "Duplicate") {
				return err
			}
		}
	}
	blacklistTableReady.Store(true)
	return nil
}

// StartTokenBlacklistCleanup 定期清理过期黑名单记录、过期刷新锁与过期登录会话（直到 ctx 取消）
func StartTokenBlacklistCleanup(ctx context.Context, interval time.Duration) {
	cleanup := func() {
		tb := &TokenBlacklist{}
		if err := tb.CleanupExpired(); err != nil {
			global.Log.Warnf("清理过期token黑名单失败: %v", err)
		}
		sweepExpiredRefreshLocks()
		// 过期会话不会被查询命中，定期删除防止表膨胀
		sessionSvc := &v1.SystemOnlineService{}
		if err := sessionSvc.CleanExpiredSessions(); err != nil {
			global.Log.Warnf("清理过期登录会话失败: %v", err)
		}
	}
	cleanup()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanup()
		}
	}
}

// AddToBlacklist 将token加入黑名单
func (tb *TokenBlacklist) AddToBlacklist(token string, expiresAt time.Time) error {
	return tb.AddToBlacklistWithType(token, "access", 0, expiresAt)
}

// AddToBlacklistWithType 将指定类型的token加入黑名单
// tokenBlacklistRow 黑名单表行（仅用于幂等插入；
// 用 GORM 的 OnConflict 而非手写 INSERT IGNORE——后者是 MySQL 方言，
// 方言中立的写法让 sqlite 测试库可以走真实插入路径）
type tokenBlacklistRow struct {
	Token     string    `gorm:"column:token"`
	TokenType string    `gorm:"column:token_type"`
	UserID    uint      `gorm:"column:user_id"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (tokenBlacklistRow) TableName() string { return "token_blacklist" }

func (tb *TokenBlacklist) AddToBlacklistWithType(token string, tokenType string, userID uint, expiresAt time.Time) error {
	return tb.AddToBlacklistWithTypeTx(global.DB, token, tokenType, userID, expiresAt)
}

// AddToBlacklistWithTypeTx 在调用方事务内幂等插入黑名单（token 刷新旋转需要
// 与删旧会话/插新会话同生共死）
func (tb *TokenBlacklist) AddToBlacklistWithTypeTx(tx *gorm.DB, token string, tokenType string, userID uint, expiresAt time.Time) error {
	if !blacklistTableReady.Load() {
		return errors.New("token黑名单表未初始化")
	}
	if tokenType == "" {
		tokenType = "access"
	}

	// 幂等插入：token 唯一索引冲突时忽略（登出与自动刷新可能同时拉黑同一 token）
	row := tokenBlacklistRow{Token: token, TokenType: tokenType, UserID: userID, ExpiresAt: expiresAt}
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		global.Log.Errorf("添加token到黑名单失败: %v", result.Error)
		return result.Error
	}
	return nil
}

// InvalidateUserTokens 吊销指定用户的全部 token（踢人下线的生效机制）
// 实现方式是递增该用户的 password_version：JWTAuth 中间件会对比 token 中的
// password_version 与数据库当前值，不匹配即拒绝，因此该用户已签发的所有
// accessToken/refreshToken 立即全部失效。黑名单是按 token 精确匹配的，
// 无法在未收集到全部 token 的情况下按用户吊销，故不挂在 TokenBlacklist 上
// （主操作在 system_user 表），作为 middleware 包级函数供 api 层调用。
// 递增密码版本后顺带清理该用户的黑名单残留记录。
func InvalidateUserTokens(userID uint) error {
	// 注意：本函数不检查 blacklistTableReady——主操作是递增 system_user 的
	// password_version（踢人生效的关键），与黑名单表是否就绪无关；
	// 黑名单残留清理是附属动作，表缺失时仅 Warn 不影响主流程
	result := global.DB.Model(&models.SystemUser{}).
		Where("id = ?", userID).
		Update("password_version", gorm.Expr("password_version + 1"))
	if result.Error != nil {
		global.Log.Errorf("踢用户下线失败（递增password_version）: %v", result.Error)
		return result.Error
	}
	if result.RowsAffected == 0 {
		global.Log.Warnf("踢用户下线: 未找到用户 %d，可能已被删除", userID)
	} else {
		global.Log.Infof("用户 %d 已被踢下线（password_version 已递增，其所有token立即失效）", userID)
	}

	// 清理该用户的黑名单残留记录（其中的 token 已因密码版本失效，无保留必要）
	if err := global.DB.Exec("DELETE FROM token_blacklist WHERE user_id = ?", userID).Error; err != nil {
		global.Log.Warnf("清理用户 %d 的黑名单记录失败: %v", userID, err)
	}
	return nil
}

// IsBlacklisted 检查token是否在黑名单中
// 仅按token匹配（不带过期时间条件）：登出时会拉黑已过期token，若按expires_at
// 过滤则这些记录查不到，黑名单会漏判；过期旧记录由 CleanupExpired 统一清理。
// 查询出错（含表未初始化）返回 error——黑名单是认证链路的安全组件，
// 故障时必须 fail-close 由调用方拒绝请求，不能静默放行
func (tb *TokenBlacklist) IsBlacklisted(token string) (bool, error) {
	if !blacklistTableReady.Load() {
		return false, errors.New("token黑名单表未初始化")
	}

	var count int64
	result := global.DB.Raw(
		"SELECT COUNT(*) FROM token_blacklist WHERE token = ?",
		token,
	).Scan(&count)
	if result.Error != nil {
		return false, result.Error
	}

	return count > 0, nil
}

// CleanupExpired 清理过期时间已超过刷新宽限期的黑名单记录
// 建议定期调用（如每天一次）
func (tb *TokenBlacklist) CleanupExpired() error {
	cutoff := time.Now().Add(-util.RefreshGracePeriod)
	return global.DB.Exec("DELETE FROM token_blacklist WHERE expires_at <= ?", cutoff).Error
}

// TokenBlacklistMiddleware Token黑名单检查中间件
func TokenBlacklistMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Next()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.Next()
			return
		}

		token := parts[1]
		tb := &TokenBlacklist{}

		blacklisted, err := tb.IsBlacklisted(token)
		if err != nil {
			// 黑名单查询故障时拒绝请求（fail-close）：放行会让被注销的
			// token 在故障窗口内复活，宁可暂时不可用也不放开安全闸门
			global.Log.Errorf("检查token黑名单失败: %v", err)
			res.Fail(c, res.ErrorCodeInternalServer)
			c.Abort()
			return
		}
		if blacklisted {
			res.Fail(c, res.ErrorCodeTokenInvalid)
			c.Abort()
			return
		}

		c.Next()
	}
}

// LogoutHandler 登出处理
// 同时拉黑 accessToken 与可选的 refreshToken，前端需在 X-Refresh-Token header 中携带 refreshToken
func LogoutHandler(c *gin.Context) {
	authHeader := c.GetHeader("Authorization")
	refreshToken := c.GetHeader("X-Refresh-Token")

	j := util.NewJWT()
	tb := &TokenBlacklist{}

	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && parts[0] == "Bearer" {
			accessToken := parts[1]
			// 忽略过期校验解析：过期token登出同样要进黑名单，
			// 否则其在刷新宽限期内仍可用于 refresh-token 换发新token
			if claims, err := j.ParseTokenIgnoreExpiry(accessToken); err == nil && claims.ExpiresAt != nil {
				if err := tb.AddToBlacklistWithType(accessToken, util.TokenTypeAccess, claims.UserID, claims.ExpiresAt.Time); err != nil {
					global.Log.Errorf("添加accessToken到黑名单失败: %v", err)
				}
			}
		}
	}

	if refreshToken != "" {
		if claims, err := j.ParseTokenIgnoreExpiry(refreshToken); err == nil && claims.ExpiresAt != nil {
			if err := tb.AddToBlacklistWithType(refreshToken, util.TokenTypeRefresh, claims.UserID, claims.ExpiresAt.Time); err != nil {
				global.Log.Errorf("添加refreshToken到黑名单失败: %v", err)
			}
			// 登出即结束会话：删除在线会话记录
			sessionSvc := &v1.SystemOnlineService{}
			sessionSvc.DeleteSessionByJTI(claims.RegisteredClaims.ID)
		}
	}

	res.Success(c, nil)
}

// SetBlacklistReadyForTest 仅供跨包测试注入黑名单表就绪状态。
// 生产代码不得调用——就绪状态只能由 InitTokenBlacklistTable 设置
func SetBlacklistReadyForTest(ready bool) {
	blacklistTableReady.Store(ready)
}
