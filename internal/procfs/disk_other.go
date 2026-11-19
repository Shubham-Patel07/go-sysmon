//go:build !linux

package procfs

import "errors"

// statfs is a stub for non-Linux systems so the package (and its tests)
// still compile on macOS and Windows. The real version is in disk_linux.go.
func statfs(path string) (fsStats, error) {
	return fsStats{}, errors.New("statfs: only implemented on Linux")
}
