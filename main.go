package main

import (
	"context"
	"fmt"
	"go-vue-admin/core"
	"go-vue-admin/docs"
	"go-vue-admin/flag"
	"go-vue-admin/global"
	"go-vue-admin/middleware"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/router/v1"
	servicesv1 "go-vue-admin/services/v1"
	"go-vue-admin/util"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

// @title Go-Vue-Admin API
// @version 2.3.0
// @description 基于 Go (Gin) 的轻量级 RBAC 后台管理 API 服务：双 Token 无感刷新、RBAC 权限管理、数据字典、参数配置、在线用户、服务监控。
// @contact.name Liukers
// @contact.url https://github.com/Liukers/go-vue-admin-api
// @license.name MIT
// @license.url https://github.com/Liukers/go-vue-admin-api/blob/main/LICENSE
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description 输入格式：Bearer {accessToken}

func main() {
	opt := flag.Parse()

	// 初始化配置（必须在数据库初始化之前）
	core.InitConf("./setting.yaml")

	core.InitLogrus()
	global.Log.Info("日志初始化成功")

	// 配置安全检查（弱密钥/弱密码告警，release模式下命中弱JWT密钥将拒绝启动）
	core.CheckConfigSecurity()

	core.InitValidator()
	global.Log.Info("验证器初始化成功")

	global.DB = core.InitGorm()
	if global.DB == nil {
		global.Log.Fatal("数据库连接失败，请检查配置文件中的数据库配置")
	}
	global.Log.Info("数据库连接成功")

	// 初始化token黑名单表（失败即退出，黑名单不可用时不应继续运行）
	if err := middleware.InitTokenBlacklistTable(); err != nil {
		global.Log.Fatalf("初始化token黑名单表失败: %v", err)
	}

	// 登录会话表随版本新增，启动时幂等建表：
	// 避免老库未执行 -db 迁移时登录写会话报错（AutoMigrate 只增不删，安全可重复）
	if err := global.DB.AutoMigrate(&models.SystemLoginSession{}); err != nil {
		global.Log.Fatalf("初始化登录会话表失败: %v", err)
	}

	// 通用配置表与内置键启动兜底（老库未跑 -db 时开关读取不至于落空，幂等）
	if err := global.DB.AutoMigrate(&models.SystemConfig{}); err != nil {
		global.Log.Fatalf("初始化参数配置表失败: %v", err)
	}
	if err := servicesv1.EnsureBuiltinConfigs(global.DB); err != nil {
		global.Log.Errorf("内置配置键初始化失败: %v", err)
	}

	// 数据字典表与内置字典启动兜底（幂等）
	if err := global.DB.AutoMigrate(&models.SystemDictType{}, &models.SystemDictData{}, &models.DemoArticle{},
		&models.SystemScheduledTask{}, &models.SystemScheduledTaskLog{}, &models.SystemBackupRecord{},
		&models.SystemNotice{}, &models.SystemNoticeRead{}, &models.OperationLog{}, &models.LoginLog{}); err != nil {
		global.Log.Fatalf("初始化数据字典/示例/任务/备份/公告/日志表失败: %v", err)
	}
	if err := servicesv1.EnsureBuiltinTasks(global.DB); err != nil {
		global.Log.Errorf("内置定时任务初始化失败: %v", err)
	}
	if err := servicesv1.EnsureBuiltinDicts(global.DB); err != nil {
		global.Log.Errorf("内置字典初始化失败: %v", err)
	}

	// 日志初始化早于数据库连接，启动时按默认天数清过一次；
	// DB 就绪后按参数配置 sys.log.retentionDays 再清一次（配置值小于默认值时补清）
	core.CleanExpiredLogs((&servicesv1.SystemConfigService{}).GetIntConfigClamped(constants.ConfigKeyLogRetentionDays, 30,
		constants.BuiltinConfigValueRules[constants.ConfigKeyLogRetentionDays].Min,
		constants.BuiltinConfigValueRules[constants.ConfigKeyLogRetentionDays].Max))

	// 鉴权组件不可用时继续运行会导致中间件nil指针panic，必须fail-fast
	global.Casbin = core.InitCasbin()
	if global.Casbin == nil {
		global.Log.Fatal("Casbin权限管理初始化失败，服务终止启动，请检查数据库连接及casbin配置")
	}
	global.Log.Info("Casbin权限管理初始化成功")

	// 放在数据库初始化之后，这样数据库操作才能正常执行
	if opt.ResetDB {
		flag.ResetDB()
		os.Exit(0)
	}

	if opt.DB {
		flag.MigrateDB()
		os.Exit(0)
	}

	if opt.Help {
		flag.Usage()
		os.Exit(0)
	}

	if opt.ResetPwd {
		flag.ResetAdminPassword()
		os.Exit(0)
	}

	if global.Config.System.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.Default()

	// 配置受信任的代理（生产环境应配置具体IP，开发环境设为nil禁用警告）
	// 参考: https://pkg.go.dev/github.com/gin-gonic/gin#readme-don-t-trust-all-proxies
	if global.Config.System.Mode == "release" {
		// 生产环境：配置你的反向代理服务器IP或CIDR
		r.SetTrustedProxies([]string{"127.0.0.1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"})
	} else {
		// 开发环境：禁用代理信任（消除警告）
		r.SetTrustedProxies(nil)
	}

	docs.InitSwagger(r)
	global.Log.Infof("Swagger 文档初始化成功，访问地址: http://localhost:%d/swagger/index.html", global.Config.System.Addr)

	v1.InitRouter(r)
	global.Log.Info("路由初始化成功")

	// 启动时保留一次性清理（原行为）；常驻每日清理由定时任务调度器接管
	middleware.RunStartupCleanupOnce()

	// 注册内置任务实现（安全边界：仅代码注册任务可被调度）
	registerBuiltinTasks()

	// 启动定时任务调度器（从 DB 加载启用任务；优雅停机时停止）
	taskSvc := &servicesv1.SystemTaskService{}
	taskSvc.LoadAndStart()

	// 启动角色名缓存失效器，防止角色改名后操作日志长期展示旧名称
	util.StartRoleNameCacheInvalidator()

	addr := fmt.Sprintf(":%d", global.Config.System.Addr)
	srv := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	// 在单独协程中监听，主协程等待退出信号
	go func() {
		global.Log.Infof("服务器启动成功，监听地址: %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			global.Log.Fatalf("服务器启动失败: %v", err)
		}
	}()

	// 等待中断信号，优雅停机
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	global.Log.Info("收到退出信号，正在优雅停机...")

	// 给在途请求最多10秒完成
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		global.Log.Errorf("服务器优雅停机失败: %v", err)
	}

	// 停止新任务并取消任务上下文，最多再等待 10 秒让运行中任务收尾。
	taskCtx, stopTasks := context.WithTimeout(context.Background(), 10*time.Second)
	if err := taskSvc.StopScheduler(taskCtx); err != nil {
		global.Log.Errorf("定时任务优雅停机失败: %v", err)
	}
	stopTasks()

	// 等待日志队列消费完毕，避免进程退出时丢失日志
	servicesv1.WaitLoginLogsFlushed(3 * time.Second)
	middleware.WaitOperationLogsFlushed(3 * time.Second)

	global.Log.Info("服务器已安全退出")
}

// registerBuiltinTasks 注册内置任务实现（main 作为组合根，连接 middleware 与 services）
// 安全边界：只有在这里或业务代码中显式注册的任务才能被调度，禁止任意 shell/SQL
func registerBuiltinTasks() {
	servicesv1.RegisterTask(servicesv1.TaskKeyTokenBlacklistCleanup, "过期Token黑名单清理",
		func(ctx context.Context) (string, error) {
			tb := &middleware.TokenBlacklist{}
			if err := tb.CleanupExpired(); err != nil {
				return "", err
			}
			middleware.SweepExpiredRefreshLocks()
			return "过期黑名单与刷新锁清理完成", nil
		})

	servicesv1.RegisterTask(servicesv1.TaskKeySessionCleanup, "过期登录会话清理",
		func(ctx context.Context) (string, error) {
			sessionSvc := &servicesv1.SystemOnlineService{}
			if err := sessionSvc.CleanExpiredSessions(); err != nil {
				return "", err
			}
			return "过期登录会话清理完成", nil
		})

	backupSvc := &servicesv1.SystemBackupService{}
	servicesv1.RegisterTask(servicesv1.TaskKeyDBBackup, "数据库定时备份",
		func(ctx context.Context) (string, error) {
			record, err := backupSvc.CreateBackup(2)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("备份文件 %s（%d 字节）", record.FileName, record.FileSize), nil
		})
}
