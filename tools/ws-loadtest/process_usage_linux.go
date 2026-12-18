//go:build linux

package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

func processUsage() (float64, uint64, bool) {
	var r syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &r) != nil {
		return 0, 0, false
	}
	cpu := float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
	var rss uint64
	if data, e := os.ReadFile("/proc/self/statm"); e == nil {
		f := strings.Fields(string(data))
		if len(f) > 1 {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			rss = n * uint64(os.Getpagesize())
		}
	}
	return cpu, rss, true
}
