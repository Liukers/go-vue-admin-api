package util

import (
	"sync"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
)

// roleNameCache 角色名称缓存，用于操作日志展示。
// 角色名极少变更，但为免改名后长期不一致，提供按角色ID删除和全量清理能力。
var roleNameCache sync.Map // map[uint]string

// GetRoleName 从缓存或数据库获取角色名称
func GetRoleName(roleId uint) string {
	if roleId == 0 {
		return ""
	}
	if cached, ok := roleNameCache.Load(roleId); ok {
		return cached.(string)
	}
	var role models.SystemRole
	if err := global.DB.First(&role, roleId).Error; err != nil {
		global.Log.Warnf("查询角色失败: %v", err)
		return ""
	}
	roleNameCache.Store(roleId, role.RoleName)
	return role.RoleName
}

// ClearRoleNameCache 清空所有角色名称缓存
func ClearRoleNameCache() {
	roleNameCache = sync.Map{}
}

// RemoveRoleNameCache 按角色ID删除缓存
func RemoveRoleNameCache(roleId uint) {
	roleNameCache.Delete(roleId)
}

// StartRoleNameCacheInvalidator 启动一个后台任务，定期全量清理角色名缓存，
// 防止极长时间运行后缓存与数据库严重不一致。保留时间建议不超过 1 小时。
func StartRoleNameCacheInvalidator() {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			ClearRoleNameCache()
		}
	}()
}
