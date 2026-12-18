package testutil

import (
	"os"
	"syscall"
)

// On Linux, keep disk-heavy repository fixtures on tmpfs when available.
// They exercise real atomic writes (including fsync) but need no durability.
// Honor a non-default TMPDIR and don't use noexec mounts: some fixtures launch
// fake agents directly from the repository.
func repoTempBase() string {
	const (
		base       = "/dev/shm"
		tmpfsMagic = 0x01021994
		noexec     = 0x8 // ST_NOEXEC, from Linux statfs(2)
	)
	if os.TempDir() == "/tmp" {
		var fs syscall.Statfs_t
		if syscall.Statfs(base, &fs) == nil && fs.Type == tmpfsMagic && fs.Flags&noexec == 0 {
			return base
		}
	}
	return ""
}
