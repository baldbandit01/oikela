package setup

import (
	"os"
	"syscall"
)

func ProtectFolder(dir string) error { return os.Chmod(dir, 0700) }
func PrivateFolder(dir string) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid())
}

func replaceFile(source, destination string) error { return os.Rename(source, destination) }
