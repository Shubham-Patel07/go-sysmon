package procfs

import "testing"

func TestMounts(t *testing.T) {
	mounts, err := testFS(t).Mounts()
	if err != nil {
		t.Fatalf("Mounts: %v", err)
	}
	if len(mounts) != 6 {
		t.Fatalf("got %d mounts, want 6", len(mounts))
	}
	if mounts[0] != (Mount{Device: "/dev/sda1", MountPoint: "/", FSType: "ext4"}) {
		t.Errorf("mounts[0] = %+v", mounts[0])
	}
	if got := mounts[4].MountPoint; got != "/mnt/my drive" {
		t.Errorf("escaped mount point = %q, want %q", got, "/mnt/my drive")
	}

	var real []string
	for _, m := range mounts {
		if !m.IsPseudo() {
			real = append(real, m.MountPoint)
		}
	}
	if len(real) != 2 {
		t.Errorf("non-pseudo mounts = %v, want / and /mnt/my drive", real)
	}
}

func TestUnescapeOctal(t *testing.T) {
	tests := map[string]string{
		`plain`:         "plain",
		`a\040b`:        "a b",
		`tab\011here`:   "tab\there",
		`back\134slash`: `back\slash`,
		`trailing\04`:   `trailing\04`, // too short to be an escape: left alone
		`bad\999`:       `bad\999`,     // 9 is not an octal digit
	}
	for in, want := range tests {
		if got := unescapeOctal(in); got != want {
			t.Errorf("unescapeOctal(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestComputeDiskUsage(t *testing.T) {
	m := Mount{Device: "/dev/sda1", MountPoint: "/", FSType: "ext4"}
	// 1000 blocks of 4 KiB: 600 used, 400 free of which 300 available to users
	// (100 reserved for root).
	d := computeDiskUsage(m, fsStats{
		BlockSize: 4096, Blocks: 1000, BlocksFree: 400, BlocksAvail: 300,
		Files: 100, FilesFree: 40,
	})
	if d.TotalBytes != 1000*4096 || d.UsedBytes != 600*4096 || d.AvailableBytes != 300*4096 {
		t.Errorf("bytes = %+v", d)
	}
	// df-style: 600 / (600 + 300) = 66.67 %
	if !approx(d.UsedPercent, 66.666) {
		t.Errorf("UsedPercent = %.2f, want 66.67", d.UsedPercent)
	}
	if d.InodesUsed != 60 {
		t.Errorf("InodesUsed = %d, want 60", d.InodesUsed)
	}
	if d.MountPoint != "/" {
		t.Error("Mount should be embedded in DiskUsage")
	}
}
