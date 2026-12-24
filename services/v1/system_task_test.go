package v1

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"
)

func setupTaskDB(t *testing.T) {
	t.Helper()
	setupUserDB(t) // sqlite + global.Log/DB
	if err := global.DB.AutoMigrate(&models.SystemScheduledTask{}, &models.SystemScheduledTaskLog{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
}

func TestValidateCronExpr(t *testing.T) {
	for _, ok := range []string{"0 3 * * *", "@daily", "@every 1s", "*/5 * * * *"} {
		if err := ValidateCronExpr(ok); err != nil {
			t.Errorf("合法CRON %q 被拒: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "61 * * * *", "0 3 * *", "0 0 3 * * *", "abc def"} {
		if err := ValidateCronExpr(bad); err == nil {
			t.Errorf("非法CRON %q 应被拒", bad)
		}
	}
}

func TestTaskCRUDAndBuiltinProtection(t *testing.T) {
	setupTaskDB(t)
	s := &SystemTaskService{}

	RegisterTask("test_noop", "测试空任务", func(ctx context.Context) (string, error) {
		return "ok", nil
	})

	// 注册表包含已注册任务
	found := false
	for _, item := range ListTaskRegistry() {
		if item.TaskKey == "test_noop" && item.TaskName == "测试空任务" {
			found = true
		}
	}
	if !found {
		t.Error("注册表未包含 test_noop")
	}

	// 未注册任务拒绝挂载（安全边界）
	assertAppErrCode(t, s.CreateTask(&models.SystemTaskCreateReq{
		TaskKey: "rm_rf", CronExpr: "0 3 * * *",
	}), res.ErrorCodeBusinessError)

	// 正常挂载 + 重复挂载拒绝
	if err := s.CreateTask(&models.SystemTaskCreateReq{
		TaskKey: "test_noop", CronExpr: "0 3 * * *", Status: 2,
	}); err != nil {
		t.Fatalf("挂载失败: %v", err)
	}
	assertAppErrCode(t, s.CreateTask(&models.SystemTaskCreateReq{
		TaskKey: "test_noop", CronExpr: "0 3 * * *",
	}), res.ErrorCodeBusinessError)

	// 非法 CRON 拒绝
	assertAppErrCode(t, s.CreateTask(&models.SystemTaskCreateReq{
		TaskKey: "test_noop", CronExpr: "bad", Status: 2,
	}), res.ErrorCodeParamInvalid)

	// 更新（不传 taskKey 时保留原 key）
	var task models.SystemScheduledTask
	global.DB.Where("task_key = ?", "test_noop").First(&task)
	if err := s.UpdateTask(task.ID, &models.SystemTaskUpdateReq{CronExpr: "@hourly", Status: 1}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	global.DB.First(&task, task.ID)
	if task.TaskKey != "test_noop" || task.CronExpr != "@hourly" {
		t.Errorf("更新后任务 = %+v", task)
	}

	// 内置任务：禁删、禁改 key
	builtin := models.SystemScheduledTask{TaskKey: "builtin_x", TaskName: "内置", CronExpr: "0 1 * * *", BuiltIn: true}
	global.DB.Create(&builtin)
	assertAppErrCode(t, s.DeleteTask(builtin.ID), res.ErrorCodeBusinessError)
	assertAppErrCode(t, s.UpdateTask(builtin.ID, &models.SystemTaskUpdateReq{
		TaskKey: "other_key", CronExpr: "0 1 * * *", Status: 2,
	}), res.ErrorCodeBusinessError)

	// 自定义任务可删
	if err := s.DeleteTask(task.ID); err != nil {
		t.Fatalf("删除自定义任务失败: %v", err)
	}
}

func TestTaskRunNowReentryAndLogs(t *testing.T) {
	setupTaskDB(t)
	s := &SystemTaskService{}

	var running atomic.Int32
	release := make(chan struct{})
	RegisterTask("test_block", "阻塞任务", func(ctx context.Context) (string, error) {
		running.Add(1)
		<-release
		return "done", nil
	})

	task := models.SystemScheduledTask{TaskKey: "test_block", TaskName: "阻塞任务", CronExpr: "0 3 * * *", Status: 1}
	global.DB.Create(&task)

	// 手动触发第一次：进入阻塞
	if err := s.RunTaskNow(task.ID); err != nil {
		t.Fatalf("手动触发失败: %v", err)
	}
	// 等待任务进入运行态
	for i := 0; i < 50 && running.Load() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	// 运行中再次触发：防重入，不并发执行
	fn, _ := getTaskFunc("test_block")
	executed, _ := s.execute(context.Background(), task.ID, fn, 2)
	if executed {
		t.Error("运行中重入应被跳过")
	}
	close(release)
	time.Sleep(50 * time.Millisecond)
	if running.Load() != 1 {
		t.Errorf("并发执行次数 = %d, 期望 1", running.Load())
	}

	// 等待异步日志落库（status=1）
	for i := 0; i < 50; i++ {
		var logs []models.SystemScheduledTaskLog
		global.DB.Where("task_key = ?", "test_block").Find(&logs)
		if len(logs) == 1 && logs[0].Status == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	var log models.SystemScheduledTaskLog
	if err := global.DB.Where("task_key = ?", "test_block").First(&log).Error; err != nil || log.Status != 1 {
		t.Errorf("执行日志异常: %+v err=%v", log, err)
	}
	global.DB.First(&task, task.ID)
	if task.LastStatus != 1 || task.LastRunAt == nil {
		t.Errorf("任务最近状态未更新: %+v", task)
	}
}

func TestTaskLogPruneLimit(t *testing.T) {
	setupTaskDB(t)
	s := &SystemTaskService{}

	// 直接插入上限+5 条日志，调用裁剪后应只剩 1000 条
	for i := 0; i < maxTaskLogRows+5; i++ {
		global.DB.Create(&models.SystemScheduledTaskLog{
			TaskKey: "test_prune", TriggerType: 1, Status: 1, StartedAt: time.Now(), CreatedAt: time.Now(),
		})
	}
	s.pruneTaskLogs("test_prune")
	var count int64
	global.DB.Model(&models.SystemScheduledTaskLog{}).Where("task_key = ?", "test_prune").Count(&count)
	if count != maxTaskLogRows {
		t.Errorf("裁剪后日志数 = %d, 期望 %d", count, maxTaskLogRows)
	}
}

func TestEnsureBuiltinTasksIdempotent(t *testing.T) {
	setupTaskDB(t)
	if err := EnsureBuiltinTasks(global.DB); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	if err := EnsureBuiltinTasks(global.DB); err != nil {
		t.Fatalf("重复种子失败: %v", err)
	}

	var tasks []models.SystemScheduledTask
	global.DB.Find(&tasks)
	if len(tasks) != 3 {
		t.Fatalf("内置任务数 = %d, 期望 3", len(tasks))
	}
	byKey := make(map[string]models.SystemScheduledTask)
	for _, task := range tasks {
		byKey[task.TaskKey] = task
	}
	// 两个清理任务默认启用（保持原 goroutine 行为），备份默认禁用（防意外占盘）
	if byKey[TaskKeyTokenBlacklistCleanup].Status != constants.StatusEnabled ||
		byKey[TaskKeySessionCleanup].Status != constants.StatusEnabled ||
		byKey[TaskKeyDBBackup].Status != constants.StatusDisabled {
		t.Errorf("内置任务默认状态不符: %+v", byKey)
	}
}

func TestReloadTasksReflectsDatabaseState(t *testing.T) {
	setupTaskDB(t)
	s := &SystemTaskService{}
	RegisterTask("test_reload", "恢复重载任务", func(ctx context.Context) (string, error) {
		return "ok", nil
	})
	task := models.SystemScheduledTask{
		TaskKey: "test_reload", TaskName: "恢复重载任务", CronExpr: "@hourly", Status: 1,
	}
	if err := global.DB.Create(&task).Error; err != nil {
		t.Fatalf("创建重载任务失败: %v", err)
	}
	t.Cleanup(func() {
		taskCronMu.Lock()
		if entryID, ok := taskEntries[task.ID]; ok {
			taskCron.Remove(entryID)
			delete(taskEntries, task.ID)
		}
		taskCronMu.Unlock()
	})

	if err := s.ReloadTasks(); err != nil {
		t.Fatalf("重载启用任务失败: %v", err)
	}
	if _, ok := taskEntries[task.ID]; !ok {
		t.Error("启用任务未进入调度表")
	}
	if err := global.DB.Model(&task).Update("status", 2).Error; err != nil {
		t.Fatalf("禁用任务失败: %v", err)
	}
	if err := s.ReloadTasks(); err != nil {
		t.Fatalf("重载禁用任务失败: %v", err)
	}
	if _, ok := taskEntries[task.ID]; ok {
		t.Error("禁用任务仍留在调度表")
	}
}

func TestStopSchedulerWaitsForRunningTask(t *testing.T) {
	setupTaskDB(t)
	s := &SystemTaskService{}
	t.Cleanup(resetTaskExecution)

	started := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	RegisterTask("test_stop_wait", "停机等待任务", func(ctx context.Context) (string, error) {
		close(started)
		<-release
		close(finished)
		return "done", nil
	})
	task := models.SystemScheduledTask{TaskKey: "test_stop_wait", TaskName: "停机等待任务", CronExpr: "@hourly", Status: 1}
	if err := global.DB.Create(&task).Error; err != nil {
		t.Fatalf("创建停机测试任务失败: %v", err)
	}
	if err := s.RunTaskNow(task.ID); err != nil {
		t.Fatalf("启动停机测试任务失败: %v", err)
	}
	<-started

	stopDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		stopDone <- s.StopScheduler(ctx)
	}()
	select {
	case err := <-stopDone:
		t.Fatalf("运行中任务尚未释放，停机不应提前返回: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := s.RunTaskNow(task.ID); err == nil {
		t.Error("停机期间不应接收新的手动任务")
	}

	close(release)
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("任务正常结束后停机应成功: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("任务结束后停机仍未返回")
	}
	<-finished
}

func TestStopSchedulerCancellationAndTimeout(t *testing.T) {
	setupTaskDB(t)
	s := &SystemTaskService{}
	t.Cleanup(resetTaskExecution)

	started := make(chan struct{})
	cancelled := make(chan struct{})
	release := make(chan struct{})
	RegisterTask("test_stop_timeout", "停机超时任务", func(ctx context.Context) (string, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		<-release
		return "cancelled", nil
	})
	task := models.SystemScheduledTask{TaskKey: "test_stop_timeout", TaskName: "停机超时任务", CronExpr: "@hourly", Status: 1}
	if err := global.DB.Create(&task).Error; err != nil {
		t.Fatalf("创建超时测试任务失败: %v", err)
	}
	if err := s.RunTaskNow(task.ID); err != nil {
		t.Fatalf("启动超时测试任务失败: %v", err)
	}
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := s.StopScheduler(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("未退出的任务应在 deadline 返回超时: %v", err)
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Error("停机未向任务发送取消信号")
	}
	close(release)

	waitDone := make(chan struct{})
	go func() {
		taskWG.Wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("释放后任务仍未退出")
	}
}
