package models

// DefaultMenuSeed 默认菜单种子定义
// Key 为菜单唯一标识：目录/菜单使用前端路由 Path，按钮使用 Perm
// ParentKey 引用父级的 Key，插入时解析为实际的 ParentID
type DefaultMenuSeed struct {
	Key       string
	ParentKey string
	Menu      SystemMenu
}

// DefaultMenuSeeds 系统默认菜单（目录/菜单/按钮）
// 新装数据库全量创建；老库升级时按 Key 幂等补齐缺失项并回填 api_path/method
// 菜单/按钮的 ApiPath 支持 keyMatch2 路径参数写法（如 /api/v1/system/users/:id）
var DefaultMenuSeeds = []DefaultMenuSeed{
	// ==================== 目录 ====================
	{Key: "/system", Menu: SystemMenu{MenuName: "系统管理", MenuType: 1, Icon: "ri:settings-3-line", Path: "/system", Perm: "system:view", Sort: 1, Status: 1, Visible: 1}},

	// ==================== 菜单 ====================
	{Key: "/system/user", ParentKey: "/system", Menu: SystemMenu{MenuName: "用户管理", MenuType: 2, Icon: "ri:admin-line", Path: "/system/user", Component: "system/user/index", Perm: "system:user:view", ApiPath: "/api/v1/system/users", Method: "GET", Sort: 1, Status: 1, Visible: 1}},
	{Key: "/system/role", ParentKey: "/system", Menu: SystemMenu{MenuName: "角色管理", MenuType: 2, Icon: "ri:shield-keyhole-line", Path: "/system/role", Component: "system/role/index", Perm: "system:role:view", ApiPath: "/api/v1/system/roles", Method: "GET", Sort: 2, Status: 1, Visible: 1}},
	{Key: "/system/menu", ParentKey: "/system", Menu: SystemMenu{MenuName: "菜单管理", MenuType: 2, Icon: "ep:menu", Path: "/system/menu", Component: "system/menu/index", Perm: "system:menu:view", ApiPath: "/api/v1/system/menus", Method: "GET", Sort: 3, Status: 1, Visible: 1}},
	{Key: "/system/setting", ParentKey: "/system", Menu: SystemMenu{MenuName: "系统设置", MenuType: 2, Icon: "ri:settings-4-line", Path: "/system/setting", Component: "system/setting/index", Perm: "system:setting:view", ApiPath: "/api/v1/system/settings", Method: "GET", Sort: 4, Status: 1, Visible: 1}},
	{Key: "/system/log/operation", ParentKey: "/system", Menu: SystemMenu{MenuName: "操作日志", MenuType: 2, Icon: "ri:file-list-line", Path: "/system/log/operation", Component: "system/log/operation", Perm: "system:log:operation:view", ApiPath: "/api/v1/system/operation-logs", Method: "GET", Sort: 5, Status: 1, Visible: 1}},
	{Key: "/system/log/login", ParentKey: "/system", Menu: SystemMenu{MenuName: "登录日志", MenuType: 2, Icon: "ri:login-box-line", Path: "/system/log/login", Component: "system/log/login", Perm: "system:log:login:view", ApiPath: "/api/v1/system/login-logs", Method: "GET", Sort: 6, Status: 1, Visible: 1}},
	{Key: "/system/online", ParentKey: "/system", Menu: SystemMenu{MenuName: "在线用户", MenuType: 2, Icon: "ri:group-line", Path: "/system/online", Component: "system/online/index", Perm: "system:online:view", ApiPath: "/api/v1/system/online-users", Method: "GET", Sort: 7, Status: 1, Visible: 1}},
	{Key: "/system/dict", ParentKey: "/system", Menu: SystemMenu{MenuName: "字典管理", MenuType: 2, Icon: "ri:book-2-line", Path: "/system/dict", Component: "system/dict/index", Perm: "system:dict:view", ApiPath: "/api/v1/system/dict-types", Method: "GET", Sort: 8, Status: 1, Visible: 1}},
	{Key: "/system/monitor", ParentKey: "/system", Menu: SystemMenu{MenuName: "服务监控", MenuType: 2, Icon: "ri:dashboard-3-line", Path: "/system/monitor", Component: "system/monitor/index", Perm: "system:monitor:view", ApiPath: "/api/v1/system/monitor/server", Method: "GET", Sort: 9, Status: 1, Visible: 1}},
	{Key: "/system/task", ParentKey: "/system", Menu: SystemMenu{MenuName: "定时任务", MenuType: 2, Icon: "ri:time-line", Path: "/system/task", Component: "system/task/index", Perm: "system:task:view", ApiPath: "/api/v1/system/tasks", Method: "GET", Sort: 10, Status: 1, Visible: 1}},
	{Key: "/system/backup", ParentKey: "/system", Menu: SystemMenu{MenuName: "备份恢复", MenuType: 2, Icon: "ri:database-2-line", Path: "/system/backup", Component: "system/backup/index", Perm: "system:backup:view", ApiPath: "/api/v1/system/backups", Method: "GET", Sort: 11, Status: 1, Visible: 1}},
	{Key: "/system/notice", ParentKey: "/system", Menu: SystemMenu{MenuName: "通知公告", MenuType: 2, Icon: "ri:notification-3-line", Path: "/system/notice", Component: "system/notice/index", Perm: "system:notice:view", ApiPath: "/api/v1/system/notices", Method: "GET", Sort: 12, Status: 1, Visible: 1}},
	{Key: "/demo", Menu: SystemMenu{MenuName: "示例模块", MenuType: 1, Icon: "ri:flask-line", Path: "/demo", Perm: "demo:view", Sort: 2, Status: 1, Visible: 1}},
	{Key: "/demo/article", ParentKey: "/demo", Menu: SystemMenu{MenuName: "文章管理", MenuType: 2, Icon: "ri:article-line", Path: "/demo/article", Component: "demo/article/index", Perm: "demo:article:view", ApiPath: "/api/v1/demo/articles", Method: "GET", Sort: 1, Status: 1, Visible: 1}},

	// ==================== 按钮：用户管理 ====================
	{Key: "system:user:view", ParentKey: "/system/user", Menu: SystemMenu{MenuName: "查看用户", MenuType: 3, Perm: "system:user:view", ApiPath: "/api/v1/system/users", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:user:add", ParentKey: "/system/user", Menu: SystemMenu{MenuName: "新增用户", MenuType: 3, Perm: "system:user:add", ApiPath: "/api/v1/system/users", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:user:edit", ParentKey: "/system/user", Menu: SystemMenu{MenuName: "编辑用户", MenuType: 3, Perm: "system:user:edit", ApiPath: "/api/v1/system/users/:id,/api/v1/system/users/batch-status", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:user:delete", ParentKey: "/system/user", Menu: SystemMenu{MenuName: "删除用户", MenuType: 3, Perm: "system:user:delete", ApiPath: "/api/v1/system/users/:id,/api/v1/system/users/batch", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},
	{Key: "system:user:resetPwd", ParentKey: "/system/user", Menu: SystemMenu{MenuName: "重置密码", MenuType: 3, Perm: "system:user:resetPwd", ApiPath: "/api/v1/system/users/:id", Method: "PUT", Sort: 4, Status: 1, Visible: 1}},
	{Key: "system:user:unlock", ParentKey: "/system/user", Menu: SystemMenu{MenuName: "解锁用户", MenuType: 3, Perm: "system:user:unlock", ApiPath: "/api/v1/system/users/:id/unlock", Method: "PUT", Sort: 5, Status: 1, Visible: 1}},

	// ==================== 按钮：角色管理 ====================
	{Key: "system:role:view", ParentKey: "/system/role", Menu: SystemMenu{MenuName: "查看角色", MenuType: 3, Perm: "system:role:view", ApiPath: "/api/v1/system/roles", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:role:add", ParentKey: "/system/role", Menu: SystemMenu{MenuName: "新增角色", MenuType: 3, Perm: "system:role:add", ApiPath: "/api/v1/system/roles", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:role:edit", ParentKey: "/system/role", Menu: SystemMenu{MenuName: "编辑角色", MenuType: 3, Perm: "system:role:edit", ApiPath: "/api/v1/system/roles/:id", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:role:delete", ParentKey: "/system/role", Menu: SystemMenu{MenuName: "删除角色", MenuType: 3, Perm: "system:role:delete", ApiPath: "/api/v1/system/roles/:id", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},
	{Key: "system:role:assign", ParentKey: "/system/role", Menu: SystemMenu{MenuName: "分配权限", MenuType: 3, Perm: "system:role:assign", ApiPath: "/api/v1/system/roles/:id/menus", Method: "PUT", Sort: 4, Status: 1, Visible: 1}},

	// ==================== 按钮：菜单管理 ====================
	{Key: "system:menu:view", ParentKey: "/system/menu", Menu: SystemMenu{MenuName: "查看菜单", MenuType: 3, Perm: "system:menu:view", ApiPath: "/api/v1/system/menus", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:menu:add", ParentKey: "/system/menu", Menu: SystemMenu{MenuName: "新增菜单", MenuType: 3, Perm: "system:menu:add", ApiPath: "/api/v1/system/menus", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:menu:edit", ParentKey: "/system/menu", Menu: SystemMenu{MenuName: "编辑菜单", MenuType: 3, Perm: "system:menu:edit", ApiPath: "/api/v1/system/menus/:id", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:menu:delete", ParentKey: "/system/menu", Menu: SystemMenu{MenuName: "删除菜单", MenuType: 3, Perm: "system:menu:delete", ApiPath: "/api/v1/system/menus/:id", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},

	// ==================== 按钮：系统设置 ====================
	{Key: "system:setting:view", ParentKey: "/system/setting", Menu: SystemMenu{MenuName: "查看设置", MenuType: 3, Perm: "system:setting:view", ApiPath: "/api/v1/system/settings", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:setting:edit", ParentKey: "/system/setting", Menu: SystemMenu{MenuName: "保存设置", MenuType: 3, Perm: "system:setting:edit", ApiPath: "/api/v1/system/settings,/api/v1/system/configs/key/:key", Method: "PUT", Sort: 1, Status: 1, Visible: 1}},

	// ==================== 按钮：操作日志 ====================
	{Key: "system:log:operation:view", ParentKey: "/system/log/operation", Menu: SystemMenu{MenuName: "查看操作日志", MenuType: 3, Perm: "system:log:operation:view", ApiPath: "/api/v1/system/operation-logs,/api/v1/system/operation-logs/export", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:log:operation:delete", ParentKey: "/system/log/operation", Menu: SystemMenu{MenuName: "删除日志", MenuType: 3, Perm: "system:log:operation:delete", ApiPath: "/api/v1/system/operation-logs/:id", Method: "DELETE", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:log:operation:clear", ParentKey: "/system/log/operation", Menu: SystemMenu{MenuName: "清空日志", MenuType: 3, Perm: "system:log:operation:clear", ApiPath: "/api/v1/system/operation-logs,/api/v1/system/operation-logs/batch", Method: "DELETE", Sort: 2, Status: 1, Visible: 1}},

	// ==================== 按钮：登录日志 ====================
	{Key: "system:log:login:view", ParentKey: "/system/log/login", Menu: SystemMenu{MenuName: "查看登录日志", MenuType: 3, Perm: "system:log:login:view", ApiPath: "/api/v1/system/login-logs,/api/v1/system/login-logs/export", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:log:login:delete", ParentKey: "/system/log/login", Menu: SystemMenu{MenuName: "删除日志", MenuType: 3, Perm: "system:log:login:delete", ApiPath: "/api/v1/system/login-logs/:id", Method: "DELETE", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:log:login:clear", ParentKey: "/system/log/login", Menu: SystemMenu{MenuName: "清空日志", MenuType: 3, Perm: "system:log:login:clear", ApiPath: "/api/v1/system/login-logs,/api/v1/system/login-logs/batch", Method: "DELETE", Sort: 2, Status: 1, Visible: 1}},

	// ==================== 按钮：在线用户 ====================
	{Key: "system:online:view", ParentKey: "/system/online", Menu: SystemMenu{MenuName: "查看在线用户", MenuType: 3, Perm: "system:online:view", ApiPath: "/api/v1/system/online-users", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:online:kick", ParentKey: "/system/online", Menu: SystemMenu{MenuName: "强制下线", MenuType: 3, Perm: "system:online:kick", ApiPath: "/api/v1/system/online-users/:id", Method: "DELETE", Sort: 1, Status: 1, Visible: 1}},

	// ==================== 按钮：参数配置（挂在系统设置菜单下，高级键值 Tab 使用） ====================
	{Key: "system:config:view", ParentKey: "/system/setting", Menu: SystemMenu{MenuName: "查看配置", MenuType: 3, Perm: "system:config:view", ApiPath: "/api/v1/system/configs", Method: "GET", Sort: 10, Status: 1, Visible: 1}},
	{Key: "system:config:add", ParentKey: "/system/setting", Menu: SystemMenu{MenuName: "新增配置", MenuType: 3, Perm: "system:config:add", ApiPath: "/api/v1/system/configs", Method: "POST", Sort: 11, Status: 1, Visible: 1}},
	{Key: "system:config:edit", ParentKey: "/system/setting", Menu: SystemMenu{MenuName: "编辑配置", MenuType: 3, Perm: "system:config:edit", ApiPath: "/api/v1/system/configs/:id,/api/v1/system/configs/key/:key", Method: "PUT", Sort: 12, Status: 1, Visible: 1}},
	{Key: "system:config:delete", ParentKey: "/system/setting", Menu: SystemMenu{MenuName: "删除配置", MenuType: 3, Perm: "system:config:delete", ApiPath: "/api/v1/system/configs/:id", Method: "DELETE", Sort: 13, Status: 1, Visible: 1}},

	// ==================== 按钮：字典管理 ====================
	{Key: "system:dict:view", ParentKey: "/system/dict", Menu: SystemMenu{MenuName: "查看字典", MenuType: 3, Perm: "system:dict:view", ApiPath: "/api/v1/system/dict-types,/api/v1/system/dict-data", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:dict:add", ParentKey: "/system/dict", Menu: SystemMenu{MenuName: "新增字典", MenuType: 3, Perm: "system:dict:add", ApiPath: "/api/v1/system/dict-types,/api/v1/system/dict-data", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:dict:edit", ParentKey: "/system/dict", Menu: SystemMenu{MenuName: "编辑字典", MenuType: 3, Perm: "system:dict:edit", ApiPath: "/api/v1/system/dict-types/:id,/api/v1/system/dict-data/:id", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:dict:delete", ParentKey: "/system/dict", Menu: SystemMenu{MenuName: "删除字典", MenuType: 3, Perm: "system:dict:delete", ApiPath: "/api/v1/system/dict-types/:id,/api/v1/system/dict-data/:id", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},

	// ==================== 按钮：示例模块-文章管理（二开参考） ====================
	{Key: "demo:article:view", ParentKey: "/demo/article", Menu: SystemMenu{MenuName: "查看文章", MenuType: 3, Perm: "demo:article:view", ApiPath: "/api/v1/demo/articles,/api/v1/demo/articles/:id", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "demo:article:add", ParentKey: "/demo/article", Menu: SystemMenu{MenuName: "新增文章", MenuType: 3, Perm: "demo:article:add", ApiPath: "/api/v1/demo/articles", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "demo:article:edit", ParentKey: "/demo/article", Menu: SystemMenu{MenuName: "编辑文章", MenuType: 3, Perm: "demo:article:edit", ApiPath: "/api/v1/demo/articles/:id", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "demo:article:delete", ParentKey: "/demo/article", Menu: SystemMenu{MenuName: "删除文章", MenuType: 3, Perm: "demo:article:delete", ApiPath: "/api/v1/demo/articles/:id", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},

	// ==================== 按钮：定时任务 ====================
	{Key: "system:task:view", ParentKey: "/system/task", Menu: SystemMenu{MenuName: "查看任务", MenuType: 3, Perm: "system:task:view", ApiPath: "/api/v1/system/tasks,/api/v1/system/tasks/registry,/api/v1/system/tasks/logs", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:task:add", ParentKey: "/system/task", Menu: SystemMenu{MenuName: "新增任务", MenuType: 3, Perm: "system:task:add", ApiPath: "/api/v1/system/tasks", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:task:edit", ParentKey: "/system/task", Menu: SystemMenu{MenuName: "编辑任务", MenuType: 3, Perm: "system:task:edit", ApiPath: "/api/v1/system/tasks/:id", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:task:delete", ParentKey: "/system/task", Menu: SystemMenu{MenuName: "删除任务", MenuType: 3, Perm: "system:task:delete", ApiPath: "/api/v1/system/tasks/:id", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},
	{Key: "system:task:run", ParentKey: "/system/task", Menu: SystemMenu{MenuName: "手动执行", MenuType: 3, Perm: "system:task:run", ApiPath: "/api/v1/system/tasks/:id/run", Method: "POST", Sort: 4, Status: 1, Visible: 1}},

	// ==================== 按钮：备份恢复 ====================
	{Key: "system:backup:view", ParentKey: "/system/backup", Menu: SystemMenu{MenuName: "查看备份", MenuType: 3, Perm: "system:backup:view", ApiPath: "/api/v1/system/backups,/api/v1/system/backups/operations,/api/v1/system/backups/:id/download", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:backup:add", ParentKey: "/system/backup", Menu: SystemMenu{MenuName: "手动备份", MenuType: 3, Perm: "system:backup:add", ApiPath: "/api/v1/system/backups", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:backup:delete", ParentKey: "/system/backup", Menu: SystemMenu{MenuName: "删除备份", MenuType: 3, Perm: "system:backup:delete", ApiPath: "/api/v1/system/backups/:id", Method: "DELETE", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:backup:restore", ParentKey: "/system/backup", Menu: SystemMenu{MenuName: "恢复备份", MenuType: 3, Perm: "system:backup:restore", ApiPath: "/api/v1/system/backups/:id/restore", Method: "POST", Sort: 3, Status: 1, Visible: 1}},

	// ==================== 按钮：通知公告 ====================
	{Key: "system:notice:view", ParentKey: "/system/notice", Menu: SystemMenu{MenuName: "查看公告", MenuType: 3, Perm: "system:notice:view", ApiPath: "/api/v1/system/notices", Method: "GET", Sort: 0, Status: 1, Visible: 1}},
	{Key: "system:notice:add", ParentKey: "/system/notice", Menu: SystemMenu{MenuName: "新增公告", MenuType: 3, Perm: "system:notice:add", ApiPath: "/api/v1/system/notices", Method: "POST", Sort: 1, Status: 1, Visible: 1}},
	{Key: "system:notice:edit", ParentKey: "/system/notice", Menu: SystemMenu{MenuName: "编辑公告", MenuType: 3, Perm: "system:notice:edit", ApiPath: "/api/v1/system/notices/:id", Method: "PUT", Sort: 2, Status: 1, Visible: 1}},
	{Key: "system:notice:delete", ParentKey: "/system/notice", Menu: SystemMenu{MenuName: "删除公告", MenuType: 3, Perm: "system:notice:delete", ApiPath: "/api/v1/system/notices/:id", Method: "DELETE", Sort: 3, Status: 1, Visible: 1}},
	{Key: "system:notice:publish", ParentKey: "/system/notice", Menu: SystemMenu{MenuName: "发布与下线", MenuType: 3, Perm: "system:notice:publish", ApiPath: "/api/v1/system/notices/:id/publish,/api/v1/system/notices/:id/offline", Method: "PUT", Sort: 4, Status: 1, Visible: 1}},
}
