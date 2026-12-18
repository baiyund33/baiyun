//go:build windows

package main

import "syscall"

func processUsage() (float64, uint64, bool) {
	h, e := syscall.GetCurrentProcess()
	if e != nil {
		return 0, 0, false
	}
	var created, exited, kernel, user syscall.Filetime
	if syscall.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0, 0, false
	}
	ticks := func(t syscall.Filetime) float64 {
		return float64(uint64(t.HighDateTime)<<32|uint64(t.LowDateTime)) / 1e7
	}
	// Windows不伪造RSS；堆数据由跨平台runtime/metrics提供。
	return ticks(kernel) + ticks(user), 0, true
}
