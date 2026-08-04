//go:build darwin

package metrics

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// diskUsageFallback uses statfs on non-Linux systems.
func diskUsageFallback(path string) (total, used uint64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, false
	}
	total = uint64(st.Blocks) * uint64(st.Bsize)
	free := uint64(st.Bavail) * uint64(st.Bsize)
	return total, total - free, true
}

func readDisk(path string) (total, used uint64, ok bool) {
	return diskUsageFallback(path)
}

// darwinMem returns (hardware total, free) in bytes via sysctl.
func darwinMem() (hw, free uint64) {
	hw = sysctlUint("hw.memsize")
	free = sysctlUint("vm.page_free_count") * 4096
	return hw, free
}

func sysctlUint(name string) uint64 {
	out, err := exec.Command("sysctl", "-n", name).Output()
	if err != nil {
		return 0
	}
	v, _ := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	return v
}