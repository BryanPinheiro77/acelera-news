// Package hostmetrics reads the VPS's resource use for the admin panel
// (issue #205) without giving any container the Docker socket. Host-wide
// memory, load and CPU come from /proc, which a container shares with the
// host for these values; disk comes from statfs on the container's root,
// which lives on the host's root filesystem. Per-container use comes from a
// file a host timer writes with `docker stats --no-stream` (DEPLOY.md).
package hostmetrics

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// StaleAfter: an older container sample is reported as unavailable.
	StaleAfter = 3 * time.Minute
	// MaxContainers bounds the listed containers; maxFileBytes the sample.
	MaxContainers = 32
	maxFileBytes  = 64 << 10
	cpuSample     = 250 * time.Millisecond
)

// ContainersFile is the sample's name inside the mounted directory.
const ContainersFile = "containers.json"

type Resources struct {
	Host       *Host       `json:"host"`
	Containers []Container `json:"containers"`
	// SampledAt is when the host timer wrote the container sample.
	SampledAt *time.Time `json:"containers_sampled_at"`
}

type Host struct {
	CPUPercent    float64    `json:"cpu_percent"`
	MemoryTotal   uint64     `json:"memory_total_bytes"`
	MemoryUsed    uint64     `json:"memory_used_bytes"`
	DiskTotal     uint64     `json:"disk_total_bytes"`
	DiskUsed      uint64     `json:"disk_used_bytes"`
	Load          [3]float64 `json:"load"`
	CPUs          int        `json:"cpus"`
	UptimeSeconds float64    `json:"uptime_seconds"`
}

// Container keeps docker stats' own display strings, checked for shape.
type Container struct {
	Name          string `json:"name"`
	CPUPercent    string `json:"cpu_percent"`
	MemoryUsage   string `json:"memory_usage"`
	MemoryPercent string `json:"memory_percent"`
}

// Sources names where to read. Empty ContainersDir skips containers.
type Sources struct {
	Proc          string
	Disk          string
	ContainersDir string
	Now           func() time.Time
}

// Read never fails as a whole: a part that cannot be read is left empty.
func Read(ctx context.Context, s Sources) Resources {
	var r Resources
	if host, err := readHost(ctx, s); err == nil {
		r.Host = host
	}
	if s.ContainersDir != "" {
		now := time.Now
		if s.Now != nil {
			now = s.Now
		}
		if containers, at, err := readContainers(filepath.Join(s.ContainersDir, ContainersFile), now()); err == nil {
			r.Containers, r.SampledAt = containers, &at
		}
	}
	return r
}

func readHost(ctx context.Context, s Sources) (*Host, error) {
	h := &Host{}
	mem, err := readSmall(filepath.Join(s.Proc, "meminfo"))
	if err != nil {
		return nil, err
	}
	fields := map[string]uint64{}
	for line := range strings.Lines(string(mem)) {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		parts := strings.Fields(rest)
		if len(parts) == 0 {
			continue
		}
		if n, err := strconv.ParseUint(parts[0], 10, 64); err == nil {
			fields[name] = n * 1024 // kB
		}
	}
	total, available := fields["MemTotal"], fields["MemAvailable"]
	if total == 0 || available > total {
		return nil, errors.New("hostmetrics: unexpected meminfo")
	}
	h.MemoryTotal, h.MemoryUsed = total, total-available

	load, err := readSmall(filepath.Join(s.Proc, "loadavg"))
	if err != nil {
		return nil, err
	}
	parts := strings.Fields(string(load))
	if len(parts) < 3 {
		return nil, errors.New("hostmetrics: unexpected loadavg")
	}
	for i := range 3 {
		if h.Load[i], err = strconv.ParseFloat(parts[i], 64); err != nil {
			return nil, err
		}
	}
	if up, err := readSmall(filepath.Join(s.Proc, "uptime")); err == nil {
		if f := strings.Fields(string(up)); len(f) > 0 {
			h.UptimeSeconds, _ = strconv.ParseFloat(f[0], 64)
		}
	}

	before, cpus, err := cpuTimes(filepath.Join(s.Proc, "stat"))
	if err != nil {
		return nil, err
	}
	h.CPUs = cpus
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(cpuSample):
	}
	after, _, err := cpuTimes(filepath.Join(s.Proc, "stat"))
	if err != nil {
		return nil, err
	}
	h.CPUPercent = busyPercent(before, after)

	if s.Disk != "" {
		var st syscall.Statfs_t
		if err := syscall.Statfs(s.Disk, &st); err == nil {
			size := uint64(st.Bsize)
			h.DiskTotal = st.Blocks * size
			h.DiskUsed = (st.Blocks - st.Bfree) * size
		}
	}
	return h, nil
}

// cpuTimes returns the aggregate "cpu" line's busy and total jiffies and the
// number of per-CPU lines.
func cpuTimes(path string) ([2]uint64, int, error) {
	data, err := readSmall(path)
	if err != nil {
		return [2]uint64{}, 0, err
	}
	var times [2]uint64
	found, cpus := false, 0
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		if f[0] != "cpu" {
			cpus++
			continue
		}
		// user nice system idle iowait irq softirq steal; guest and
		// guest_nice that follow are already counted in user and nice.
		var total, idle uint64
		for i, v := range f[1:min(len(f), 9)] {
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				return [2]uint64{}, 0, err
			}
			total += n
			if i == 3 || i == 4 { // idle, iowait
				idle += n
			}
		}
		times, found = [2]uint64{total - idle, total}, true
	}
	if !found {
		return [2]uint64{}, 0, errors.New("hostmetrics: no cpu line")
	}
	return times, cpus, nil
}

func busyPercent(before, after [2]uint64) float64 {
	if after[1] <= before[1] || after[0] < before[0] {
		return 0
	}
	return float64(after[0]-before[0]) / float64(after[1]-before[1]) * 100
}

func readContainers(path string, now time.Time) ([]Container, time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	at := info.ModTime().UTC()
	if now.Sub(at) > StaleAfter || at.After(now.Add(time.Minute)) {
		return nil, time.Time{}, errors.New("hostmetrics: stale container sample")
	}
	data, err := readSmall(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	var out []Container
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() && len(out) < MaxContainers {
		var row struct{ Name, CPUPerc, MemUsage, MemPerc string }
		if json.Unmarshal(scanner.Bytes(), &row) != nil || !displayName(row.Name) ||
			!displayValue(row.CPUPerc) || !displayValue(row.MemUsage) || !displayValue(row.MemPerc) {
			continue
		}
		out = append(out, Container{Name: row.Name, CPUPercent: row.CPUPerc, MemoryUsage: row.MemUsage, MemoryPercent: row.MemPerc})
	}
	return out, at, nil
}

func displayName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// displayValue admits docker stats figures such as "0.15%" or
// "53.63MiB / 3.818GiB".
func displayValue(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r == '.' || r == '%' || r == ' ' || r == '/' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

func readSmall(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, errors.New("hostmetrics: file too large")
	}
	return data, nil
}
