package service

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// readSystemStats reads memory and disk. In a container /proc/meminfo still
// describes the whole machine.
func readSystemStats(dataDir string) (SystemStats, bool) {
	var stats SystemStats
	memory, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return stats, false
	}
	own, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return stats, false
	}
	stats.MemoryTotalBytes = procKilobytes(string(memory), "MemTotal:")
	stats.MemoryFreeBytes = procKilobytes(string(memory), "MemAvailable:")
	stats.AppMemoryBytes = procKilobytes(string(own), "VmRSS:")
	var disk syscall.Statfs_t
	if err := syscall.Statfs(dataDir, &disk); err == nil {
		stats.DiskTotalBytes = int64(disk.Blocks) * int64(disk.Bsize)
		stats.DiskFreeBytes = int64(disk.Bavail) * int64(disk.Bsize)
	}
	return stats, stats.MemoryTotalBytes > 0
}

// procKilobytes returns the bytes of a "Name:   123 kB" line, 0 when missing.
func procKilobytes(text, name string) int64 {
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == name {
			value, _ := strconv.ParseInt(fields[1], 10, 64)
			return value * 1024
		}
	}
	return 0
}

func readProcessorSample() (processorSample, bool) {
	text, err := os.ReadFile("/proc/stat")
	if err != nil {
		return processorSample{}, false
	}
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return processorSample{}, false
	}
	sample, ok := parseProcStat(string(text))
	sample.at = time.Now()
	sample.app = time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
	return sample, ok
}

// parseProcStat reads the summary line (user nice system idle iowait irq
// softirq steal; guest time is already part of user) and counts the cores.
func parseProcStat(text string) (processorSample, bool) {
	var sample processorSample
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		if fields[0] != "cpu" {
			sample.cores++
			continue
		}
		for i, field := range fields[1:min(len(fields), 9)] {
			value, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return processorSample{}, false
			}
			sample.total += value
			if i == 3 || i == 4 {
				sample.idle += value
			}
		}
	}
	return sample, sample.total > 0 && sample.cores > 0
}
