//go:build !linux && !windows

package main

func processUsage() (float64, uint64, bool) { return 0, 0, false }
