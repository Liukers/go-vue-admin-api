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
- **错误处理**：service 层返回 `res.NewAppError(code, msg)` / `NewAppErrorByCode` / `NewAppErrorWithErr`；api 层统一 `res.Error(c, err)`（AppError 的业务消息会返回客户端，普通错误不透传）；参数校验失败用 `res.ValidationError(c, err)`。
- **配置读取**：请求路径上一律 `conf.GetConfig()`（热更新安全），**不要**用 `global.Config`（仅启动期一次性读取的项除外）。测试里用 `conf.InitConfig(临时yaml)` 注入最小配置。
- **SQL**：一律参数化（`?`），禁止字符串拼接用户输入；DDL 方言按 MySQL 写。
- **权限 fail-close**：Casbin 出错/断言失败一律拒绝；黑名单表未初始化直接拒绝启动（main.go）。
- **注释**：中文，说明"为什么"而非复述代码；Swagger 注解改完必须 `make swagger`。
- **常量**：业务字面量用 `models/constants`（如 `constants.RoleCodeAdmin`、`UserStatusEnabled`），不硬编码。

## 5. 关键机制速查

- **双 Token 无感刷新**：登录签发 accessToken(2h)+refreshToken(7d)（`services/v1/system_user.go:164`）。accessToken 临近过期（<buffer-time）时 JWTAuth 在响应头 `X-Refresh-Token` 直接下发生成的新 accessToken 并把旧 token 拉黑（`middleware/jwt_auth.go:56`）；refreshToken 主动换发走 `POST /refresh-token`（`api/v1/system_user.go:74`）。⚠️ 调用姿势易错：refresh-token 是 `Authorization: Bearer <refreshToken>`（传 refreshToken 本身，**不是**过期的 accessToken，传错返回 2003/2000 易误判）；响应头 `X-Refresh-Token` 的值是**新 accessToken**（命名有误导性）。
- **password_version 每请求校验**：JWTAuth 对比 DB 当前值与 token 内值（`middleware/jwt_auth.go:107`），改密/踢人下线=递增该字段，旧 token 立即全失效；refresh 接口同样校验（`api/v1/system_user.go:121`）。
- **Casbin 接口级鉴权**：`middleware/casbin_auth.go:12` 按 `role_<id>` + path + method 判定；策略由 `util/casbin_policy.go:76 SyncAllRolesCasbinPolicies` 以 `system_role_menu + system_menu` 为唯一数据源全量重建。前端按钮级 perms 来自 `services/v1/system_user.go:262 getUserPerms`（admin 返回 `*:*:*`）。
- **Token 黑名单**：按 token 精确匹配（不按用户），登出/刷新/自动刷新都会拉黑（`middleware/token_blacklist.go`）；踢人下线不用黑名单，走递增 password_version（`middleware/token_blacklist.go:118`）。
- **登录失败锁定**：连续 5 次失败锁 30 分钟，单次 UPDATE 原子完成（`services/v1/system_user.go:278 handleLoginFailure`）。
- **异步日志队列**：操作日志 `middleware/operation_log.go:19`、登录日志 `services/v1/system_user.go:330`，缓冲区 500 条满则丢弃并告警，不阻塞请求；优雅停机时排空（main.go）。

## 6. 「改 XX 先读这些文件」索引

| 需求 | 先读 |
| --- | --- |
| 登录/认证/Token | `middleware/jwt_auth.go`、`api/v1/system_user.go`（Login/RefreshToken/Logout）、`middleware/token_blacklist.go`、`util/jwt.go`、`services/v1/system_user.go:164` |
| RBAC 权限 | `middleware/casbin_auth.go`、`util/casbin_policy.go`、`core/casbin.go`、`services/v1/system_role.go`、`util/ensure_menus.go` |
| 加 CRUD 接口 | 同域 `api/v1/system_xxx.go` + `services/v1/system_xxx.go` + `models/system_xxx.go` + `router/v1/system.go`，参照现有增删改查四件套与 Swagger 注解 |
| 改配置项 | `conf/conf.go`（结构体+mapstructure tag）、`setting.example.yaml`、`core/conf.go`；请求路径读取用 `conf.GetConfig()` |
| 加中间件 | `router/v1/enter.go`、`middleware/` 现有实现（注意 fail-close 与顺序依赖，如 JWTAuth 须在 CasbinAuth 之前） |

## 7. 已知注意事项

- `setting.yaml` 被 gitignore，模板是 `setting.example.yaml`；本地需复制后填写数据库与 JWT 密钥。
- 表结构变更：改 `models/` tag 后执行 `make db`；username 唯一索引降级等"删索引"类迁移 GORM AutoMigrate 不会自动做，逻辑在 `flag/db.go:129 downgradeUsernameUniqueIndex`。
- 无远程 CI；已配本地 pre-push 钩子（`make hooks` 启用，脚本在 `scripts/hooks/pre-push`），push 前自动跑 vet/gofmt/test。commit 前如需全面自检：`make test`、`go build ./...`、`go vet ./...`、`gofmt -l .`（应无输出）。
- 错误码与前端 `go-vue-admin-ui/src/utils/errorCode.ts` 有对齐约定：改 `models/res/err_code.go` 的错误码值/语义时需同步检查前端。
- `make swagger` 需要 `swag` 命令（`make install-swag` 安装，或直接用 `~/go/bin/swag`）。
- `gorm.io/driver/sqlite` 与 `github.com/DATA-DOG/go-sqlmock` 仅供测试使用；生产数据库是 MySQL，写 SQL 时注意方言差异（如 `INSERT IGNORE`）。
- **验证码测试旁路**：环境变量 `GOVUEADMIN_TEST_CAPTCHA`（如设为 `0000`）时，登录验证码校验对该万能码直接放行（不校验 id/存储，见 `util/captcha.go VerifyCaptcha`），供 e2e 脚本/自动化测试使用。⚠️ 仅测试环境使用，生产环境切勿设置，否则任意人可用该码通过登录验证码；`setting.example.yaml` 刻意不包含此项。对应 e2e 脚本见工作区根 `scripts/e2e-test.sh`。
