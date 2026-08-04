// Package metrics reads host resource usage. On Linux it parses /proc;
// on other platforms (e.g. macOS dev machines) it falls back to running
// simple commands, degrading gracefully when unavailable.
package metrics

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Snapshot is a point-in-time reading of host resources.
type Snapshot struct {
	CPUPercent   float64 `json:"cpu_percent"`
	MemTotal     uint64  `json:"mem_total"`  // bytes
	MemUsed      uint64  `json:"mem_used"`   // bytes
	MemPercent   float64 `json:"mem_percent"`
	DiskTotal    uint64  `json:"disk_total"` // bytes
	DiskUsed     uint64  `json:"disk_used"`  // bytes
	DiskPercent  float64 `json:"disk_percent"`
	UptimeSecs   uint64  `json:"uptime_secs"`
	OS           string  `json:"os"`
	Arch         string  `json:"arch"`
	Load1        float64 `json:"load1,omitempty"`
	Load5        float64 `json:"load5,omitempty"`
	Load15       float64 `json:"load15,omitempty"`
}

// Read collects a snapshot of the current host.
func Read() Snapshot {
	s := Snapshot{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if runtime.GOOS == "linux" {
		readLinux(&s)
	} else {
		readFallback(&s)
	}
	return s
}

func readLinux(s *Snapshot) {
	if cpu, err := readCPU(); err == nil {
		s.CPUPercent = cpu
	}
	if total, used, ok := readMem(); ok {
		s.MemTotal = total
		s.MemUsed = used
		s.MemPercent = pct(used, total)
	}
	if total, used, ok := readDisk("/"); ok {
		s.DiskTotal = total
		s.DiskUsed = used
		s.DiskPercent = pct(used, total)
	}
	if uptime, ok := readUptime(); ok {
		s.UptimeSecs = uptime
	}
	if load, ok := readLoad(); ok {
		s.Load1, s.Load5, s.Load15 = load[0], load[1], load[2]
	}
}

// readCPU computes CPU usage over a 300ms sample window.
func readCPU() (float64, error) {
	prevIdle, prevTotal, err := cpuTimes()
	if err != nil {
		return 0, err
	}
	time.Sleep(300 * time.Millisecond)
	idle, total, err := cpuTimes()
	if err != nil {
		return 0, err
	}
	idleDelta := idle - prevIdle
	totalDelta := total - prevTotal
	if totalDelta == 0 {
		return 0, nil
	}
	return 100 * (1 - float64(idleDelta)/float64(totalDelta)), nil
}

func cpuTimes() (idle, total uint64, err error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		var vals [8]uint64
		for i := 1; i < len(fields) && i <= 8; i++ {
			v, _ := strconv.ParseUint(fields[i], 10, 64)
			vals[i-1] = v
		}
		idle = vals[3] + vals[4] // idle + iowait
		for _, v := range vals {
			total += v
		}
		return idle, total, nil
	}
	return 0, 0, os.ErrNotExist
}

func readMem() (total, used uint64, ok bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	var memTotal, memAvail uint64
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			memTotal = v * 1024
		case "MemAvailable:":
			memAvail = v * 1024
		}
	}
	if memTotal == 0 {
		return 0, 0, false
	}
	return memTotal, memTotal - memAvail, true
}

// readDisk is implemented per platform (see metrics_linux.go /
// metrics_darwin.go).

func readUptime() (uint64, bool) {	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, false
	}
	return uint64(v), true
}

func readLoad() ([3]float64, bool) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return [3]float64{}, false
	}
	fields := strings.Fields(string(b))
	var out [3]float64
	for i := 0; i < 3 && i < len(fields); i++ {
		out[i], _ = strconv.ParseFloat(fields[i], 64)
	}
	return out, true
}

// readFallback approximates metrics on non-Linux hosts.
func readFallback(s *Snapshot) {
	if total, used, ok := diskUsageFallback("."); ok {
		s.DiskTotal = total
		s.DiskUsed = used
		s.DiskPercent = pct(used, total)
	}
	// Memory via sysctl on darwin: report total only (free page counts are
	// not a reliable proxy for available memory on macOS).
	if runtime.GOOS == "darwin" {
		if hw := sysctlUint("hw.memsize"); hw > 0 {
			s.MemTotal = hw
		}
	}
}

func pct(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}