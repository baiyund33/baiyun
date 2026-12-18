package main

import (
	"runtime/metrics"
	"time"
)

// 只采集数值，不输出环境、命令行、凭据或内存正文。runtime/metrics避免每秒ReadMemStats的全局停顿。
type generatorPoint struct {
	At                  string   `json:"at"`
	Phase               string   `json:"phase"`
	CPUPercent          *float64 `json:"cpuPercent,omitempty"`
	CPUSeconds          *float64 `json:"cpuSeconds,omitempty"`
	RSSBytes            uint64   `json:"rssBytes,omitempty"`
	HeapBytes           uint64   `json:"heapBytes"`
	TotalAllocatedBytes uint64   `json:"totalAllocatedBytes"`
	Goroutines          uint64   `json:"goroutines"`
	GCCycles            uint64   `json:"gcCycles"`
	GCCPUSeconds        float64  `json:"gcCpuSeconds"`
	GCPauseCPUSeconds   float64  `json:"gcPauseCpuSeconds"`
	SnapshotMs          float64  `json:"snapshotMs"`
}
type generatorSampler struct {
	previousTime time.Time
	previousCPU  float64
}

func (s *generatorSampler) sample(phase string, snapshot time.Duration) generatorPoint {
	now := time.Now()
	r := generatorPoint{At: now.UTC().Format(time.RFC3339Nano), Phase: phase, SnapshotMs: float64(snapshot) / float64(time.Millisecond)}
	cpu, rss, ok := processUsage()
	r.RSSBytes = rss
	if ok {
		r.CPUSeconds = &cpu
		if !s.previousTime.IsZero() {
			v := max(0, (cpu-s.previousCPU)/now.Sub(s.previousTime).Seconds()*100)
			r.CPUPercent = &v
		}
		s.previousCPU = cpu
		s.previousTime = now
	}
	samples := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/allocs:bytes"}, {Name: "/sched/goroutines:goroutines"}, {Name: "/gc/cycles/total:gc-cycles"}, {Name: "/cpu/classes/gc/total:cpu-seconds"}, {Name: "/cpu/classes/gc/pause:cpu-seconds"}}
	metrics.Read(samples)
	u := func(i int) uint64 {
		if samples[i].Value.Kind() == metrics.KindUint64 {
			return samples[i].Value.Uint64()
		}
		return 0
	}
	f := func(i int) float64 {
		if samples[i].Value.Kind() == metrics.KindFloat64 {
			return samples[i].Value.Float64()
		}
		return 0
	}
	r.HeapBytes, r.TotalAllocatedBytes, r.Goroutines, r.GCCycles = u(0), u(1), u(2), u(3)
	r.GCCPUSeconds, r.GCPauseCPUSeconds = f(4), f(5)
	return r
}
