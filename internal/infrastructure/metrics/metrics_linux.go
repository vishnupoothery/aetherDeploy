//go:build linux

package metrics

import "syscall"

// diskUsage reports filesystem numbers using statfs on Linux.
func diskUsage(path string) *syscall.Statfs {
	var st syscall.Statfs
	if err := syscall.Statfs(path, &st); err != nil {
		return nil
	}
	return &st
}

// readDisk returns (total, used) bytes for a path.
func readDisk(path string) (total, used uint64, ok bool) {
	fs := diskUsage(path)
	if fs == nil {
		return 0, 0, false
	}
	return uint64(fs.Blocks) * uint64(fs.Bsize), (uint64(fs.Blocks) - uint64(fs.Bavail)) * uint64(fs.Bsize), true
}
	return &st
}