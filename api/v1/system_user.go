package v1

import (
	"go-vue-admin/global"
	"go-vue-admin/middleware"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
	"go-vue-admin/util"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
)

type SystemUserApi struct{}

// ==================== 认证相关 ====================

// Login
// @Tags 系统管理-认证
// @Summary 用户登录
// @Description 用户登录接口，需要验证码，返回双Token（短期accessToken + 长期refreshToken）
// @Accept json
// @Produce json
// @Param data body models.SystemUserLoginReq true "登录参数（含验证码）"
// @Success 200 {object} res.Response{data=models.SystemUserLoginRes} "登录成功"
// @Failure 400 {object} res.Response "请求参数错误/验证码错误"
// @Failure 401 {object} res.Response "登录失败，用户名或密码错误"
// @Failure 423 {object} res.Response "账户已被锁定"
// @Router /api/v1/system/login [post]
func (a *SystemUserApi) Login(c *gin.Context) {
	var req models.SystemUserLoginReq
	if err := c.ShouldBindWith(&req, binding.JSON); err != nil {
		res.ValidationError(c, err)
		return
	}

	// 获取客户端信息（用于登录日志）
	userAgent := c.Request.UserAgent()
	resp, err := systemUserService.Login(&req, c.ClientIP(), userAgent)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, resp)
}

// Logout
// @Tags 系统管理-认证
// @Summary 用户登出
// @Description 用户登出，accessToken 与 refreshToken 均被加入黑名单（refreshToken 经 X-Refresh-Token 头携带）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response "登出成功"
// @Router /api/v1/system/logout [post]
func (a *SystemUserApi) Logout(c *gin.Context) {
	middleware.LogoutHandler(c)
}

// RefreshToken
// @Tags 系统管理-认证
// @Summary 刷新Token
// @Description 使用 refreshToken 换取新的 accessToken/refreshToken。refreshToken 必须有效且未被注销。
// @Accept json
// @Produce json
// @Param Authorization header string true "Bearer refreshToken"
// @Success 200 {object} res.Response{data=models.SystemUserLoginRes} "刷新成功"
// @Failure 401 {object} res.Response "token无效或已过期/已被注销/用户已禁用"
// @Router /api/v1/system/refresh-token [post]
func (a *SystemUserApi) RefreshToken(c *gin.Context) {
	authHeader := c.Request.Header.Get("Authorization")
	if authHeader == "" {
		res.Unauthorized(c, "请求未携带token")
		return
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if !(len(parts) == 2 && parts[0] == "Bearer") {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "token格式错误")
		return
	}

	refreshTokenString := parts[1]
	j := util.NewJWT()

	// 1. 解析 refreshToken（签名必须有效；refreshToken 过期后不允许刷新，必须重新登录）
	claims, err := j.ParseToken(refreshTokenString)
	if err != nil {
		if err == util.TokenExpired {
			res.FailWithMessage(c, res.ErrorCodeTokenExpired, "登录已过期，请重新登录")
		} else {
			res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "token无效: "+err.Error())
		}
		return
	}

	// 2. 必须是 refreshToken 才能调用刷新接口
	if claims.TokenType != util.TokenTypeRefresh {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "请使用 refreshToken 调用刷新接口")
		return
	}

	// 3. 检查黑名单（查询故障 fail-close 返回 500，不放行）
	tb := &middleware.TokenBlacklist{}
	blacklisted, err := tb.IsBlacklisted(refreshTokenString)
	if err != nil {
		global.Log.Errorf("检查refreshToken黑名单失败: %v", err)
		res.Fail(c, res.ErrorCodeInternalServer)
		return
	}
	if blacklisted {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "token已被注销")
		return
	}

	// 3.5 会话白名单校验：jti 必须存在于登录会话表。
	// 会话表即 RT 白名单——旋转/登出/同设备顶替都会删除旧 jti 行，
	// 旧 refreshToken 即使签名有效、未被拉黑也一律拒绝。
	// 注意升级影响：jti 为空的是会话功能上线前签发的旧版 token，一律拒绝并要求重新登录
	jti := claims.RegisteredClaims.ID
	if jti == "" {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "会话已失效，请重新登录")
		return
	}
	sessionExists, err := systemOnlineService.SessionExistsByJTI(jti)
	if err != nil {
		global.Log.Errorf("检查登录会话失败: %v", err)
		res.Fail(c, res.ErrorCodeInternalServer)
		return
	}
	if !sessionExists {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "会话已失效，请重新登录")
		return
	}

	// 4. 查询用户并校验状态、密码版本、锁定状态
	var user models.SystemUser
	if err := global.DB.Select("id", "username", "password_version", "status", "locked_until", "role_id").First(&user, claims.UserID).Error; err != nil {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "用户不存在")
		return
	}

	if user.PasswordVersion != claims.PasswordVersion {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "密码已修改，请重新登录")
		return
	}

	if user.Status != constants.UserStatusEnabled {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "用户已被禁用")
		return
	}

	if user.LockedUntil != nil && time.Time(*user.LockedUntil).After(time.Now()) {
		res.FailWithMessage(c, res.ErrorCodeAccountLocked, "账户已被锁定")
		return
	}

	// 校验角色状态（与 JWTAuth 中间件判定一致，角色禁用后不得再换发）
	var role models.SystemRole
	if err := global.DB.Select("status").First(&role, user.RoleID).Error; err != nil {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "角色不存在，请联系管理员")
		return
	}
	if role.Status != constants.RoleStatusEnabled {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "角色已被禁用，请联系管理员")
		return
	}

	// 5. 使用锁防止并发刷新产生多个新 token
	if !middleware.TryLockRefresh(claims.UserID) {
		res.FailWithMessage(c, res.ErrorCodeTooManyRequests, "刷新过于频繁，请稍后重试")
		return
	}
	defer func() {
		// 刷新完成后立即释放锁
		middleware.ReleaseRefreshLock(claims.UserID)
	}()

	// 6. 获锁后复查（防并发绕过）：同一旧 RT 的并发第二个请求在锁外已通过
	// 第 3/3.5 步检查，获锁时第一个请求可能已完成旋转——复查黑名单与会话白名单，
	// 命中即拒绝。与 JWTAuth 自动刷新"签发后立即释放锁"的修复兼容：
	// 那里的锁粒度是"签发期间"，这里的复查针对的是已完成的旋转
	blacklisted, err = tb.IsBlacklisted(refreshTokenString)
	if err != nil {
		global.Log.Errorf("复查refreshToken黑名单失败: %v", err)
		res.Fail(c, res.ErrorCodeInternalServer)
		return
	}
	if blacklisted {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "token已被注销")
		return
	}
	sessionExists, err = systemOnlineService.SessionExistsByJTI(jti)
	if err != nil {
		global.Log.Errorf("复查登录会话失败: %v", err)
		res.Fail(c, res.ErrorCodeInternalServer)
		return
	}
	if !sessionExists {
		res.FailWithMessage(c, res.ErrorCodeTokenInvalid, "会话已失效，请重新登录")
		return
	}

	// 7. 先在内存签发新 token 对（纯计算，不碰 DB；签发失败直接中止，无副作用）
	baseClaims := util.CustomClaims{
		UserID:          user.ID,
		Username:        user.Username,
		RoleID:          user.RoleID,
		PasswordVersion: user.PasswordVersion,
	}
	accessClaims := j.CreateAccessClaims(baseClaims)
	newAccessToken, err := j.CreateToken(accessClaims)
	if err != nil {
		res.FailWithMessage(c, res.ErrorCodeInternalServer, "token生成失败: "+err.Error())
		return
	}
	refreshClaims := j.CreateRefreshClaims(baseClaims)
	// 新会话 jti（写入 refreshToken 的 jti claim）
	refreshClaims.RegisteredClaims.ID = util.GenerateUUID()
	newRefreshToken, err := j.CreateToken(refreshClaims)
	if err != nil {
		res.FailWithMessage(c, res.ErrorCodeInternalServer, "token生成失败: "+err.Error())
		return
	}

	// 8. 拉黑旧 RT + 删旧会话 + 插新会话放在同一事务：
	// 三者同生共死——任一步失败整体回滚，旧 RT 未被拉黑、旧会话未被删，
	// 用户可直接重试；会话表是 RT 白名单，绝不能出现"旧 RT 已消费但新 RT 不在白名单"的半状态
	var oldJTI = jti
	if err := global.DB.Transaction(func(tx *gorm.DB) error {
		if claims.ExpiresAt != nil {
			if err := tb.AddToBlacklistWithTypeTx(tx, refreshTokenString, util.TokenTypeRefresh, claims.UserID, claims.ExpiresAt.Time); err != nil {
				return err
			}
		}
		return systemOnlineService.RotateSessionTx(tx, oldJTI, refreshClaims.RegisteredClaims.ID,
			user.ID, user.Username, c.ClientIP(), c.Request.UserAgent(), refreshClaims.ExpiresAt.Time)
	}); err != nil {
		global.Log.Errorf("刷新旋转事务失败: %v", err)
		res.FailWithMessage(c, res.ErrorCodeInternalServer, "刷新失败，请重试")
		return
	}

	// 补记操作日志：refresh-token 不在操作日志中间件覆盖内（频率高，内容从简）
	middleware.RecordAuthOperationLog(c, user.ID, user.Username, "/api/v1/system/refresh-token", 1, "")

	res.Success(c, map[string]interface{}{
		"accessToken":      newAccessToken,
		"expiresAt":        accessClaims.ExpiresAt.Unix(),
		"refreshToken":     newRefreshToken,
		"refreshExpiresAt": refreshClaims.ExpiresAt.Unix(),
	})
}

// GetUserInfo
// @Tags 系统管理-认证
// @Summary 获取当前用户信息
// @Description 获取当前登录用户的详细信息
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response{data=models.SystemUser} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/users/info [get]
func (a *SystemUserApi) GetUserInfo(c *gin.Context) {
	userId, exists := c.Get("userId")
	if !exists {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	uid, ok := userId.(uint)
	if !ok {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	user, err := systemUserService.GetUserInfo(uid)
	if err != nil {
		res.Fail(c, res.ErrorCodeUserNotExist)
		return
	}

	res.Success(c, user)
}

// GetAsyncRoutes
// @Tags 系统管理-认证
// @Summary 获取动态路由
// @Description 获取当前登录用户的动态路由菜单
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response{data=[]map[string]interface{}} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/routes [get]
func (a *SystemUserApi) GetAsyncRoutes(c *gin.Context) {
	userId, exists := c.Get("userId")
	if !exists {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	uid, ok := userId.(uint)
	if !ok {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	routes, err := systemUserService.GetAsyncRoutes(uid)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, routes)
}

// ==================== 用户管理 ====================

// GetUserList
// @Tags 系统管理-用户
// @Summary 获取用户列表
// @Description 分页获取系统用户列表，支持关键词搜索和状态筛选
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param pageSize query int false "每页数量，默认10，最大100"
// @Param keyword query string false "关键词（用户名/昵称/手机号）"
// @Param status query string false "状态：1启用 2禁用"
// @Success 200 {object} res.Response{data=res.PageResult{list=[]models.SystemUser}} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/users [get]
func (a *SystemUserApi) GetUserList(c *gin.Context) {
	page := util.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := util.StringToInt(c.DefaultQuery("pageSize", "10"))

	// 限制分页大小，防止性能问题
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

	keyword := c.Query("keyword")
	status := c.Query("status")

	users, total, err := systemUserService.GetUserList(page, pageSize, keyword, status)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.PageSuccess(c, users, total, page, pageSize)
}

// CreateUser
// @Tags 系统管理-用户
// @Summary 创建用户
// @Description 创建新用户，用户名不能重复
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemUserReq true "用户数据"
// @Success 200 {object} res.Response{data=uint} "创建成功，返回用户ID"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/users [post]
func (a *SystemUserApi) CreateUser(c *gin.Context) {
	var req models.SystemUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	// 检查用户名是否已存在
	if systemUserService.CheckUserExist(req.Username) {
		res.Fail(c, res.ErrorCodeUserExist)
		return
	}

	id, err := systemUserService.CreateUser(&req)
	if err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, id)
}

// UpdateUser
// @Tags 系统管理-用户
// @Summary 更新用户
// @Description 更新用户信息，用户名不能与其他用户重复。管理员可通过此接口修改密码（传入 password 字段）。
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "用户ID"
// @Param data body models.SystemUserUpdateReq true "用户数据"
// @Success 200 {object} res.Response "更新成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "用户不存在"
// @Router /api/v1/system/users/{id} [put]
func (a *SystemUserApi) UpdateUser(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	var req models.SystemUserUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	req.ID = id

	targetUser, err := systemUserService.GetUserByID(req.ID)
	if err != nil {
		res.Fail(c, res.ErrorCodeUserNotExist)
		return
	}

	// 超级管理员保护：禁止禁用或降级最后一个超级管理员（与 DeleteUser 的保护一致）
	if targetUser.Role.RoleCode == constants.RoleCodeAdmin {
		var adminRole models.SystemRole
		if err := global.DB.Where("role_code = ?", constants.RoleCodeAdmin).First(&adminRole).Error; err == nil {
			var adminCount int64
			global.DB.Model(&models.SystemUser{}).Where("role_id = ?", adminRole.ID).Count(&adminCount)
			if adminCount <= 1 {
				if req.Status == 2 {
					res.FailWithMessage(c, res.ErrorCodeBusinessError, "不能禁用最后一个超级管理员")
					return
				}
				if req.RoleID != 0 && req.RoleID != adminRole.ID {
					res.FailWithMessage(c, res.ErrorCodeBusinessError, "不能将最后一个超级管理员降级为其他角色")
					return
				}
			}
		}
	}

	if req.Username != "" && systemUserService.CheckUserExistExceptID(req.Username, req.ID) {
		res.Fail(c, res.ErrorCodeUserExist)
		return
	}

	if err := systemUserService.UpdateUser(&req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// DeleteUser
// @Tags 系统管理-用户
// @Summary 删除用户
// @Description 根据ID删除用户（物理删除）
// @Produce json
// @Security BearerAuth
// @Param id path int true "用户ID"
// @Success 200 {object} res.Response "删除成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "用户不存在"
// @Router /api/v1/system/users/{id} [delete]
func (a *SystemUserApi) DeleteUser(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	// 禁止删除当前登录用户自身
	currentUserId, exists := c.Get("userId")
	if exists {
		if uid, ok := currentUserId.(uint); ok && uid == id {
			res.FailWithMessage(c, res.ErrorCodeBusinessError, "不能删除当前登录用户")
			return
		}
	}

	// 禁止删除最后一个超级管理员
	var targetUser models.SystemUser
	if err := global.DB.Preload("Role").First(&targetUser, id).Error; err != nil {
		res.Fail(c, res.ErrorCodeUserNotExist)
		return
	}
	if targetUser.Role.RoleCode == constants.RoleCodeAdmin {
		var adminRole models.SystemRole
		if err := global.DB.Where("role_code = ?", constants.RoleCodeAdmin).First(&adminRole).Error; err == nil {
			var adminCount int64
			global.DB.Model(&models.SystemUser{}).Where("role_id = ?", adminRole.ID).Count(&adminCount)
			if adminCount <= 1 {
				res.FailWithMessage(c, res.ErrorCodeBusinessError, "不能删除最后一个超级管理员")
				return
			}
		}
	}

	if err := systemUserService.DeleteUser(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// UnlockUser
// @Tags 系统管理-用户
// @Summary 解锁用户账户
// @Description 清零指定用户的连续登录失败计数与锁定状态（管理员解锁被锁定的账户）
// @Produce json
// @Security BearerAuth
// @Param id path int true "用户ID"
// @Success 200 {object} res.Response "解锁成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Failure 404 {object} res.Response "用户不存在"
// @Router /api/v1/system/users/{id}/unlock [put]
func (a *SystemUserApi) UnlockUser(c *gin.Context) {
	id := util.StringToUint(c.Param("id"))
	if id == 0 {
		res.Fail(c, res.ErrorCodeParamInvalid)
		return
	}

	if err := systemUserService.UnlockUser(id); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// BatchDeleteUsers
// @Tags 系统管理-用户
// @Summary 批量删除用户
// @Description 批量软删除用户（全部校验通过才执行，任一失败整体不删）；禁止删除内置管理员(id=1)、当前登录用户与超级管理员
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemUserBatchIDsReq true "用户ID列表"
// @Success 200 {object} res.Response "删除成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/users/batch [delete]
func (a *SystemUserApi) BatchDeleteUsers(c *gin.Context) {
	var req models.SystemUserBatchIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	operatorID, _ := c.Get("userId")
	uid, _ := operatorID.(uint)
	if err := systemUserService.BatchDeleteUsers(req.IDs, uid); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// BatchUpdateUserStatus
// @Tags 系统管理-用户
// @Summary 批量启用/禁用用户
// @Description 批量修改用户状态（全部校验通过才执行）；禁用场景禁止操作内置管理员(id=1)与当前登录用户
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemUserBatchStatusReq true "用户ID列表与目标状态"
// @Success 200 {object} res.Response "操作成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/users/batch-status [put]
func (a *SystemUserApi) BatchUpdateUserStatus(c *gin.Context) {
	var req models.SystemUserBatchStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	operatorID, _ := c.Get("userId")
	uid, _ := operatorID.(uint)
	if err := systemUserService.BatchUpdateUserStatus(req.IDs, req.Status, uid); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// UpdateCurrentUser
// @Tags 系统管理-用户
// @Summary 更新当前用户信息
// @Description 当前登录用户更新自己的个人信息（昵称、头像、手机号、邮箱）
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemUserProfileReq true "个人信息"
// @Success 200 {object} res.Response "更新成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/users/profile [put]
func (a *SystemUserApi) UpdateCurrentUser(c *gin.Context) {
	userId, exists := c.Get("userId")
	if !exists {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	uid, ok := userId.(uint)
	if !ok {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	var req models.SystemUserProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemUserService.UpdateCurrentUser(uid, &req); err != nil {
		res.Error(c, err)
		return
	}

	res.Success(c, nil)
}

// UpdateCurrentUserPassword
// @Tags 系统管理-用户
// @Summary 修改当前用户密码
// @Description 当前登录用户修改自己的密码，需要验证原密码
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param data body models.SystemUserPasswordReq true "密码数据"
// @Success 200 {object} res.Response "修改成功"
// @Failure 400 {object} res.Response "请求参数错误"
// @Failure 401 {object} res.Response "未登录或token过期/原密码错误"
// @Router /api/v1/system/users/password [put]
func (a *SystemUserApi) UpdateCurrentUserPassword(c *gin.Context) {
	userId, exists := c.Get("userId")
	if !exists {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	uid, ok := userId.(uint)
	if !ok {
		res.Fail(c, res.ErrorCodeUnauthorized)
		return
	}

	var req models.SystemUserPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		res.ValidationError(c, err)
		return
	}

	if err := systemUserService.UpdateCurrentUserPassword(uid, req.OldPassword, req.NewPassword); err != nil {
		res.FailWithMessage(c, res.ErrorCodeBusinessError, err.Error())
		return
	}

	res.Success(c, nil)
}
