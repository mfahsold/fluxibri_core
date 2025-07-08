package workerutil

import "testing"

func TestCollectHardwareInfo(t *testing.T) {
	info := CollectHardwareInfo()
	if info.Cores <= 0 || info.MemoryGb < 0 {
		t.Fatalf("invalid info %+v", info)
	}
}
