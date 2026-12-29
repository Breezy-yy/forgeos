package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Stats is the payload served at /api/stats. Nil temperature/GPU fields mean
// "no sensor", which the UI renders as a dash.
type Stats struct {
	CPUPercent  float64  `json:"cpu_percent"`
	CPUTempC    *float64 `json:"cpu_temp_c,omitempty"`
	GPUPercent  *float64 `json:"gpu_percent,omitempty"`
	GPUFreqMHz  *int64   `json:"gpu_freq_mhz,omitempty"`
	GPUTempC    *float64 `json:"gpu_temp_c,omitempty"`
	MemTotalKB  uint64   `json:"mem_total_kb"`
	MemUsedKB   uint64   `json:"mem_used_kb"`
	SwapTotalKB uint64   `json:"swap_total_kb"`
	SwapUsedKB  uint64   `json:"swap_used_kb"`
	UptimeSec   float64  `json:"uptime_sec"`
	UpdatedAtMS int64    `json:"updated_at_ms"`
}

// sampler collects system metrics. CPU percent is computed from deltas between
// consecutive samples, so it is only meaningful when sampled periodically.
type sampler struct {
	mu       sync.Mutex
	last     *Stats
	lastIdle float64
	lastBusy float64
	havePrev bool

	gpuTopBin string
	gpuMu     sync.Mutex
	gpuPct    *float64
}

func newSampler(gpuTopBin string) *sampler {
	s := &sampler{gpuTopBin: gpuTopBin}
	if gpuTopBin != "" {
		go s.runGpuTop()
	}
	return s
}

func (s *sampler) Sample() Stats {
	now := time.Now()
	st := Stats{UpdatedAtMS: now.UnixMilli()}

	// CPU
	idle, busy := readCPUStat()
	if s.havePrev {
		dIdle := idle - s.lastIdle
		dBusy := busy - s.lastBusy
		if dIdle+dBusy > 0 {
			st.CPUPercent = round2(100 * dBusy / (dIdle + dBusy))
		}
	}
	s.lastIdle, s.lastBusy, s.havePrev = idle, busy, true

	st.MemTotalKB, st.MemUsedKB, st.SwapTotalKB, st.SwapUsedKB = readMeminfo()
	st.UptimeSec = readUptime()
	cpu, gpu := scanTemps()
	st.CPUTempC = cpu
	st.GPUTempC = gpu
	st.GPUFreqMHz = readGPUFreq()

	s.gpuMu.Lock()
	gpuPct := s.gpuPct
	s.gpuMu.Unlock()
	st.GPUPercent = gpuPct

	s.mu.Lock()
	s.last = &st
	s.mu.Unlock()
	return st
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// readCPUStat returns (idle, busy) in clock ticks from the aggregate line of
// /proc/stat. busy = user+nice+system+irq+softirq+steal; idle includes iowait.
func readCPUStat() (idle, busy float64) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	var vals [10]float64
	for i := 1; i < len(fields) && i-1 < len(vals); i++ {
		vals[i-1], _ = strconv.ParseFloat(fields[i], 64)
	}
	idle = vals[3] + vals[4]
	busy = vals[0] + vals[1] + vals[2] + vals[5] + vals[6] + vals[7] + vals[8]
	return idle, busy
}

func readMeminfo() (total, used, swapTotal, swapUsed uint64) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, 0, 0
	}
	var memTotal, memAvail, swTotal, swFree uint64
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(parts[1], 10, 64)
		switch strings.TrimSuffix(parts[0], ":") {
		case "MemTotal":
			memTotal = v
		case "MemAvailable":
			memAvail = v
		case "SwapTotal":
			swTotal = v
		case "SwapFree":
			swFree = v
		}
	}
	if memTotal >= memAvail {
		used = memTotal - memAvail
	}
	if swTotal >= swFree {
		swapUsed = swTotal - swFree
	}
	return memTotal, used, swTotal, swapUsed
}

func readUptime() float64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

// scanTemps finds a CPU temperature (coretemp/k10temp) and a GPU temperature
// (drm device hwmon). Values are in degrees Celsius.
func scanTemps() (cpu, gpu *float64) {
	entries, err := os.ReadDir("/sys/class/hwmon")
	if err != nil {
		return nil, nil
	}
	var coreMax *float64
	for _, e := range entries {
		base := filepath.Join("/sys/class/hwmon", e.Name())
		nameB, err := os.ReadFile(filepath.Join(base, "name"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(nameB))
		switch {
		case strings.HasPrefix(name, "coretemp"):
			// Prefer the "Package id 0" sensor; fall back to the hottest core.
			var hottest *float64
			for i := 1; i <= 16; i++ {
				v := readTempFile(filepath.Join(base, fmtTempInput(i)))
				if v == nil {
					break
				}
				label := readLabel(base, i)
				if strings.Contains(strings.ToLower(label), "package") {
					cpu = v
					break
				}
				if hottest == nil || *v > *hottest {
					copy := *v
					hottest = &copy
				}
			}
			if cpu == nil && hottest != nil {
				coreMax = hottest
			}
		case name == "k10temp" || strings.HasPrefix(name, "zenpower"):
			if v := readTempFile(filepath.Join(base, "temp1_input")); v != nil {
				cpu = v
			}
		case strings.HasPrefix(name, "pkg_temp"):
			if v := readTempFile(filepath.Join(base, "temp1_input")); v != nil {
				cpu = v
			}
		}
	}
	if cpu == nil && coreMax != nil {
		cpu = coreMax
	}

	// GPU: i915 (and similar) expose a hwmon under the DRM device.
	drms, err := filepath.Glob("/sys/class/drm/card*/device/hwmon/hwmon*/temp1_input")
	if err == nil {
		for _, p := range drms {
			if v := readTempFile(p); v != nil {
				gpu = v
				break
			}
		}
	}

	// Integrated GPUs (e.g. Intel UHD 630) share the CPU package temperature and
	// expose no separate sensor; reuse the package temp so the UI has a value.
	if gpu == nil && cpu != nil {
		gpu = cpu
	}
	return cpu, gpu
}

func fmtTempInput(i int) string { return "temp" + strconv.Itoa(i) + "_input" }

func readLabel(base string, i int) string {
	b, err := os.ReadFile(filepath.Join(base, "temp"+strconv.Itoa(i)+"_label"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readTempFile(path string) *float64 {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return nil
	}
	c := float64(v) / 1000
	if c < -40 || c > 200 { // sanity: implausible sensor values
		return nil
	}
	return &c
}

// readGPUFreq returns the current Intel iGPU requested frequency in MHz.
func readGPUFreq() *int64 {
	paths, err := filepath.Glob("/sys/class/drm/card*/gt/gt*/rps_cur_freq_mhz")
	if err != nil || len(paths) == 0 {
		return nil
	}
	b, err := os.ReadFile(paths[0])
	if err != nil {
		return nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

// runGpuTop keeps `intel_gpu_top -J -s 1000` running and parses engine busy
// percentages. It tolerates a missing binary, a missing perf capability, or a
// JSON schema change: on any problem it silently backs off and retries later.
func (s *sampler) runGpuTop() {
	const backoffMax = 60 * time.Second
	backoff := 5 * time.Second
	for {
		cmd := exec.Command(s.gpuTopBin, "-J", "-s", "1000")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return
		}
		if err := cmd.Start(); err != nil {
			if backoff < backoffMax {
				backoff *= 2
			}
			time.Sleep(backoff)
			continue
		}
		backoff = 5 * time.Second
		parseGpuTopStream(stdout, func(pct float64) {
			s.gpuMu.Lock()
			s.gpuPct = &pct
			s.gpuMu.Unlock()
		})
		cmd.Wait()
		time.Sleep(backoff)
	}
}

func parseGpuTopStream(r io.Reader, onSample func(float64)) {
	dec := json.NewDecoder(r)
	// intel_gpu_top -J emits a pretty-printed JSON array of sample objects.
	tok, err := dec.Token()
	if err != nil {
		return
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '[' {
		return
	}
	for dec.More() {
		var doc map[string]json.RawMessage
		if err := dec.Decode(&doc); err != nil {
			return
		}
		enginesRaw, ok := doc["engines"]
		if !ok {
			continue
		}
		var engines map[string]json.RawMessage
		if err := json.Unmarshal(enginesRaw, &engines); err != nil {
			continue
		}
		var maxBusy float64
		seen := false
		for _, raw := range engines {
			var eng map[string]json.RawMessage
			if err := json.Unmarshal(raw, &eng); err != nil {
				continue
			}
			busyRaw, ok := eng["busy"]
			if !ok {
				continue
			}
			var busy float64
			if err := json.Unmarshal(busyRaw, &busy); err != nil {
				continue
			}
			if busy > maxBusy {
				maxBusy = busy
			}
			seen = true
		}
		if seen {
			onSample(round2(maxBusy))
		}
	}
}

// bytesIndexAnyBrace finds the first '{' or '[' in b, skipping any leading
// log noise intel_gpu_top may emit.
func bytesIndexAnyBrace(b []byte) int {
	for i, c := range b {
		if c == '{' || c == '[' {
			return i
		}
	}
	return -1
}
