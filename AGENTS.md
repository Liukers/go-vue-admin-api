# AGENTS.md — Go-Vue-Admin API

给 AI 编码代理的入门手册。改动前请先读相关章节，遵循既有约定，不要动无关代码。

## 1. 项目简介与技术栈

Go-Vue-Admin 的后端 API：基于 RBAC 的权限管理后台，双 Token（access/refresh）无感刷新认证。

- Go 1.25 / Gin / GORM（MySQL）/ golang-jwt v5 / Casbin / Viper / logrus
- Swagger 注解由 swag 生成，前端为同工作区的 `go-vue-admin-ui` 仓库（Vue3）

## 2. 目录结构

| 目录 | 职责 |
| --- | --- |
| `api/v1/` | Controller 层：参数绑定/校验、调用 service、用 `res` 包回包。每个域一个文件（system_user/role/menu/setting/log/captcha） |
| `services/v1/` | 业务层：事务、业务规则、DB 操作。返回 `*res.AppError` 错误 |
| `models/` | GORM 模型 + 请求/响应 DTO（`XxxReq`/`XxxRes`）；`models/res/` 统一响应与错误码；`models/constants/` 状态/角色码常量 |
| `middleware/` | JWTAuth、CasbinAuth、CORS、限流、Token 黑名单、操作日志 |
| `core/` | 启动初始化：配置、GORM、logrus、Casbin、自定义校验器、安全检查 |
| `conf/` | 配置结构与加载（热更新） |
| `global/` | 全局变量（DB/Log/Casbin/Config） |
| `flag/` | 命令行子命令：`-db` 迁移、`-reset-db`、`-reset-pwd` |
| `util/` | 纯工具：JWT、captcha、Casbin 策略生成（唯一入口）、默认菜单幂等迁移、bcrypt 等 |
| `router/v1/` | 路由注册与中间件挂载 |
| `docs/` | swag 生成的 Swagger 文件（不要手改） |

分层调用方向：`router → middleware → api/v1 → services/v1 → models`，禁止跨层反向依赖。

## 3. 常用命令

| 命令 | 作用 |
| --- | --- |
| `make build` / `make run` | 构建 / 运行 |
| `make swagger` | 重新生成 docs/（改完注解必须执行） |
| `make db` | 迁移建表 + 基础数据（幂等，可重复执行） |
| `make reset-db` | 删全表重建（危险） |
| `make reset-pwd` | 管理员密码重置为 admin123 |
| `make test` | `go test -race ./...`（DB 相关测试用 sqlite 内存库，无需 MySQL） |
| `make hooks` | 启用 git pre-push 钩子（每个 clone 执行一次，push 前自动跑 vet/gofmt/test） |
| `make clean` / `make deps` | 清理 / tidy+download |

`go run main.go` 的 flag：`-db`（迁移初始化）、`-reset-db`、`-reset-pwd`（重置管理员密码）、`-h`。

## 4. 代码约定

- **命名**：模型 `SystemXxx`；请求 DTO `XxxReq`；响应 DTO `XxxRes`；service `XxxService` + 方法；错误 `ErrXxx`。
- **错误处理**：service 层返回 `res.NewAppError(code, msg)` / `NewAppErrorByCode` / `NewAppErrorWithErr`；api 层统一 `res.Error(c, err)`（AppError 的业务消息会返回客户端，普通错误不透传）；参数校验失败用 `res.ValidationError(c, err)`。res 包会把业务 code/message 写入 `c.Set("bizCode"/"bizMessage")`——HTTP 状态恒 200，操作日志等中间件据此判定业务成败。
- **配置读取**：请求路径上一律 `conf.GetConfig()`（热更新安全），**不要**用 `global.Config`（仅启动期一次性读取的项除外）。测试里用 `conf.InitConfig(临时yaml)` 注入最小配置。
- **SQL**：一律参数化（`?`），禁止字符串拼接用户输入；DDL 方言按 MySQL 写。
- **权限 fail-close**：Casbin 出错/断言失败一律拒绝；黑名单表未初始化直接拒绝启动（main.go）。
- **注释**：中文，说明"为什么"而非复述代码；Swagger 注解改完必须 `make swagger`。
- **常量**：业务字面量用 `models/constants`（如 `constants.RoleCodeAdmin`、`UserStatusEnabled`），不硬编码。

## 5. 关键机制速查

- **双 Token 无感刷新**：登录签发 accessToken(2h)+refreshToken(7d)（`services/v1/system_user.go Login`）。accessToken 临近过期（<buffer-time）时 JWTAuth 在响应头 `X-Refresh-Token` 直接下发生成的新 accessToken 并把旧 token 拉黑（`middleware/jwt_auth.go JWTAuth`）；refreshToken 主动换发走 `POST /refresh-token`（`api/v1/system_user.go RefreshToken`）。⚠️ 调用姿势易错：refresh-token 是 `Authorization: Bearer <refreshToken>`（传 refreshToken 本身，**不是**过期的 accessToken，传错返回 2003/2000 易误判）；响应头 `X-Refresh-Token` 的值是**新 accessToken**（命名有误导性）。
- **password_version 每请求校验**：JWTAuth 对比 DB 当前值与 token 内值（`middleware/jwt_auth.go JWTAuth`），改密/踢人下线=递增该字段，旧 token 立即全失效；refresh 接口同样校验（`api/v1/system_user.go RefreshToken`）。
- **Casbin 接口级鉴权**：`middleware/casbin_auth.go CasbinAuth` 按 `role_<id>` + path + method 判定；策略由 `util/casbin_policy.go SyncAllRolesCasbinPolicies` 以 `system_role_menu + system_menu` 为唯一数据源全量重建。前端按钮级 perms 来自 `services/v1/system_user.go getUserPerms`（admin 返回 `*:*:*`）。登出与业务接口使用独立 `Group`，禁止对同一父组重复 `Use` 导致黑名单/JWT/操作日志中间件叠加执行。
- **Token 黑名单**：按 token 精确匹配（不按用户），登出/刷新/自动刷新都会拉黑（`middleware/token_blacklist.go`）；查询故障 fail-close 拒绝请求（`IsBlacklisted` 返回 error）；插入用 GORM OnConflict 幂等（方言中立，勿手写 INSERT IGNORE）；踢人下线不用黑名单，走递增 password_version（`middleware/token_blacklist.go InvalidateUserTokens`）。
- **在线用户会话**：`system_login_session` 表以 refreshToken 的 jti 为键（登录/旋转写入、登出/旋转删除），**同时是 RT 白名单**——refresh-token 端点校验 jti 在表中存在才允许旋转（旋转/登出/顶替删行后旧 RT 一律拒绝；jti 为空的旧版 token 拒绝并提示重新登录），JWTAuth 不校验 jti；同设备（同用户+同IP+同UA）重登录顶替旧会话而非新增（`CreateSession` 事务内先删后插，防废弃会话累积）；踢人=`api/v1/system_online.go KickUser`（先递增 password_version 使 token 失效、后删该用户全部会话）。表在启动时幂等 AutoMigrate（main.go）。
- **按钮多 api_path**：菜单/按钮的 `api_path` 支持逗号分隔多路径（同一权限点复用到多个端点，如批量操作），策略生成时逐路径拆分（`util/casbin_policy.go`），种子合并逻辑在 `util/ensure_menus.go mergeMenuApiPath`。
- **文件上传**：`POST /api/v1/system/upload`（jpg/jpeg/png/webp ≤2MB），存 `./uploads/YYYYMM/uuid.ext`，静态服务 `/uploads` 公开访问（UUID 不可枚举）；该端点在所有角色的 baseRolePolicies 中（认证即可用）。
- **通用参数配置**：`system_config` 键值对表（RuoYi sys_config 同款），全量内存缓存 + 写操作主动失效（`services/v1/system_config.go`）；内置键 `sys.log.operation`/`sys.log.login` 由 `EnsureBuiltinConfigs` 幂等迁移（老库从 system_setting 平移，-db 与启动兜底都会执行）；`GET/PUT /settings` 是兼容层（`SystemSettingService` 内部读写内置键，旧 system_setting 表作废保留）；运行时读配置走 `GET /configs/key/:key` 或批量 `GET /configs/values?keys=a,b`（均认证即可，在 baseRolePolicies）；可视化表单写值走 `PUT /configs/key/:key`（并入 system:config:edit 权限）。「参数配置」菜单已并入「系统设置」（高级键值 Tab），存量库由 `util/ensure_menus.go migrateConfigMenuIntoSetting` 幂等收敛。11 个运营参数已配置化（`models/constants` ConfigKeyXxx：登录锁定阈值/时长、上传上限/白名单、验证码位数/有效期、日志保留天数、登录/验证码限流），消费点请求时读缓存并 clamp 到规则表区间、非法/越界值回退默认并 Warn 一次（`GetIntConfigClamped`）；util 包通过 `util.ConfigGetter` 注入读取（避免 util→services 循环依赖）。**约定：运行时读取端点（/configs/key、/configs/values）仅放行 `sys.` 前缀键，敏感信息（密钥/凭据）禁止入 system_config 表**；内置键值有规则表 `models/constants/config_rules.go`（写入端校验 + 消费端 clamp 共用）。
- **示例业务模块**：「文章管理」（/api/v1/demo/articles）是二开参考实现——新模块照抄 `models/demo_article.go` + `services/v1/demo_article.go` + `api/v1/demo_article.go` + `router/v1/demo.go` + 菜单/字典种子（biz_article_status 示范非内置自定义字典），注释解释了每层职责。
- **定时任务**：robfig/cron 单例调度器（`services/v1/system_task.go`，标准 5 段 + @描述符），仅执行 `RegisterTask` 注册的代码任务（禁止任意 shell/SQL）；同任务防并发重入；执行日志每任务保留 1000 条；停机时停止新任务、取消任务上下文并等待定时/手动任务（主程序最多 10 秒）；原硬编码清理 goroutine 已迁移为内置任务 `token_blacklist_cleanup` / `session_cleanup`（启动一次性清理保留在 `RunStartupCleanupOnce`），新增内置任务 `db_backup` 默认禁用。
- **数据备份恢复**：纯 Go SQL 导出（不依赖 mysqldump CLI，支持 MySQL/sqlite），单连接一致性快照 + 稳定排序分页，存 `./backups/YYYYMM/`（0600 文件权限，进程内串行备份/恢复）；恢复前自动安全备份（trigger_type=3）且恢复后保留其记录，单连接流式逐语句解析执行（当前语句上限 64MB；MySQL DDL 隐式提交无法整体回滚，出错即中止报错），成功后重载 Casbin/配置/字典/任务调度；操作记录复用 `system_operation_log`（`GET /backups/operations`，需开启操作日志）；路径严格白名单校验防穿越，Docker 使用 `backups-data` 持久卷且构建上下文排除 backups。
- **通知公告/消息中心**：`system_notice` + `system_notice_read`（`models/system_notice.go`），公告草稿/发布/下线状态流转，已发布公告需先下线再编辑/删除；用户消息仅显示已发布，已读按 `(notice_id,user_id)` 唯一约束幂等，单条/全部已读互不影响；`messages` 为所有登录用户基础能力，管理端 `system:notice:*` 走菜单种子，前端铃铛 45 秒轮询未读数、页面隐藏暂停。
- **服务监控**：`GET /api/v1/system/monitor/server`（gopsutil + runtime 采集 CPU/内存/多磁盘挂载点/Go 运行时/DB 连接池/负载/网络 IO/进程，单项失败降级为 0 不 500；菜单 system:monitor:view 无按钮，策略由菜单 api_path 生成）。
- **数据字典**：`system_dict_type` + `system_dict_data` 两表（RuoYi 同款），6 个内置字典（sys_user_status/sys_menu_status 等，与 constants 取值对齐）由 `EnsureBuiltinDicts` 幂等种子；运行时查询 `GET /dicts/:type`（认证即可，仅启用类型+启用项，epoch 缓存模式同 config）；内置类型/数据项禁删、内置禁改编码/键值；删除自定义类型级联删数据项。
- **登录失败锁定**：默认连续 5 次失败锁 30 分钟（`sys.login.maxRetry`/`sys.login.lockMinutes` 可配置），单次 UPDATE 原子完成（`services/v1/system_user.go handleLoginFailure`）。
- **登录 IP 黑白名单**：`sys.login.ipWhitelist`/`sys.login.ipBlacklist`（`services/v1/login_ip.go`），支持 IPv4/IPv6 地址与 CIDR，逗号或换行分隔、最多 64 条；空名单不限制，黑名单优先，登录查用户之前校验。
- **异步日志队列**：操作日志 `middleware/operation_log.go operationLogChan`、登录日志 `services/v1/system_user.go loginLogChan`，缓冲区 500 条满则丢弃并告警，不阻塞请求；优雅停机时排空（main.go）。登录日志保存原始 `user_agent` 及解析后的浏览器/OS（`util/useragent.go`，支持 Chromium、Postman、curl、Go HTTP Client、WebView 等），Excel 导出包含原始值。
- **日志 Excel 导出**：`GET /operation-logs/export`、`GET /login-logs/export`（`services/v1/system_log_export.go`），筛选条件与列表一致，数据库逐行读取 + Excelize StreamWriter 逐行输出 XLSX，避免大结果集 OOM；权限复用对应日志查看权限。

## 6. 「改 XX 先读这些文件」索引

| 需求 | 先读 |
| --- | --- |
| 登录/认证/Token | `middleware/jwt_auth.go`、`api/v1/system_user.go`（Login/RefreshToken/Logout）、`middleware/token_blacklist.go`、`util/jwt.go`、`services/v1/system_user.go Login` |
| RBAC 权限 | `middleware/casbin_auth.go`、`util/casbin_policy.go`、`core/casbin.go`、`services/v1/system_role.go`、`util/ensure_menus.go` |
| 加 CRUD 接口 | 同域 `api/v1/system_xxx.go` + `services/v1/system_xxx.go` + `models/system_xxx.go` + `router/v1/system.go`，参照现有增删改查四件套与 Swagger 注解 |
| 改配置项 | `conf/conf.go`（结构体+mapstructure tag）、`setting.example.yaml`、`core/conf.go`；请求路径读取用 `conf.GetConfig()` |
| 加中间件 | `router/v1/enter.go`、`middleware/` 现有实现（注意 fail-close 与顺序依赖，如 JWTAuth 须在 CasbinAuth 之前） |

## 7. 已知注意事项

- `setting.yaml` 被 gitignore，模板是 `setting.example.yaml`；本地需复制后填写数据库与 JWT 密钥。
- 表结构变更：改 `models/` tag 后执行 `make db`；username 唯一索引降级等"删索引"类迁移 GORM AutoMigrate 不会自动做，逻辑在 `flag/db.go downgradeUsernameUniqueIndex`。
- 无远程 CI；已配本地 pre-push 钩子（`make hooks` 启用，脚本在 `scripts/hooks/pre-push`），push 前自动跑 vet/gofmt/test。commit 前如需全面自检：`make test`、`go build ./...`、`go vet ./...`、`gofmt -l .`（应无输出）。
- 错误码与前端 `go-vue-admin-ui/src/utils/errorCode.ts` 有对齐约定：改 `models/res/err_code.go` 的错误码值/语义时需同步检查前端。
- `make swagger` 需要 `swag` 命令（`make install-swag` 安装，或直接用 `~/go/bin/swag`）。
- `gorm.io/driver/sqlite` 与 `github.com/DATA-DOG/go-sqlmock` 仅供测试使用；生产数据库是 MySQL，写 SQL 时注意方言差异（如 `INSERT IGNORE`）。
- **验证码测试旁路**：环境变量 `GOVUEADMIN_TEST_CAPTCHA`（如设为 `0000`）时，登录验证码校验对该万能码直接放行（不校验 id/存储，见 `util/captcha.go VerifyCaptcha`），供 e2e 脚本/自动化测试使用。⚠️ 仅测试环境使用，生产环境切勿设置，否则任意人可用该码通过登录验证码；`setting.example.yaml` 刻意不包含此项。对应 e2e 脚本见工作区根 `scripts/e2e-test.sh`。
