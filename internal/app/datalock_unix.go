//go:build unix

package app

import (
	"golang.org/x/sys/unix"
	"os"
	"syscall"
)

func tryFileLock(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) }
func unlockFile(f *os.File)        { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN) }

func preserveOwner(path string, info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return os.Chown(path, int(st.Uid), int(st.Gid))
}
