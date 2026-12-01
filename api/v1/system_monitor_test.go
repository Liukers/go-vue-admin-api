package v1

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestGetServerMonitor 监控接口返回结构完整性：
// 字段齐全、数值非负、goroutines>0；采集失败单项降级为 0 也算合法（不断言具体值）
func TestGetServerMonitor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/system/monitor/server", nil)

	a := &SystemMonitorApi{}
	a.GetServerMonitor(c)

	var resp struct {
		Code int               `json:"code"`
		Data ServerMonitorInfo `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应解析失败: %v (%s)", err, w.Body.String())
	}
	if resp.Code != 200 {
		t.Fatalf("code = %d, 期望 200", resp.Code)
	}

	d := resp.Data
	if d.Goroutines <= 0 {
		t.Errorf("goroutines = %d, 期望 >0", d.Goroutines)
	}
	if d.GoVersion == "" {
		t.Error("goVersion 不应为空")
	}
	if d.CPUCores < 0 || d.CPUPercent < 0 || d.MemTotal < 0 || d.MemUsed < 0 ||
		d.MemPercent < 0 || d.DiskTotal < 0 || d.DiskUsed < 0 || d.DiskPercent < 0 ||
		d.UptimeSeconds < 0 || d.BootTime <= 0 {
		t.Errorf("数值字段不应为负/零值异常: %+v", d)
	}
	if d.MemUsed > d.MemTotal && d.MemTotal > 0 {
		t.Errorf("memUsed(%d) 不应大于 memTotal(%d)", d.MemUsed, d.MemTotal)
	}

	// Go 运行时组：字段存在且非负；MaxProcs ≥ 1
	if d.GoRuntime.MaxProcs < 1 {
		t.Errorf("goRuntime.maxProcs = %d, 期望 ≥1", d.GoRuntime.MaxProcs)
	}

	// 数据库连接池组：测试场景 global.DB 为 nil 时降级为零值，但不得为负
	if d.DBPool.OpenConnections < 0 || d.DBPool.InUse < 0 || d.DBPool.Idle < 0 ||
		d.DBPool.WaitCount < 0 || d.DBPool.MaxOpen < 0 {
		t.Errorf("dbPool 字段不应为负: %+v", d.DBPool)
	}

	// 进程组：pid 必须为正
	if d.Process.PID <= 0 {
		t.Errorf("process.pid = %d, 期望 >0", d.Process.PID)
	}

	// 负载/网络：非负
	if d.Load1 < 0 || d.Load5 < 0 || d.Load15 < 0 {
		t.Error("load 字段不应为负")
	}

	// disks：必须是数组（可为空），JSON 不得为 null
	if d.Disks == nil {
		t.Error("disks 不应为 nil（JSON 会输出 null）")
	}
	for _, disk := range d.Disks {
		if disk.MountPoint == "" {
			t.Errorf("磁盘挂载点不应为空: %+v", disk)
		}
	}
}

// TestGetServerMonitorDisksNotNull 直接断言 JSON 中 disks 字段非 null
func TestGetServerMonitorDisksNotNull(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/system/monitor/server", nil)

	a := &SystemMonitorApi{}
	a.GetServerMonitor(c)

	var raw map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("响应解析失败: %v", err)
	}
	data, ok := raw["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("data 结构异常: %v", raw)
	}
	if _, exists := data["disks"]; !exists {
		t.Error("disks 字段缺失")
	}
	if data["disks"] == nil {
		t.Error("disks 为 JSON null，应为空数组")
	}
	if _, exists := data["goRuntime"]; !exists {
		t.Error("goRuntime 字段缺失")
	}
	if _, exists := data["dbPool"]; !exists {
		t.Error("dbPool 字段缺失")
	}
	if _, exists := data["process"]; !exists {
		t.Error("process 字段缺失")
	}
}
