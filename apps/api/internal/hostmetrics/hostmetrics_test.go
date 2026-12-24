package hostmetrics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fakeProc(t *testing.T) string {
	dir := t.TempDir()
	write(t, dir, "meminfo", "MemTotal:        4000000 kB\nMemFree:          100000 kB\nMemAvailable:    3000000 kB\n")
	write(t, dir, "loadavg", "0.52 0.40 0.31 1/250 12345\n")
	write(t, dir, "uptime", "86400.50 80000.00\n")
	write(t, dir, "stat", "cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 100 0 100 700 100 0 0 0 0 0\nintr 1\n")
	return dir
}

func TestHostReadsMemoryLoadAndCPU(t *testing.T) {
	proc := fakeProc(t)
	r := Read(context.Background(), Sources{Proc: proc, Disk: t.TempDir()})
	h := r.Host
	if h == nil || h.MemoryTotal != 4000000*1024 || h.MemoryUsed != 1000000*1024 || h.Load != [3]float64{0.52, 0.40, 0.31} ||
		h.CPUs != 1 || h.UptimeSeconds != 86400.5 || h.DiskTotal == 0 || h.DiskUsed > h.DiskTotal {
		t.Fatalf("%+v", h)
	}
	// The file did not change between samples, so nothing was busy.
	if h.CPUPercent != 0 || r.Containers != nil || r.SampledAt != nil {
		t.Fatalf("%+v %+v", h, r)
	}
}

func TestBusyPercentCountsIdleAndIOWaitAsIdle(t *testing.T) {
	before, _, err := cpuTimes(filepath.Join(fakeProc(t), "stat"))
	if err != nil || before != [2]uint64{200, 1000} {
		t.Fatal(before, err)
	}
	if got := busyPercent(before, [2]uint64{300, 1200}); got != 50 {
		t.Fatal(got)
	}
	if got := busyPercent(before, before); got != 0 {
		t.Fatal(got)
	}
}

func TestCPUTimesIgnoreGuestColumnsCountedInUser(t *testing.T) {
	proc := fakeProc(t)
	// 50 user jiffies were guest time, also reported in the guest column.
	write(t, proc, "stat", "cpu  50 0 0 50 0 0 0 0 50 0\ncpu0 50 0 0 50 0 0 0 0 50 0\n")
	got, _, err := cpuTimes(filepath.Join(proc, "stat"))
	if err != nil || got != [2]uint64{50, 100} || busyPercent([2]uint64{}, got) != 50 {
		t.Fatal(got, err)
	}
}

func TestBrokenProcLeavesHostEmpty(t *testing.T) {
	proc := fakeProc(t)
	write(t, proc, "meminfo", "MemTotal: 10 kB\nMemAvailable: 20 kB\n")
	if r := Read(context.Background(), Sources{Proc: proc}); r.Host != nil {
		t.Fatalf("%+v", r.Host)
	}
	if r := Read(context.Background(), Sources{Proc: t.TempDir()}); r.Host != nil {
		t.Fatal("missing proc produced a host")
	}
}

func TestContainersAreFreshValidatedAndBounded(t *testing.T) {
	dir := t.TempDir()
	lines := []string{
		`{"CPUPerc":"0.15%","MemUsage":"53.63MiB / 3.818GiB","MemPerc":"1.37%","Name":"acelera-news-web-1"}`,
		`{"CPUPerc":"<script>","MemUsage":"1MiB / 1GiB","MemPerc":"0.1%","Name":"bad-value"}`,
		`{"CPUPerc":"1%","MemUsage":"1MiB / 1GiB","MemPerc":"0.1%","Name":"bad name"}`,
		`not json`,
	}
	write(t, dir, ContainersFile, strings.Join(lines, "\n")+"\n")
	now := time.Now()
	r := Read(context.Background(), Sources{Proc: t.TempDir(), ContainersDir: dir, Now: func() time.Time { return now }})
	if len(r.Containers) != 1 || r.Containers[0] != (Container{Name: "acelera-news-web-1", CPUPercent: "0.15%", MemoryUsage: "53.63MiB / 3.818GiB", MemoryPercent: "1.37%"}) || r.SampledAt == nil {
		t.Fatalf("%+v", r)
	}
	// A sample older than StaleAfter is not shown as current.
	old := now.Add(-StaleAfter - time.Second)
	if err := os.Chtimes(filepath.Join(dir, ContainersFile), old, old); err != nil {
		t.Fatal(err)
	}
	if r := Read(context.Background(), Sources{Proc: t.TempDir(), ContainersDir: dir, Now: func() time.Time { return now }}); r.Containers != nil || r.SampledAt != nil {
		t.Fatalf("stale sample shown: %+v", r)
	}
	// More than MaxContainers lines are cut.
	var many []string
	for range MaxContainers + 5 {
		many = append(many, lines[0])
	}
	write(t, dir, ContainersFile, strings.Join(many, "\n"))
	if r := Read(context.Background(), Sources{Proc: t.TempDir(), ContainersDir: dir}); len(r.Containers) != MaxContainers {
		t.Fatal(len(r.Containers))
	}
	// An oversized file is refused.
	write(t, dir, ContainersFile, strings.Repeat("x", maxFileBytes+1))
	if r := Read(context.Background(), Sources{Proc: t.TempDir(), ContainersDir: dir}); r.Containers != nil {
		t.Fatal("oversized sample read")
	}
}

func TestCanceledContextSkipsTheCPUSample(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Read(ctx, Sources{Proc: fakeProc(t)}); r.Host != nil {
		t.Fatal("canceled read produced a host")
	}
}
