//go:build !windows

package config

import (
	"os"
	"syscall"
)

// copyOwner gives path the owner recorded in info, so running setpass as root
// does not lock the service user out of its own config.
func copyOwner(path string, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return os.Chown(path, int(stat.Uid), int(stat.Gid))
}
