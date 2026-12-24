package v1

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

// SystemTaskService 定时任务服务
type SystemTaskService struct{}

// TaskFunc 任务执行函数：返回结果消息（失败返回 error）
type TaskFunc func(ctx context.Context) (string, error)

// 内置任务 key 常量
const (
	TaskKeyTokenBlacklistCleanup = "token_blacklist_cleanup"
	TaskKeySessionCleanup        = "session_cleanup"
	TaskKeyDBBackup              = "db_backup"
	// maxTaskLogRows 执行日志保留上限（超出按 id 删旧，防无限增长）
	maxTaskLogRows = 1000
)

// 已注册任务表（二开者通过 RegisterTask 扩展，禁止任意 shell/SQL）
var (
	taskRegistry   = make(map[string]models.TaskRegistryItem)
	taskFuncs      = make(map[string]TaskFunc)
	taskRegistryMu sync.RWMutex
)

// RegisterTask 注册可调度任务（进程启动时调用，幂等覆盖同名实现）
func RegisterTask(key, name string, fn TaskFunc) {
	taskRegistryMu.Lock()
	defer taskRegistryMu.Unlock()
	taskRegistry[key] = models.TaskRegistryItem{TaskKey: key, TaskName: name}
	taskFuncs[key] = fn
}

// ListTaskRegistry 返回已注册任务列表（按 key 排序）
func ListTaskRegistry() []models.TaskRegistryItem {
	taskRegistryMu.RLock()
	defer taskRegistryMu.RUnlock()
	items := make([]models.TaskRegistryItem, 0, len(taskRegistry))
	for _, item := range taskRegistry {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].TaskKey < items[j].TaskKey })
	return items
}

func getTaskFunc(key string) (TaskFunc, bool) {
	taskRegistryMu.RLock()
	defer taskRegistryMu.RUnlock()
	fn, ok := taskFuncs[key]
	return fn, ok
}

// 单例调度器（标准 5 段 CRON + @描述符；不加 WithSeconds，与规格一致）
var (
	taskCron    = cron.New()
	taskCronMu  sync.Mutex
	taskEntries = make(map[uint]cron.EntryID)
	taskLocksMu sync.Mutex
	taskLocks   = make(map[uint]*sync.Mutex)

	taskLifecycleMu sync.Mutex
	taskCtx         context.Context
	taskCancel      context.CancelFunc
	taskAccepting   = true
	taskWG          sync.WaitGroup
)

func init() {
	taskCtx, taskCancel = context.WithCancel(context.Background())
}

// resetTaskExecution 在启动或测试重置时建立新的任务取消域。
func resetTaskExecution() {
	taskLifecycleMu.Lock()
	defer taskLifecycleMu.Unlock()
	if taskCtx.Err() != nil {
		taskCtx, taskCancel = context.WithCancel(context.Background())
	}
	taskAccepting = true
}

// ValidateCronExpr 校验 CRON 表达式（标准 5 段或 robfig @描述符）
func ValidateCronExpr(expr string) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return res.NewAppError(res.ErrorCodeParamInvalid, "CRON 表达式不能为空")
	}
	if _, err := cron.ParseStandard(expr); err != nil {
		return res.NewAppError(res.ErrorCodeParamInvalid, fmt.Sprintf("CRON 表达式不合法: %v", err))
	}
	return nil
}

// LoadAndStart 启动调度器并从 DB 加载全部启用任务
func (s *SystemTaskService) LoadAndStart() {
	resetTaskExecution()
	taskCronMu.Lock()
	defer taskCronMu.Unlock()
	if !taskCronRunning {
		taskCron.Start()
		taskCronRunning = true
	}
	var tasks []models.SystemScheduledTask
	if err := global.DB.Where("status = ?", constants.StatusEnabled).Find(&tasks).Error; err != nil {
		global.Log.Errorf("加载定时任务失败: %v", err)
		return
	}
	for i := range tasks {
		s.scheduleLocked(&tasks[i])
	}
	global.Log.Infof("定时任务调度器已启动（%d 个启用任务）", len(tasks))
}

var taskCronRunning bool

// scheduleLocked 在 taskCronMu 保护下重挂任务（禁用则仅摘除）
func (s *SystemTaskService) scheduleLocked(task *models.SystemScheduledTask) {
	if entryID, ok := taskEntries[task.ID]; ok {
		taskCron.Remove(entryID)
		delete(taskEntries, task.ID)
	}
	if task.Status != constants.StatusEnabled {
		return
	}
	fn, ok := getTaskFunc(task.TaskKey)
	if !ok {
		global.Log.Warnf("任务 %s 未注册实现，跳过调度", task.TaskKey)
		return
	}
	taskID := task.ID
	entryID, err := taskCron.AddFunc(task.CronExpr, func() {
		s.startTask(taskID, fn, 1)
	})
	if err != nil {
		global.Log.Errorf("挂载任务[%d] CRON 表达式失败: %v", taskID, err)
		return
	}
	taskEntries[taskID] = entryID
}

// RefreshTask 任务更新/删除后同步刷新调度
func (s *SystemTaskService) RefreshTask(id uint) {
	taskCronMu.Lock()
	defer taskCronMu.Unlock()
	var task models.SystemScheduledTask
	if err := global.DB.First(&task, id).Error; err != nil {
		if entryID, ok := taskEntries[id]; ok {
			taskCron.Remove(entryID)
			delete(taskEntries, id)
		}
		return
	}
	s.scheduleLocked(&task)
}

// ReloadTasks 从数据库全量重建调度项，用于数据库恢复后消除内存与快照差异。
func (s *SystemTaskService) ReloadTasks() error {
	taskCronMu.Lock()
	defer taskCronMu.Unlock()

	for id, entryID := range taskEntries {
		taskCron.Remove(entryID)
		delete(taskEntries, id)
	}
	var tasks []models.SystemScheduledTask
	if err := global.DB.Where("status = ?", constants.StatusEnabled).Find(&tasks).Error; err != nil {
		return err
	}
	for i := range tasks {
		s.scheduleLocked(&tasks[i])
	}
	return nil
}

// StopScheduler 停止新任务并取消执行上下文，等待定时与手动任务结束或 ctx 超时。
func (s *SystemTaskService) StopScheduler(ctx context.Context) error {
	taskLifecycleMu.Lock()
	taskAccepting = false
	taskCancel()
	taskLifecycleMu.Unlock()

	var cronCtx context.Context
	taskCronMu.Lock()
	if taskCronRunning {
		cronCtx = taskCron.Stop()
		taskCronRunning = false
	}
	taskCronMu.Unlock()

	done := make(chan struct{})
	go func() {
		if cronCtx != nil {
			<-cronCtx.Done()
		}
		taskWG.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// startTask 在生命周期锁内登记任务，避免与 StopScheduler 的 Wait 竞态。
func (s *SystemTaskService) startTask(taskID uint, fn TaskFunc, triggerType int) bool {
	taskLifecycleMu.Lock()
	if !taskAccepting {
		taskLifecycleMu.Unlock()
		return false
	}
	ctx := taskCtx
	taskWG.Add(1)
	taskLifecycleMu.Unlock()

	go func() {
		defer taskWG.Done()
		if _, err := s.execute(ctx, taskID, fn, triggerType); err != nil {
			global.Log.Warnf("任务[%d]执行失败(trigger=%d): %v", taskID, triggerType, err)
		}
	}()
	return true
}

// ==================== 任务 CRUD ====================

func (s *SystemTaskService) ListTasks(page, pageSize int, keyword string) ([]models.SystemScheduledTask, int64, error) {
	var tasks []models.SystemScheduledTask
	var total int64
	query := global.DB.Model(&models.SystemScheduledTask{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("task_key LIKE ? OR task_name LIKE ?", like, like)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := query.Order("id ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&tasks).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return tasks, total, nil
}

// CreateTask 挂载已注册任务（task_key 必须在注册表中，task_name 取自注册表）
func (s *SystemTaskService) CreateTask(req *models.SystemTaskCreateReq) error {
	item, ok := findRegistryItem(req.TaskKey)
	if !ok {
		return res.NewAppError(res.ErrorCodeBusinessError, "任务未注册，禁止挂载未知任务")
	}
	if err := ValidateCronExpr(req.CronExpr); err != nil {
		return err
	}
	var count int64
	global.DB.Model(&models.SystemScheduledTask{}).Where("task_key = ?", req.TaskKey).Count(&count)
	if count > 0 {
		return res.NewAppError(res.ErrorCodeBusinessError, "该任务已挂载")
	}
	now := models.LocalTime(time.Now())
	task := models.SystemScheduledTask{
		TaskKey:   req.TaskKey,
		TaskName:  item.TaskName,
		CronExpr:  req.CronExpr,
		Status:    normalizeStatus(req.Status),
		BuiltIn:   false,
		Remark:    req.Remark,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := global.DB.Create(&task).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	s.RefreshTask(task.ID)
	return nil
}

// UpdateTask 更新任务（cron/状态/备注；内置任务禁改 key）
func (s *SystemTaskService) UpdateTask(id uint, req *models.SystemTaskUpdateReq) error {
	var task models.SystemScheduledTask
	if err := global.DB.First(&task, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if req.TaskKey != "" && req.TaskKey != task.TaskKey {
		if task.BuiltIn {
			return res.NewAppError(res.ErrorCodeBusinessError, "内置任务不允许修改任务标识")
		}
		if _, ok := findRegistryItem(req.TaskKey); !ok {
			return res.NewAppError(res.ErrorCodeBusinessError, "任务未注册，禁止切换未知任务")
		}
	}
	if err := ValidateCronExpr(req.CronExpr); err != nil {
		return err
	}
	updates := map[string]interface{}{
		"cron_expr":  req.CronExpr,
		"status":     normalizeStatus(req.Status),
		"remark":     req.Remark,
		"updated_at": time.Now(),
	}
	if req.TaskKey != "" {
		updates["task_key"] = req.TaskKey
	}
	if err := global.DB.Model(&task).Updates(updates).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	s.RefreshTask(id)
	return nil
}

// DeleteTask 删除任务（内置拒绝）并摘除调度
func (s *SystemTaskService) DeleteTask(id uint) error {
	var task models.SystemScheduledTask
	if err := global.DB.First(&task, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if task.BuiltIn {
		return res.NewAppError(res.ErrorCodeBusinessError, "内置任务不允许删除")
	}
	if err := global.DB.Delete(&task).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	s.RefreshTask(id)
	return nil
}

func findRegistryItem(key string) (models.TaskRegistryItem, bool) {
	taskRegistryMu.RLock()
	defer taskRegistryMu.RUnlock()
	item, ok := taskRegistry[key]
	return item, ok
}

// ==================== 执行与日志 ====================

// RunTaskNow 手动触发（异步执行；同任务并发重入直接拒绝）
func (s *SystemTaskService) RunTaskNow(id uint) error {
	var task models.SystemScheduledTask
	if err := global.DB.First(&task, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	fn, ok := getTaskFunc(task.TaskKey)
	if !ok {
		return res.NewAppError(res.ErrorCodeBusinessError, "任务实现未注册")
	}
	if !s.startTask(task.ID, fn, 2) {
		return res.NewAppError(res.ErrorCodeBusinessError, "任务调度器正在停止，请稍后重试")
	}
	return nil
}

// execute 防重入执行 + 写运行日志 + 更新最近状态 + 裁剪日志上限。
// 返回 (是否实际执行, error)；同任务重入返回 (false, nil)
func (s *SystemTaskService) execute(ctx context.Context, taskID uint, fn TaskFunc, triggerType int) (bool, error) {
	taskLocksMu.Lock()
	mu, ok := taskLocks[taskID]
	if !ok {
		mu = &sync.Mutex{}
		taskLocks[taskID] = mu
	}
	taskLocksMu.Unlock()

	if !mu.TryLock() {
		global.Log.Warnf("任务[%d]正在运行中，跳过本次触发（防重入）", taskID)
		return false, nil
	}
	defer mu.Unlock()

	var task models.SystemScheduledTask
	if err := global.DB.First(&task, taskID).Error; err != nil {
		return false, err
	}

	startedAt := time.Now()
	runLog := models.SystemScheduledTaskLog{
		TaskKey:     task.TaskKey,
		TaskName:    task.TaskName,
		TriggerType: triggerType,
		Status:      3, // 运行中
		StartedAt:   startedAt,
		CreatedAt:   startedAt,
	}
	if err := global.DB.Create(&runLog).Error; err != nil {
		return false, err
	}

	// panic 恢复：任务实现异常不能让调度器崩溃
	msg, runErr := runTaskSafely(ctx, fn)
	finishedAt := time.Now()
	status := 1
	if runErr != nil {
		status = 2
		msg = runErr.Error()
	}

	_ = global.DB.Model(&runLog).Updates(map[string]interface{}{
		"status":      status,
		"message":     msg,
		"duration_ms": finishedAt.Sub(startedAt).Milliseconds(),
		"finished_at": finishedAt,
	}).Error

	_ = global.DB.Model(&task).Updates(map[string]interface{}{
		"last_run_at":  finishedAt,
		"last_status":  status,
		"last_message": msg,
	}).Error

	s.pruneTaskLogs(task.TaskKey)
	return true, runErr
}

func runTaskSafely(ctx context.Context, fn TaskFunc) (msg string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("任务 panic: %v", r)
		}
	}()
	return fn(ctx)
}

// pruneTaskLogs 每个任务仅保留最近 maxTaskLogRows 条日志
func (s *SystemTaskService) pruneTaskLogs(taskKey string) {
	var cutoffID uint
	if err := global.DB.Model(&models.SystemScheduledTaskLog{}).
		Where("task_key = ?", taskKey).
		Order("id DESC").Offset(maxTaskLogRows).Limit(1).
		Pluck("id", &cutoffID).Error; err != nil || cutoffID == 0 {
		return
	}
	_ = global.DB.Where("task_key = ? AND id <= ?", taskKey, cutoffID).
		Delete(&models.SystemScheduledTaskLog{}).Error
}

func (s *SystemTaskService) ListTaskLogs(page, pageSize int, taskKey string) ([]models.SystemScheduledTaskLog, int64, error) {
	var logs []models.SystemScheduledTaskLog
	var total int64
	query := global.DB.Model(&models.SystemScheduledTaskLog{})
	if taskKey != "" {
		query = query.Where("task_key = ?", taskKey)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return logs, total, nil
}

// ==================== 内置任务种子 ====================

var builtinTaskSeeds = []models.SystemScheduledTask{
	{
		TaskKey: TaskKeyTokenBlacklistCleanup, TaskName: "过期Token黑名单清理",
		CronExpr: "0 3 * * *", Status: constants.StatusEnabled, BuiltIn: true,
		Remark: "内置任务：每日清理超过保留期的黑名单记录（原硬编码 goroutine 迁移）",
	},
	{
		TaskKey: TaskKeySessionCleanup, TaskName: "过期登录会话清理",
		CronExpr: "10 3 * * *", Status: constants.StatusEnabled, BuiltIn: true,
		Remark: "内置任务：每日清理已过期登录会话（原硬编码 goroutine 迁移）",
	},
	{
		TaskKey: TaskKeyDBBackup, TaskName: "数据库定时备份",
		CronExpr: "0 2 * * *", Status: constants.StatusDisabled, BuiltIn: true,
		Remark: "内置任务：默认禁用避免意外占盘，需要时在页面启用",
	},
}

// EnsureBuiltinTasks 确保内置任务已挂载（幂等，-db 与启动兜底共用）
func EnsureBuiltinTasks(db *gorm.DB) error {
	now := models.LocalTime(time.Now())
	for _, seed := range builtinTaskSeeds {
		var count int64
		if err := db.Model(&models.SystemScheduledTask{}).Where("task_key = ?", seed.TaskKey).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		task := seed
		task.ID = 0
		task.CreatedAt = now
		task.UpdatedAt = now
		if err := db.Create(&task).Error; err != nil {
			return err
		}
		global.Log.Infof("内置定时任务 %s 已挂载（cron=%s, 启用=%v）", seed.TaskKey, seed.CronExpr, seed.Status == constants.StatusEnabled)
	}
	return nil
}
