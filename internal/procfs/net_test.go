package procfs

import (
	"testing"
	"time"
)

func TestNetDevs(t *testing.T) {
	devs, err := testFS(t).NetDevs()
	if err != nil {
		t.Fatalf("NetDevs: %v", err)
	}
	if len(devs) != 3 {
		t.Fatalf("got %d interfaces, want 3", len(devs))
	}

	eth0 := devs[1]
	want := NetDev{
		Name: "eth0", RxBytes: 9876543, RxPackets: 12345, RxErrors: 1, RxDropped: 3,
		TxBytes: 1234567, TxPackets: 6789, TxErrors: 2, TxDropped: 4,
	}
	if eth0 != want {
		t.Errorf("eth0 =\n %+v\nwant\n %+v", eth0, want)
	}

	// "wlan0:123456789" has no space after the colon.
	if devs[2].Name != "wlan0" || devs[2].RxBytes != 123456789 {
		t.Errorf("wlan0 = %+v", devs[2])
	}
}

func TestParseNetDevShortLine(t *testing.T) {
	if _, err := parseNetDev([]byte("eth0: 1 2 3\n")); err == nil {
		t.Error("expected an error for a line with too few columns")
	}
}

func TestNetRates(t *testing.T) {
	prev := []NetDev{
		{Name: "eth0", RxBytes: 1000, TxBytes: 500},
		{Name: "eth1", RxBytes: 9000, TxBytes: 9000},
	}
	cur := []NetDev{
		{Name: "eth0", RxBytes: 3000, TxBytes: 1500}, // +2000 / +1000 in 2s
		{Name: "eth1", RxBytes: 10, TxBytes: 10},     // counters reset
		{Name: "tun0", RxBytes: 77},                  // new interface
	}
	rates := NetRates(prev, cur, 2*time.Second)
	if len(rates) != 3 {
		t.Fatalf("got %d rates, want 3", len(rates))
	}
	if !approx(rates[0].RxBytesPerSec, 1000) || !approx(rates[0].TxBytesPerSec, 500) {
		t.Errorf("eth0 rates = %+v", rates[0])
	}
	if rates[1].RxBytesPerSec != 0 || rates[2].RxBytesPerSec != 0 {
		t.Errorf("reset/new interfaces should have 0 rate: %+v %+v", rates[1], rates[2])
	}
	if rates[0].Name != "eth0" {
		t.Error("NetDev should be embedded in NetRate")
	}
}
