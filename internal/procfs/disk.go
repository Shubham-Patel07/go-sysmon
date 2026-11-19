package procfs

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Mount is one line of /proc/mounts.
type Mount struct {
	Device     string `json:"device"`
	MountPoint string `json:"mount_point"`
	FSType     string `json:"fs_type"`
}

// pseudoFS lists filesystem types that are not real storage (kernel
// interfaces, RAM-backed filesystems, read-only snap images, ...). They are
// hidden from the disk report, just like `df -x tmpfs ...` would do.
var pseudoFS = map[string]bool{
	"autofs": true, "binfmt_misc": true, "bpf": true, "cgroup": true, "cgroup2": true,
	"configfs": true, "debugfs": true, "devpts": true, "devtmpfs": true, "efivarfs": true,
	"fusectl": true, "hugetlbfs": true, "mqueue": true, "nsfs": true, "proc": true,
	"pstore": true, "ramfs": true, "rpc_pipefs": true, "securityfs": true, "selinuxfs": true,
	"squashfs": true, "sysfs": true, "tmpfs": true, "tracefs": true,
}

// IsPseudo reports whether the mount is a virtual filesystem rather than storage.
func (m Mount) IsPseudo() bool {
	return pseudoFS[m.FSType]
}

// Mounts parses /proc/mounts, e.g.
//
//	/dev/sda1 / ext4 rw,relatime 0 0
//	/dev/sdb1 /mnt/my\040drive ext4 rw 0 0
func (fs FS) Mounts() ([]Mount, error) {
	data, err := fs.readFile("mounts")
	if err != nil {
		return nil, fmt.Errorf("read mounts: %w", err)
	}
	var mounts []Mount
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		mounts = append(mounts, Mount{
			Device:     unescapeOctal(fields[0]),
			MountPoint: unescapeOctal(fields[1]),
			FSType:     fields[2],
		})
	}
	return mounts, scanner.Err()
}

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// unescapeOctal decodes the kernel's escaping of special characters in
// /proc/mounts: a space becomes \040, a tab \011, a backslash \134.
func unescapeOctal(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		// A valid escape is a backslash followed by exactly 3 octal digits.
		if s[i] == '\\' && i+4 <= len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// DiskUsage is the space usage of one mounted filesystem.
type DiskUsage struct {
	Mount
	TotalBytes     uint64  `json:"total_bytes"`
	UsedBytes      uint64  `json:"used_bytes"`
	AvailableBytes uint64  `json:"available_bytes"`
	UsedPercent    float64 `json:"used_percent"`
	InodesTotal    uint64  `json:"inodes_total"`
	InodesUsed     uint64  `json:"inodes_used"`
}

// fsStats is the subset of statfs(2) results we need. It is filled in by the
// platform-specific statfs function (disk_linux.go / disk_other.go).
type fsStats struct {
	BlockSize   uint64 // bytes per block
	Blocks      uint64 // total blocks
	BlocksFree  uint64 // free blocks (including ones reserved for root)
	BlocksAvail uint64 // free blocks available to normal users
	Files       uint64 // total inodes
	FilesFree   uint64 // free inodes
}

// computeDiskUsage turns raw statfs numbers into a DiskUsage. Like `df`, the
// percentage is used / (used + available), so blocks reserved for root count
// as "not available" rather than "free".
func computeDiskUsage(m Mount, s fsStats) DiskUsage {
	used := (s.Blocks - s.BlocksFree) * s.BlockSize
	avail := s.BlocksAvail * s.BlockSize
	d := DiskUsage{
		Mount:          m,
		TotalBytes:     s.Blocks * s.BlockSize,
		UsedBytes:      used,
		AvailableBytes: avail,
		UsedPercent:    percent(float64(used), float64(used+avail)),
		InodesTotal:    s.Files,
	}
	if s.FilesFree <= s.Files {
		d.InodesUsed = s.Files - s.FilesFree
	}
	return d
}

// DiskUsage returns usage for every real (non-pseudo) filesystem.
//
// When one device is mounted in several places (bind mounts) only the
// shortest mount point is reported, so each disk appears once. Mounts that cannot be queried (permission denied, stale network
// share, non-Linux OS) are skipped instead of failing the whole report.
func (fs FS) DiskUsage() ([]DiskUsage, error) {
	mounts, err := fs.Mounts()
	if err != nil {
		return nil, err
	}

	byDevice := make(map[string]int) // device -> index in result
	var result []DiskUsage
	for _, m := range mounts {
		if m.IsPseudo() || !isDir(m.MountPoint) {
			// Containers bind-mount single FILES (/etc/hosts, /etc/resolv.conf);
			// those are not disks in any useful sense.
			continue
		}
		stats, err := statfs(m.MountPoint)
		if err != nil || stats.Blocks == 0 {
			continue
		}
		usage := computeDiskUsage(m, stats)

		if i, seen := byDevice[m.Device]; seen {
			if len(m.MountPoint) < len(result[i].MountPoint) {
				result[i] = usage
			}
			continue
		}
		byDevice[m.Device] = len(result)
		result = append(result, usage)
	}
	return result, nil
}
