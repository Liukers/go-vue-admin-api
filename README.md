<div align="center">
  <img src="docs/logo.svg" width="120" alt="Go-Vue-Admin Logo" />
  <h1>Go-Vue-Admin API</h1>
  <p>基于 Go (Gin) 的轻量级 RBAC 后台管理 API 服务</p>
  <p>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="License: MIT" /></a>
    <img src="https://img.shields.io/badge/release-v2.3.0-blue" alt="Release" />
    <img src="https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/Gin-1.12-00897B" alt="Gin" />
  </p>
</div>

## 📋 项目介绍

这是一个纯后端 API 服务，内置双 Token（access/refresh）无感刷新认证与账户安全体系（验证码、登录锁定、Token 黑名单、审计日志），提供 RBAC 权限管理（用户/角色/菜单/按钮级）及数据字典、参数配置、在线用户、文件上传、服务监控等运营支撑模块。单二进制 + MySQL 即可运行，无 Redis 等中间件依赖（单实例设计，多实例部署需将验证码/限流/进程内缓存迁移至 Redis）。

### 系统截图

| 用户管理                                  | 数据字典                               |
| ----------------------------------------- | -------------------------------------- |
| ![用户管理](docs/screenshots/user.png)    | ![数据字典](docs/screenshots/dict.png) |
| **服务监控**                              | **首页**                               |
| ![服务监控](docs/screenshots/monitor.png) | ![首页](docs/screenshots/welcome.png)  |

### 架构

```mermaid
flowchart LR
    UI["go-vue-admin-ui<br/>Vue 3 + Element Plus"] -->|"/api · JWT 双 Token 无感刷新"| API["go-vue-admin-api<br/>Gin + JWT + Casbin RBAC"]
    API -->|"GORM"| DB[("MySQL 8")]
    API --> FS["./uploads<br/>文件存储"]
```

### 功能特性

- ✅ RESTful API 设计
- ✅ JWT 双 Token 认证（accessToken + refreshToken，支持 7 天免登录）
- ✅ Token 黑名单（登出即失效，支持 accessToken/refreshToken 双拉黑）
- ✅ refreshToken 旋转（调用刷新接口后旧 refreshToken 立即失效）
- ✅ RBAC 权限管理（用户/角色/菜单）
- ✅ 限流保护（登录/API 双限流）
- ✅ 密码加密存储（bcrypt）
- ✅ Swagger API 文档
- ✅ CORS 跨域支持
- ✅ 操作日志记录（支持开关控制）
- ✅ 登录日志审计（支持开关控制，保存原始 User-Agent 与浏览器/操作系统解析）
- ✅ Casbin RBAC 权限控制（API + 按钮级别）
- ✅ 系统设置管理
- ✅ 登录验证码（纯 Go 生成，内存存储，位数/有效期可配置，默认 4 位 5 分钟）
- ✅ 账户锁定（默认连续 5 次失败锁定 30 分钟，阈值/时长可配置）
- ✅ 登录 IP 黑白名单（支持 IPv4/IPv6 地址与 CIDR，黑名单优先）
- ✅ 自定义参数校验（phone / password / status 标签）
- ✅ 日志按日轮转（自动切割，防止单文件过大）
- ✅ 统一错误码体系（1000~6999 分段语义化）
- ✅ 启动安全检查（弱密钥/弱密码检测，release 模式拒绝弱密钥启动）
- ✅ 优雅停机（SIGINT/SIGTERM，在途请求最多 10 秒完成，日志队列排空后退出）
- ✅ 健康检查端点（`/healthz`，供容器/负载均衡探活）
- ✅ 配置热更新（fsnotify 监听 + 原子替换，读取无数据竞争）
- ✅ 日志保留期自动清理（默认 30 天，可配置）
- ✅ 操作日志异步写入 + 字段级脱敏（密码等敏感字段不落盘）
- ✅ 参数校验友好中文提示
- ✅ 系统设置内存缓存（更新后主动失效）
- ✅ 在线用户与强制下线（会话管理，踢人即时生效、多端同时下线）
- ✅ 账户解锁（管理员一键清零登录失败锁定）
- ✅ 批量操作（用户批量删除/启停用、日志批量删除）
- ✅ 文件上传（头像等图片，类型/大小白名单可配置，危险扩展名硬性拦截）
- ✅ 通用参数配置（13 个内置运营参数 + 值校验规则 + 系统设置可视化表单）
- ✅ 数据字典（6 个内置字典 + 自定义字典示范 + 运行时字典查询，供前端 useDict）
- ✅ 服务监控（CPU/内存/多磁盘/Go 运行时/DB 连接池/负载/网络/进程，单项采集失败自动降级）
- ✅ 示例业务模块（文章管理完整 CRUD，二次开发参考实现）
- ✅ 定时任务管理（robfig/cron + 代码注册机制 + 启停/手动触发/执行日志，内置黑名单/会话清理与定时备份）
- ✅ 数据备份与恢复（纯 Go SQL 导出 + 流式恢复 + 备份下载 + 恢复前自动安全备份 + 操作记录 + 严格路径校验）
- ✅ 日志 Excel 导出（操作/登录日志按筛选条件流式生成 XLSX，避免大结果集 OOM）
- ✅ 通知公告消息中心（公告 CRUD + 发布/下线 + 用户已读模型 + 未读数）
- ✅ 单元测试覆盖核心链路（`make test`，基于 sqlite 内存库，无需 MySQL）

## 🏗️ 技术栈

- **语言**: Go 1.25+
- **框架**: Gin
- **ORM**: GORM
- **数据库**: MySQL 8.0+
- **文档**: Swagger
- **认证**: JWT v5（双 Token）
- **鉴权**: Casbin
- **配置**: Viper（热更新）
- **日志**: logrus
- **监控**: gopsutil（CPU/内存/磁盘/网络/进程采集）

## 📁 项目结构

项目采用清晰的分层架构，职责分离（目录树仅列关键文件）：

```
.
├── api/v1/              # API 接口层（HTTP 处理）
│   ├── system_user.go   # 用户管理接口
│   ├── system_role.go   # 角色/菜单管理接口
│   ├── system_log.go    # 日志管理接口
│   ├── system_setting.go# 系统设置接口（兼容层）
│   ├── system_online.go # 在线用户/强制下线接口
│   ├── system_upload.go # 文件上传接口
│   ├── system_config.go # 参数配置接口
│   ├── system_dict.go   # 数据字典接口
│   ├── system_monitor.go# 服务监控接口
│   ├── demo_article.go  # 示例模块-文章接口（二开参考）
│   └── system_captcha.go# 验证码接口
├── services/v1/         # 业务逻辑层（核心业务）
│   ├── system_user.go   # 用户/认证业务（登录、双Token签发、锁定）
│   ├── system_config.go # 参数配置（内存缓存 + 内置键迁移）
│   ├── system_dict.go   # 数据字典（缓存 + 内置字典种子）
│   ├── system_online.go # 在线用户会话
│   └── demo_article.go  # 示例模块业务（二开参考）等
├── models/              # 数据模型层（结构体定义）
│   ├── menu_seed.go     # 默认菜单/按钮种子定义（唯一数据源）
│   ├── system_config.go # 参数配置模型
│   ├── system_dict.go   # 数据字典模型
│   ├── system_login_session.go # 登录会话模型（在线用户）
│   ├── demo_article.go  # 示例模块模型（二开参考）
│   ├── system_user.go   # 用户/角色/菜单等模型（system_xxx.go 等）
│   ├── constants/       # 状态常量 + 配置值校验规则（config_rules.go）
│   └── res/             # 统一响应与错误码
├── router/v1/           # 路由层（system.go + demo.go 示例模块）
├── middleware/          # 中间件
│   ├── jwt_auth.go      # JWT认证（自动刷新、禁用/改密失效）
│   ├── token_blacklist.go # Token黑名单
│   ├── casbin_auth.go   # Casbin授权
│   ├── operation_log.go # 操作日志（异步写入+敏感字段脱敏）
│   ├── rate_limit.go    # 登录/API限流
│   └── cors.go          # 跨域处理
├── docs/                # Swagger 文档
├── util/                # 工具函数
│   ├── casbin_policy.go # Casbin策略生成（唯一入口）
│   ├── ensure_menus.go  # 默认菜单数据幂等迁移
│   ├── captcha.go       # 验证码生成与校验（内存 TTL 存储）
│   ├── jwt.go           # JWT 签发/解析/刷新（accessToken/refreshToken 双 Token）
│   ├── bcrypt.go        # 密码哈希
│   └── role_cache.go    # 角色名缓存（用于操作日志展示，角色变更后自动失效）等
├── global/              # 全局变量
├── conf/                # 配置加载（热更新原子替换，见 conf.GetConfig()）
├── core/                # 核心初始化
│   ├── conf.go          # 配置加载
│   ├── gorm.go          # 数据库连接
│   ├── security.go      # 启动安全检查（弱密钥/弱密码检测）
│   ├── casbin.go        # Casbin初始化（含数据迁移、策略重建）
│   ├── validator.go     # 自定义 Gin 校验器（phone / password / status）
│   └── logrus.go        # 日志按日轮转 + 保留期清理
├── flag/                # 命令行工具
├── AGENTS.md            # AI 编码代理与新开发者的架构/约定入口手册
├── Dockerfile           # API 镜像多阶段构建
├── docker-compose.yml   # 全栈编排（MySQL + API + UI）
├── docker-entrypoint.sh # 容器入口（渲染配置 → 迁移 → 启动）
├── setting.docker.yaml  # 容器配置模板（envsubst 占位符）
├── .env.example         # Docker 部署环境变量模板
├── setting.example.yaml # 配置模板（复制为 setting.yaml 后使用）
├── setting.yaml         # 本地配置（含敏感信息，已被 .gitignore 忽略，请勿提交）
├── Makefile             # 快捷命令
└── main.go              # 入口文件
```

### 架构分层说明

```
┌────────────────────────────────────────┐
│  api/v1/                               │
│  • 接收 HTTP 请求                       │
│  • 参数校验、绑定                        │
│  • 调用 Service 层                      │
│  • 返回 JSON 响应                       │
├────────────────────────────────────────┤
│  services/v1/                          │
│  • 业务逻辑实现                          │
│  • 数据库操作（ORM）                     │
│  • 事务管理                             │
│  • 返回业务错误或数据                     │
├────────────────────────────────────────┤
│  models/                               │
│  • 数据结构定义                          │
│  • 表名配置                             │
│  • 请求/响应 DTO                        │
└────────────────────────────────────────┘
```

**分层原则**：

- **API 层**：只处理 HTTP 相关，不直接操作数据库
- **Service 层**：处理业务逻辑，封装数据库操作
- **Model 层**：定义数据结构，保持简洁

## 📚 API 文档

项目集成了 Swagger API 文档，启动服务后可以访问：

```
http://localhost:8080/swagger/index.html
```

### Swagger 文档说明

Swagger 文档提供了以下功能：

- **在线测试**: 可直接在浏览器中测试 API 接口
- **认证支持**: 支持 JWT Token 认证（点击 Authorize 按钮输入 Bearer token）
- **参数说明**: 详细的请求/响应参数说明
- **示例代码**: 提供请求示例和响应示例

### 生成 Swagger 文档

```bash
# 安装 swag 工具
go install github.com/swaggo/swag/cmd/swag@latest

# 生成文档
make swagger
# 或
swag init -g main.go -o ./docs
```

### API 接口分类

| 分类     | 接口路径                                             | 说明                                                  |
| -------- | ---------------------------------------------------- | ----------------------------------------------------- |
| 认证     | `/api/v1/system/login`                               | 用户登录（需验证码），返回 accessToken + refreshToken |
| 认证     | `/api/v1/system/logout`                              | 用户登出，同时拉黑 accessToken 与 refreshToken        |
| 认证     | `/api/v1/system/captcha`                             | 获取验证码图片                                        |
| 认证     | `/api/v1/system/refresh-token`                       | 使用 refreshToken 换取新的双 Token                    |
| 用户     | `/api/v1/system/users/*`                             | 用户管理                                              |
| 用户     | `/api/v1/system/users/:id/unlock`                    | 解锁账户（清零登录失败锁定）                          |
| 用户     | `/api/v1/system/users/batch`、`/users/batch-status`  | 批量删除 / 批量启停用                                 |
| 在线用户 | `/api/v1/system/online-users`                        | 在线会话列表、强制下线（DELETE /:id）                 |
| 角色     | `/api/v1/system/roles/*`                             | 角色管理                                              |
| 菜单     | `/api/v1/system/menus/*`                             | 菜单管理                                              |
| 路由     | `/api/v1/system/routes`                              | 获取动态路由                                          |
| 上传     | `/api/v1/system/upload`                              | 图片上传（头像等，返回可访问 URL）                    |
| 操作日志 | `/api/v1/system/operation-logs/*`                    | 查询、删除、清空、Excel 导出                           |
| 登录日志 | `/api/v1/system/login-logs/*`                        | 查询、删除、清空、Excel 导出                           |
| 系统设置 | `/api/v1/system/settings`                            | 日志开关控制（兼容层，底层为参数配置）                |
| 参数配置 | `/api/v1/system/configs`                             | 配置 CRUD（系统设置-高级键值 Tab）                    |
| 参数配置 | `/api/v1/system/configs/key/:key`、`/configs/values` | 运行时读/写配置（设置表单与前端任意页面）             |
| 数据字典 | `/api/v1/system/dict-types`、`/dict-data`            | 字典类型与数据项管理                                  |
| 数据字典 | `/api/v1/system/dicts/:type`                         | 运行时字典查询（认证即可，供 useDict）                |
| 服务监控 | `/api/v1/system/monitor/server`                      | 系统资源/Go 运行时/DB 连接池/负载/网络/磁盘挂载点     |
| 示例模块 | `/api/v1/demo/articles`                              | 文章管理 CRUD（二次开发参考实现）                     |
| 定时任务 | `/api/v1/system/tasks`                               | 任务挂载/CRUD/手动触发/注册表/执行日志                |
| 备份恢复 | `/api/v1/system/backups`                             | 手动备份/下载/恢复（自动安全备份）/删除               |
| 通知公告 | `/api/v1/system/notices`                             | 公告 CRUD、发布/下线                                   |
| 消息中心 | `/api/v1/system/messages`                            | 当前用户公告、未读数、单条/全部已读                    |

## 🐳 Docker 一键部署（推荐）

一条命令拉起全栈（MySQL + API + UI），无需本地安装 Go/Node/MySQL。

**前提**：

1. 两个仓库**并列 clone**（compose 的 UI 构建上下文是 `../go-vue-admin-ui`）：

   ```bash
   git clone https://github.com/Liukers/go-vue-admin-api.git
   git clone https://github.com/Liukers/go-vue-admin-ui.git
   ```

2. 已安装 Docker 与 Docker Compose

**部署步骤**：

```bash
cd go-vue-admin-api

# 1. 准备环境变量并修改密钥（JWT_SIGNING_KEY 必须改！）
cp .env.example .env
# 生成强随机密钥：openssl rand -base64 48
vim .env

# 2. 构建并启动（首次构建较慢，Go 模块走 goproxy.cn、npm 走 npmmirror）
docker compose up -d

# 3. 访问
# 前端: http://localhost:8088 （默认账号 admin / admin123）
# API:  http://localhost:8080 （Swagger: /swagger/index.html；仅绑定 127.0.0.1 本机可达，外部流量经 UI 容器 nginx 反代）
```

**常用命令**：

```bash
docker compose logs -f api   # 查看 API 日志（mysql/ui 同理）
docker compose stop          # 停止（数据保留）
docker compose up -d         # 再次启动
docker compose down -v       # 停止并删除数据卷（重置全部数据，谨慎！）
```

**数据持久化**：四个命名卷——`mysql-data`（数据库）、`uploads-data`（用户上传文件，对应容器内 `/app/uploads`）、`backups-data`（SQL 备份，对应容器内 `/app/backups`）、`logs-data`（应用日志）。配置注入方式：容器启动时 entrypoint 用 `.env` 注入的环境变量渲染 `setting.docker.yaml` 生成 `setting.yaml`（模板见仓库根，无需手工维护容器内配置）；每次启动自动执行幂等迁移（`-db`）。

> UI 容器 nginx 将 `/api/` 与 `/uploads/` 反代到 `api:8080`，浏览器视角为同源请求，无需配置 CORS 白名单。

## 🚀 快速开始

> 以下为**本地开发**方式（源码运行）；容器化部署请用上方的 Docker 一键部署。

### 环境要求

- Go 1.25+
- MySQL 8.0+（5.7 语法兼容但未实测，推荐使用 8.0）

### 1. 克隆项目

```bash
git clone https://github.com/Liukers/go-vue-admin-api
cd go-vue-admin-api
```

### 2. 数据库初始化

创建 MySQL 数据库：

```sql
CREATE DATABASE go-vue-admin DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

### 3. 配置

`setting.yaml` 含数据库密码、JWT 密钥等敏感信息，已被 `.gitignore` 忽略，仓库中只提供模板。首次使用请先从模板复制一份：

```bash
cp setting.example.yaml setting.yaml
```

然后修改配置文件 `setting.yaml`：

> **以下为需重点修改的配置节选，完整配置以 `setting.example.yaml` 为准**（还含 db-type、casbin-config、zap 日志等必需段，请勿用本节选整体替换 setting.yaml，否则启动会因缺少必需配置而失败）：

```yaml
system:
  addr: 8080 # 服务端口
  mode: debug # 运行模式: debug/release
  trust-proxy: false # 是否信任反向代理的 X-Forwarded-For（生产环境有 Nginx/Traefik 时设为 true）

mysql:
  path: localhost
  port: 3306
  config: "charset=utf8mb4&parseTime=True&loc=Local"
  db-name: go-vue-admin
  username: root
  password: "your-password"
  max-idle-conns: 10
  max-open-conns: 100
  log-mode: info # 生产环境建议改为 warn，避免全量SQL及参数进入日志

jwt:
  signing-key: your-secret-key # JWT签名密钥（生产环境必须修改）
  access-token-expires-time: 2 # accessToken 过期时间（小时，支持小数如 0.02=72秒），用于访问业务接口
  refresh-token-expires-time: 168 # refreshToken 过期时间（小时），用于换取新的 accessToken，建议 7 天以上
  # expires-time: 24 # 兼容旧配置：当 access-token-expires-time 未配置时生效
  buffer-time: 1 # 自动刷新缓冲时间（小时，支持小数）：accessToken 过期前多久触发无感刷新
  issuer: go-vue-admin # JWT签发者

# 跨域配置（CORS）
# 开发环境：如需调试可临时将 allow-all 设为 true，但会忽略 whitelist
# 生产环境：必须设置 allow-all: false，在 whitelist 中配置前端域名
# 注意：whitelist 条目的 allow-headers/allow-methods/expose-headers 留空时使用内置默认值
# （默认允许头已包含 X-Refresh-Token，前端登出请求依赖它）
cors:
  mode: strict-whitelist
  allow-all: false
  whitelist:
    - allow-origin: "http://localhost:8848" # 开发环境前端地址
      allow-headers: "content-type, authorization, x-requested-with, x-refresh-token"
      allow-methods: "GET, POST, PUT, DELETE, OPTIONS"
      expose-headers: "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type, Authorization, X-Refresh-Token"
      allow-credentials: true
    # - allow-origin: "https://your-frontend-domain.com" # 生产环境前端地址
    #   allow-headers: "content-type, authorization, x-requested-with, x-refresh-token"
    #   allow-methods: "GET, POST, PUT, DELETE, OPTIONS"
    #   expose-headers: "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type, Authorization, X-Refresh-Token"
    #   allow-credentials: true
```

### 4. 运行

```bash
# 下载依赖
go mod tidy

# 初始化数据库（创建表和基础数据）
go run main.go -db

# 启动服务
go run main.go

# 或编译运行
go build -o go-vue-admin-api
./go-vue-admin-api
```

服务默认运行在 `http://localhost:8080`

> **注意**：开发/生产模式的代理信任策略已在代码中区分配置（`system.trust-proxy`），无需手动处理。

### 5. 访问 Swagger 文档

打开浏览器访问：`http://localhost:8080/swagger/index.html`

默认账号：

- 用户名：`admin`
- 密码：`admin123`

## 🔌 前端配套（可选）

本项目可作为独立 API 服务部署，也可以配合前端使用：

### 方式一：配合配套前端（推荐）

我们提供了配套的 Vue3 管理界面：

| 仓库                | GitHub                                               | Gitee                                              |
| ------------------- | ---------------------------------------------------- | -------------------------------------------------- |
| **go-vue-admin-ui** | [GitHub](https://github.com/Liukers/go-vue-admin-ui) | [Gitee](https://gitee.com/liukers/go-vue-admin-ui) |

**快速启动完整项目**：

```bash
# 1. 克隆后端
git clone https://github.com/Liukers/go-vue-admin-api.git
# 或 git clone https://gitee.com/liukers/go-vue-admin-api.git
cd go-vue-admin-api
go run main.go -db  # 初始化数据库
go run main.go      # 启动后端 (端口 8080)

# 2. 克隆前端（新终端）
git clone https://github.com/Liukers/go-vue-admin-ui.git
# 或 git clone https://gitee.com/liukers/go-vue-admin-ui.git
cd go-vue-admin-ui
pnpm install
pnpm dev  # 启动前端 (端口 8848)
```

### 方式二：独立部署 API

本项目提供标准 RESTful API，可独立部署供任意客户端使用：

```bash
# 部署 API 服务
go build -o go-vue-admin-api
./go-vue-admin-api

# API 文档地址
http://localhost:8080/swagger/index.html
```

**支持的客户端**：

- Vue/React/Angular 等前端框架
- 移动端 App（iOS/Android）
- 小程序（微信/支付宝等）
- 第三方系统对接

### API 配置说明

- **Base URL**：`http://localhost:8080/api/v1`
- **认证方式**：JWT 双 Token（Header: `Authorization: Bearer {accessToken}`；刷新接口使用 `Authorization: Bearer {refreshToken}`）
- **跨域支持**：已配置 CORS，支持浏览器端调用
- **文档地址**：`http://localhost:8080/swagger/index.html`

## 🛠️ 开发指南

### 如何新增 API 接口

参考项目中已有的**用户管理**实现：

**1. 创建数据模型** (`models/`)

参考 `models/system_user.go`：

- 定义结构体，添加 `gorm` 标签
- 实现 `TableName()` 方法
- 定义请求/响应 DTO

**2. 创建 Service 层** (`services/v1/`)

参考 `services/v1/system_user.go`：

- 实现业务逻辑
- 使用 `global.DB` 操作数据库
- 返回业务错误或数据

**3. 创建 API 接口层** (`api/v1/`)

参考 `api/v1/system_user.go`：

- 接收 HTTP 请求
- 参数校验、绑定
- 调用 Service 层
- 返回 JSON 响应

**4. 注册路由** (`router/v1/`)

参考 `router/v1/system.go`：

- 创建路由组
- 使用 `middleware.JWTAuth()` 保护需要认证的路由
- 注册到入口 `router/v1/enter.go`

**5. 生成 Swagger 文档**

```bash
make swagger
# 或
swag init -g main.go -o ./docs
```

### 如何新增定时任务

定时任务采用“代码注册 + 页面挂载”机制：先在 Go 代码中注册任务实现，重启后再到「系统管理 → 定时任务 → 新增任务」配置调度。页面不能创建任意 shell 命令或 SQL 任务。

**1. 注册任务实现**

在 `main.go` 的 `registerBuiltinTasks()` 或业务代码的启动初始化处调用 `RegisterTask`：

```go
servicesv1.RegisterTask("my_daily_job", "我的每日任务",
	func(ctx context.Context) (string, error) {
		// 在这里调用你的 Service 方法；长任务应响应 ctx 取消
		return "执行完成", nil
	})
```

任务函数返回的字符串会写入执行日志；返回 `error` 会标记本次执行失败。同一任务运行中不会并发重入，停机时会收到 `ctx` 取消信号。

**2. 在页面挂载调度**

重启后端后，新注册的任务会出现在「新增任务」下拉框中。选择任务并配置：

- CRON：标准 5 段表达式，或 `@daily`、`@hourly`、`@every 1h` 等 robfig/cron 描述符
- 状态：启用或禁用
- 备注：用途说明

`task_key` 是注册时的唯一标识，每个标识只能挂载一次。项目内置的 `token_blacklist_cleanup`、`session_cleanup`、`db_backup` 已自动挂载，不能通过新增页面重复创建。若需开发启动时自动挂载且禁止删除的系统任务，再同步维护 `services/v1/system_task.go` 中的 `builtinTaskSeeds`。

**3. 验证任务**

为 Service 业务逻辑补充单元测试，并在页面手动执行一次，到「执行日志」确认结果；需要取消语义的任务还应覆盖停机或 `ctx.Done()` 分支。

### 单元测试

```bash
make test   # 等价于 go test -race ./...
```

测试基于 **sqlite 内存数据库**，运行测试无需 MySQL；涉及全局依赖（`global.DB`/`global.Log`）的测试会在用例内自行替换为内存实例。

覆盖认证/双Token/黑名单/登录锁定/参数配置/数据字典/在线用户会话/批量操作/上传校验/服务监控/限流/菜单与字典种子迁移/示例模块/路由冲突冒烟等核心链路（详见各 `*_test.go`）。

### AGENTS.md

仓库根的 `AGENTS.md` 是 **AI 编码代理与新开发者的架构/约定入口手册**：目录职责、分层调用方向、错误处理与配置读取约定、关键机制速查（带文件:行号）、"改 XX 先读这些文件"索引。改动架构或约定时请同步更新它。

## 🔐 认证说明

### 双 Token 认证机制

本项目采用 **accessToken + refreshToken** 双 Token 机制，兼顾安全性与长周期免登录体验：

| Token 类型       | 有效期（默认） | 用途                 | 失效场景                      |
| ---------------- | -------------- | -------------------- | ----------------------------- |
| **accessToken**  | 2 小时         | 访问业务接口         | 过期、登出、改密、被禁用/锁定 |
| **refreshToken** | 7 天           | 换取新的 accessToken | 过期、登出、改密、被禁用/锁定 |

#### 登录响应示例

```json
{
  "code": 200,
  "message": "success",
  "data": {
    "accessToken": "{accessToken}",
    "expiresAt": 1893456000,
    "refreshToken": "{refreshToken}",
    "refreshExpiresAt": 1894056000,
    "userInfo": { ... }
  }
}
```

#### 访问业务接口

在请求头中携带 accessToken：

```
Authorization: Bearer {accessToken}
```

#### accessToken 自动刷新

当 accessToken 临近过期（默认过期前 1 小时），`JWTAuth` 中间件会自动签发新的 accessToken，并通过响应头返回：

```
X-Refresh-Token: {newAccessToken}
```

前端检测到该响应头后，更新本地 accessToken。

#### accessToken 已过期后的续期

若 accessToken 已过期但 refreshToken 仍有效，前端应使用 refreshToken 调用 `/api/v1/system/refresh-token`：

```
Authorization: Bearer {refreshToken}
```

后端会返回新的双 Token，并将旧 refreshToken 加入黑名单。

#### 登出

登出接口应同时携带 accessToken 和 refreshToken（refreshToken 通过 `X-Refresh-Token` header 传递；refreshToken 缺失时仅拉黑 accessToken，refreshToken 在过期前仍有效），后端会将两个 Token 加入黑名单：

```
Authorization: Bearer {accessToken}
X-Refresh-Token: {refreshToken}
```

#### 修改密码 / 禁用用户 / 禁用角色

- 修改密码后 `passwordVersion` 递增，旧双 Token 立即失效。
- 用户被禁用或角色被禁用后，已签发的 Token 即时失效。

### 权限控制

系统采用 **RBAC + Casbin** 模型：

```
用户 → 角色 → 菜单/按钮权限 → Casbin 策略 → API 访问控制
```

- **JWT 认证**: `middleware.JWTAuth()` 验证用户身份（禁用用户、改密后的旧 token 立即失效）
- **Casbin 授权**: `middleware.CasbinAuth()` 验证 API 访问权限（`keyMatch2` 匹配，支持 `:id` 路径参数）
- **按钮级权限**: 菜单表支持目录/菜单/按钮三种类型，菜单与按钮通过 `api_path` + `method` 字段声明其关联的后端接口，权限策略由菜单数据直接生成，新增模块无需改动代码
- **内置权限点**: 每个业务菜单内置 `查看`（控制列表访问）、`新增`、`编辑`、`删除` 等按钮权限点，角色管理中只勾 `查看` 即为只读角色，按需组合即可
- **前端联动**: 登录/用户信息接口返回 `perms` 权限标识数组，前端按钮通过 `v-perms` 指令控制显隐
- **自动同步**: 角色菜单权限变更时，Casbin 策略自动重建；启动时自动补齐默认菜单数据并全量重建策略
- **权限存储**: 策略存储在 MySQL `casbin_rule` 表中
- **超级管理员**: `admin` 角色固定授予 `/*` 全部接口权限

### 系统设置

支持动态开关控制：

| 设置项       | 说明              | 影响                   |
| ------------ | ----------------- | ---------------------- |
| 操作日志记录 | 开启/关闭操作日志 | 控制日志记录和菜单显示 |
| 登录日志记录 | 开启/关闭登录日志 | 控制日志记录和菜单显示 |

设置变更后立即生效，无需重启服务。

## 📝 常用命令

### Makefile 快捷命令

```bash
# 构建项目
make build

# 运行项目
make run

# 生成 swagger 文档
make swagger

# 初始化数据库
make db

# 重置数据库
make reset-db

# 重置管理员密码
make reset-pwd

# 运行单元测试（sqlite 内存库，无需 MySQL）
make test

# 启用 git pre-push 钩子（每个 clone 执行一次，push 前自动 vet/gofmt/test）
make hooks

# 安装 swag 工具 / 清理编译产物 / 下载依赖
make install-swag
make clean
make deps

# 查看所有命令
make help
```

### Go 命令

```bash
# 初始化数据库
go run main.go -db

# 重置数据库
go run main.go -reset-db

# 重置管理员密码
go run main.go -reset-pwd

# 查看帮助
go run main.go -h

# 编译
go build -o go-vue-admin-api

# 运行
./go-vue-admin-api
```

## 📦 部署

### 生产环境准备

部署前必须修改以下配置：

1. **修改 JWT 密钥与 Token 有效期**（`setting.yaml`）

   ```yaml
   jwt:
     signing-key: your-strong-secret-key-here # 生产环境必须使用强密钥（可用 openssl rand -base64 48 生成）
     access-token-expires-time: 2 # accessToken 过期时间（小时，支持小数如 0.02=72秒，便于测试无感刷新）
     refresh-token-expires-time: 168 # refreshToken 过期时间（小时），即 7 天免登录
     buffer-time: 1 # accessToken 过期前 1 小时自动无感刷新
   ```

   > release 模式下若检测到已知弱密钥，服务将拒绝启动；debug 模式仅打印警告。
   > 注意：更换密钥后所有已签发的 token 立即失效，用户需重新登录。

2. **配置反向代理信任**（`setting.yaml`）

   如果使用 Nginx/Traefik 等反向代理，设为 `true` 以正确获取客户端真实 IP（影响限流和日志）：

   ```yaml
   system:
     trust-proxy: true
   ```

   **直连暴露模式请保持 `false`**，否则客户端可伪造 IP 绕过登录限流。

3. **修改数据库密码**

   ```yaml
   mysql:
     password: "your-strong-password"
   ```

4. **持久化上传与备份目录**

   `./uploads` 保存用户上传的文件（头像等），通过 `/uploads` 静态路径公开访问；`./backups` 保存完整 SQL 备份。两者都需挂载持久卷，否则重建容器后文件丢失。SQL 备份包含完整业务数据，应限制目录权限并纳入安全备份策略：

   ```yaml
   # docker 示例
   volumes:
     - ./uploads:/app/uploads
     - ./backups:/app/backups
   ```

5. **切换运行模式**

   ```yaml
   system:
     mode: release # 改为 release 模式
   ```

6. **配置 CORS 白名单**
   ```yaml
   cors:
     mode: strict-whitelist
     allow-all: false # 关闭允许所有
     whitelist:
       - allow-origin: "https://your-frontend-domain.com"
         allow-headers: "content-type, authorization, x-requested-with, x-refresh-token"
         allow-methods: "GET, POST, PUT, DELETE, OPTIONS"
         expose-headers: "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type, Authorization, X-Refresh-Token"
         allow-credentials: true
   ```

### 编译部署

```bash
# 编译（Linux）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o go-vue-admin-api

# 复制到服务器
cp go-vue-admin-api setting.yaml /opt/go-admin/

# 运行
./go-vue-admin-api
```

### 版本升级

从旧版本升级后，首次启动前请执行一次数据迁移（新增字段、补齐按钮权限数据并重建权限策略，幂等可重复执行）：

```bash
./go-vue-admin-api -db
```

> **注意**：近期更新涉及以下表结构变更，`go run main.go -db` 会自动完成迁移（幂等）：
>
> - `system_user` 表新增 `deleted_at` 软删除字段
> - `system_user` 表的 `username` 唯一索引改为普通索引（避免软删除后唯一冲突）
> - `token_blacklist` 表新增 `token_type` 和 `user_id` 字段
> - 新增 5 张表：`system_login_session`（登录会话）、`system_config`（参数配置）、`system_dict_type`/`system_dict_data`（数据字典）、`demo_article`（示例文章），由 `-db` 或启动时自动幂等建表并种入内置数据，无需手工干预
>
> 若选择手动升级，也可执行（唯一索引名以实际为准，可用 `SHOW INDEX FROM system_user` 查看，GORM 默认命名为 `uk_system_user_username`）：
>
> ```sql
> ALTER TABLE system_user ADD COLUMN deleted_at DATETIME NULL;
> ALTER TABLE system_user DROP INDEX uk_system_user_username;
> ALTER TABLE system_user ADD INDEX idx_system_user_username (username);
> ALTER TABLE token_blacklist ADD COLUMN token_type VARCHAR(32) NOT NULL DEFAULT 'access' COMMENT 'Token类型: access/refresh';
> ALTER TABLE token_blacklist ADD COLUMN user_id BIGINT DEFAULT 0 COMMENT '所属用户ID';
> ALTER TABLE token_blacklist ADD INDEX idx_user_id (user_id);
> ```

### 运维

- **健康检查**：`GET /healthz`（无需鉴权），供容器/负载均衡探活
- **优雅停机**：收到 SIGINT/SIGTERM 后停止接收新请求，在途请求最多 10 秒完成，日志队列排空后退出
- **日志管理**：日志按日切割存于 `logs/` 目录，按参数配置 `sys.log.retentionDays`（默认 30 天）自动清理旧文件
- **配置热更新**：修改 `setting.yaml` 后自动生效（原子替换，无并发竞争）；被启动期一次性读取的项（如数据库连接、端口）仍需重启生效

### Docker 部署

仓库根已提供生产可用的容器化文件，直接使用即可（完整全栈编排见上方「🐳 Docker 一键部署」）：

- `Dockerfile`：多阶段构建（golang:1.25-alpine 编译 → alpine 运行，CGO_ENABLED=0，GOPROXY=goproxy.cn）
- `docker-entrypoint.sh`：entrypoint 从 `setting.docker.yaml` 模板渲染配置 → 幂等迁移（`-db`）→ 启动服务
- `docker-compose.yml`：MySQL + API + UI 三服务编排（健康检查、数据卷、依赖顺序）
- `.env.example`：环境变量模板（数据库密码、JWT 密钥、端口）
- `.dockerignore`：构建上下文精简（本地 setting.yaml/logs/uploads 不进镜像）

仅构建 API 镜像（不用 compose）：

```bash
docker build -t go-vue-admin-api .
docker run -d -p 8080:8080 \
  -e MYSQL_ROOT_PASSWORD=your-db-password \
  -e JWT_SIGNING_KEY=$(openssl rand -base64 48) \
  -v $(pwd)/uploads:/app/uploads \
  go-vue-admin-api
```

## 🙏 致谢

### 依赖项目

| 项目         | 说明         | 地址                               |
| ------------ | ------------ | ---------------------------------- |
| **Gin**      | Go Web 框架  | https://github.com/gin-gonic/gin   |
| **GORM**     | Go ORM 库    | https://github.com/go-gorm/gorm    |
| **Swagger**  | API 文档工具 | https://github.com/swaggo/swag     |
| **JWT-Go**   | JWT 认证库   | https://github.com/golang-jwt/jwt  |
| **Casbin**   | 权限管理库   | https://github.com/casbin/casbin   |
| **Viper**    | 配置管理库   | https://github.com/spf13/viper     |
| **logrus**   | 日志库       | https://github.com/sirupsen/logrus |
| **gopsutil** | 系统监控库   | https://github.com/shirou/gopsutil |

## 📄 许可证

MIT License

## 🔗 相关仓库

| 平台       | 地址                                        |
| ---------- | ------------------------------------------- |
| **GitHub** | https://github.com/Liukers/go-vue-admin-api |
| **Gitee**  | https://gitee.com/liukers/go-vue-admin-api  |

**配套前端**：

- GitHub: https://github.com/Liukers/go-vue-admin-ui
- Gitee: https://gitee.com/liukers/go-vue-admin-ui

## 💬 问题反馈

- GitHub Issues: https://github.com/Liukers/go-vue-admin-api/issues
- Gitee Issues: https://gitee.com/liukers/go-vue-admin-api/issues

---

**如果觉得项目有帮助，请给个 Star ⭐️ 支持一下！**
