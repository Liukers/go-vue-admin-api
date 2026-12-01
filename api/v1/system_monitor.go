package v1

import (
	"os"
	"runtime"
	"strings"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models/res"

	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// SystemMonitorApi 服务监控接口
type SystemMonitorApi struct{}

// processStartTime 进程启动时间（包加载即记录，用于计算进程运行时长）
var processStartTime = time.Now()

// GoRuntimeInfo Go 运行时信息（runtime.ReadMemStats，零依赖）
type GoRuntimeInfo struct {
	HeapAllocMB  uint64 `json:"heapAllocMB"`  // 堆已分配 MB
	HeapSysMB    uint64 `json:"heapSysMB"`    // 堆向操作系统申请的总量 MB
	NumGC        uint32 `json:"numGC"`        // GC 累计次数
	PauseTotalMs uint64 `json:"pauseTotalMs"` // GC 累计暂停毫秒
	MaxProcs     int    `json:"maxProcs"`     // GOMAXPROCS
}

// DBPoolInfo 数据库连接池状态（sql.DB.Stats()，零依赖）
type DBPoolInfo struct {
	OpenConnections int   `json:"openConnections"` // 当前打开的连接数
	InUse           int   `json:"inUse"`           // 使用中的连接数
	Idle            int   `json:"idle"`            // 空闲连接数
	WaitCount       int64 `json:"waitCount"`       // 累计等待连接的请求数
	MaxOpen         int   `json:"maxOpen"`         // 最大打开连接数上限（0=无限制）
}

// DiskInfo 单个挂载点的磁盘信息
type DiskInfo struct {
	Device      string  `json:"device"`      // 设备名
	MountPoint  string  `json:"mountPoint"`  // 挂载点
	FsType      string  `json:"fsType"`      // 文件系统类型
	TotalMB     uint64  `json:"totalMB"`     // 总量 MB
	UsedMB      uint64  `json:"usedMB"`      // 已用 MB
	UsedPercent float64 `json:"usedPercent"` // 占用 %
}

// ProcessInfo 当前进程信息（gopsutil process）
type ProcessInfo struct {
	PID     int    `json:"pid"`     // 进程号
	Threads int    `json:"threads"` // 线程数（runtime 不暴露线程数，由进程信息提供）
	RSSMB   uint64 `json:"rssMB"`   // 常驻内存 MB
	OpenFDs int    `json:"openFDs"` // 打开文件数（仅 Linux，其他平台/失败为 0）
}

// ServerMonitorInfo 服务器监控信息（采集失败的单项降级为 0/空数组，接口不 500）
type ServerMonitorInfo struct {
	CPUPercent    float64 `json:"cpuPercent"`    // CPU 总占用 %
	CPUCores      int     `json:"cpuCores"`      // CPU 逻辑核数
	MemTotal      uint64  `json:"memTotal"`      // 内存总量 MB
	MemUsed       uint64  `json:"memUsed"`       // 内存已用 MB
	MemPercent    float64 `json:"memPercent"`    // 内存占用 %
	DiskTotal     uint64  `json:"diskTotal"`     // 系统盘总量 MB（单盘字段保留兼容，多盘见 disks）
	DiskUsed      uint64  `json:"diskUsed"`      // 系统盘已用 MB
	DiskPercent   float64 `json:"diskPercent"`   // 系统盘占用 %
	Goroutines    int     `json:"goroutines"`    // 当前 goroutine 数
	GoVersion     string  `json:"goVersion"`     // Go 运行时版本
	Os            string  `json:"os"`            // 操作系统
	HostName      string  `json:"hostName"`      // 主机名
	UptimeSeconds int64   `json:"uptimeSeconds"` // 进程运行时长（秒）
	BootTime      int64   `json:"bootTime"`      // 进程启动时间（Unix 秒）

	Load1  float64 `json:"load1"`  // 1 分钟负载均值（Windows 不支持恒为 0）
	Load5  float64 `json:"load5"`  // 5 分钟负载均值
	Load15 float64 `json:"load15"` // 15 分钟负载均值

	NetBytesSentMB uint64 `json:"netBytesSentMB"` // 网络累计发送 MB（开机至今，非速率）
	NetBytesRecvMB uint64 `json:"netBytesRecvMB"` // 网络累计接收 MB（开机至今，非速率）

	GoRuntime GoRuntimeInfo `json:"goRuntime"` // Go 运行时
	DBPool    DBPoolInfo    `json:"dbPool"`    // 数据库连接池
	Process   ProcessInfo   `json:"process"`   // 当前进程
	Disks     []DiskInfo    `json:"disks"`     // 多挂载点磁盘列表（可为空数组，不为 null）
}

// GetServerMonitor
// @Tags 系统管理-服务监控
// @Summary 获取服务器监控信息
// @Description CPU/内存/磁盘(单盘+多挂载点)/负载/网络IO/Go运行时/DB连接池/进程信息；单项采集失败降级为 0，接口不 500
// @Produce json
// @Security BearerAuth
// @Success 200 {object} res.Response{data=ServerMonitorInfo} "成功"
// @Failure 401 {object} res.Response "未登录或token过期"
// @Router /api/v1/system/monitor/server [get]
func (a *SystemMonitorApi) GetServerMonitor(c *gin.Context) {
	info := ServerMonitorInfo{
		Goroutines:    runtime.NumGoroutine(),
		GoVersion:     runtime.Version(),
		UptimeSeconds: int64(time.Since(processStartTime).Seconds()),
		BootTime:      processStartTime.Unix(),
		Disks:         make([]DiskInfo, 0), // 初始化为空切片，避免 JSON 输出 null
	}

	// 以下每项采集独立降级：监控接口的价值在于"总能打开"，
	// 单项失败（容器权限/平台差异）返回 0 而不是整个 500
	if percents, err := cpu.Percent(0, false); err == nil && len(percents) > 0 {
		info.CPUPercent = percents[0]
	}
	if cores, err := cpu.Counts(true); err == nil {
		info.CPUCores = cores
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		info.MemTotal = vm.Total / (1 << 20)
		info.MemUsed = vm.Used / (1 << 20)
		info.MemPercent = vm.UsedPercent
	}
	// 系统盘：Unix 取 "/"，Windows 取 "C:\\"（gopsutil 在 Windows 上 "/" 不可用）
	diskPath := "/"
	if runtime.GOOS == "windows" {
		diskPath = `C:\`
	}
	if usage, err := disk.Usage(diskPath); err == nil {
		info.DiskTotal = usage.Total / (1 << 20)
		info.DiskUsed = usage.Used / (1 << 20)
		info.DiskPercent = usage.UsedPercent
	}
	if hostInfo, err := host.Info(); err == nil {
		info.Os = hostInfo.OS
		info.HostName = hostInfo.Hostname
	}

	// 负载均值：Windows 不支持（load.Avg 返回错误），保持 0
	if avg, err := load.Avg(); err == nil {
		info.Load1 = avg.Load1
		info.Load5 = avg.Load5
		info.Load15 = avg.Load15
	}

	// 网络 IO：false = 全部网卡汇总；语义是开机至今的累计字节数（非速率）
	if counters, err := net.IOCounters(false); err == nil && len(counters) > 0 {
		info.NetBytesSentMB = counters[0].BytesSent / (1 << 20)
		info.NetBytesRecvMB = counters[0].BytesRecv / (1 << 20)
	}

	// Go 运行时（runtime.ReadMemStats 零依赖）
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	info.GoRuntime = GoRuntimeInfo{
		HeapAllocMB:  ms.HeapAlloc / (1 << 20),
		HeapSysMB:    ms.HeapSys / (1 << 20),
		NumGC:        ms.NumGC,
		PauseTotalMs: ms.PauseTotalNs / uint64(time.Millisecond),
		MaxProcs:     runtime.GOMAXPROCS(0),
	}

	// 数据库连接池（global.DB 未就绪时保持零值，如测试场景）
	if global.DB != nil {
		if sqlDB, err := global.DB.DB(); err == nil {
			stats := sqlDB.Stats()
			info.DBPool = DBPoolInfo{
				OpenConnections: stats.OpenConnections,
				InUse:           stats.InUse,
				Idle:            stats.Idle,
				WaitCount:       stats.WaitCount,
				MaxOpen:         stats.MaxOpenConnections,
			}
		}
	}

	// 当前进程信息
	proc := ProcessInfo{PID: os.Getpid()}
	if p, err := process.NewProcess(int32(os.Getpid())); err == nil {
		if threads, err := p.NumThreads(); err == nil {
			proc.Threads = int(threads)
		}
		if memInfo, err := p.MemoryInfo(); err == nil {
			proc.RSSMB = memInfo.RSS / (1 << 20)
		}
		// NumFDs 仅 Linux 支持，其他平台/失败保持 0
		if fds, err := p.NumFDs(); err == nil {
			proc.OpenFDs = int(fds)
		}
	}
	info.Process = proc

	// 多挂载点磁盘：Partitions(false) 已排除伪文件系统（proc/sysfs 等），
	// 再排除 snap/loop 等只读镜像设备（fstype 排除列表），逐挂载点取用量
	info.Disks = collectDisks()

	res.Success(c, info)
}

// 伪文件系统/镜像设备排除列表：这些挂载点不是真实磁盘，
// 展示出来只会干扰容量判断（snap 包挂载、loop 设备、squashfs 只读镜像）；
// overlay 不在列（容器根文件系统，是真实容量）
var pseudoFsTypes = map[string]bool{
	"squashfs": true,
	"tmpfs":    true,
	"devtmpfs": true,
	"proc":     true,
	"sysfs":    true,
	"devpts":   true,
	"cgroup":   true,
	"cgroup2":  true,
}

// collectDisks 采集全部真实挂载点的磁盘用量（失败返回空切片）
func collectDisks() []DiskInfo {
	disks := make([]DiskInfo, 0)
	partitions, err := disk.Partitions(false)
	if err != nil {
		return disks
	}
	for _, part := range partitions {
		if pseudoFsTypes[part.Fstype] {
			continue
		}
		// loop 设备（/dev/loopN）是 snap/镜像挂载，跳过
		if strings.Contains(part.Device, "/loop") {
			continue
		}
		usage, err := disk.Usage(part.Mountpoint)
		if err != nil {
			continue // 单个挂载点失败不影响其他
		}
		disks = append(disks, DiskInfo{
			Device:      part.Device,
			MountPoint:  part.Mountpoint,
			FsType:      part.Fstype,
			TotalMB:     usage.Total / (1 << 20),
			UsedMB:      usage.Used / (1 << 20),
			UsedPercent: usage.UsedPercent,
		})
	}
	return disks
}
