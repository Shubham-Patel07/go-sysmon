//go:build linux

package procfs

import "syscall"

// statfs asks the kernel for filesystem statistics using the statfs(2)
// system call — the same call `df` uses.
func statfs(path string) (fsStats, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return fsStats{}, err
	}
	// Frsize is the "fragment size", the unit Blocks is counted in. Some
	// filesystems leave it at 0, in which case Bsize is the right unit.
	blockSize := uint64(s.Frsize)
	if blockSize == 0 {
		blockSize = uint64(s.Bsize)
	}
	return fsStats{
		BlockSize:   blockSize,
		Blocks:      s.Blocks,
		BlocksFree:  s.Bfree,
		BlocksAvail: s.Bavail,
		Files:       s.Files,
		FilesFree:   s.Ffree,
	}, nil
}
