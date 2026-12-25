package llamacpp

import (
	"fmt"
	"os"
	"runtime"
)

type Recommendation struct {
	Threads     int
	Parallel    int
	ContextSize int
	AutoStart   bool
	Notes       []string
}

func RecommendOptions(opts StartOptions) Recommendation {
	cpuCount := runtime.NumCPU()
	threads := opts.Threads
	if threads <= 0 {
		threads = min(max(cpuCount-1, 1), 16)
	}

	parallel := opts.Parallel
	if parallel <= 0 {
		switch {
		case cpuCount >= 24:
			parallel = 3
		case cpuCount >= 12:
			parallel = 2
		default:
			parallel = 1
		}
	}

	ctxSize := opts.ContextSize
	if ctxSize <= 0 {
		ctxSize = recommendedContextSize(opts.ModelPath)
	}

	notes := []string{
		fmt.Sprintf("cpu=%d -> threads=%d", cpuCount, threads),
		fmt.Sprintf("parallel=%d chosen for local tool latency", parallel),
		fmt.Sprintf("ctx=%d tuned from model footprint", ctxSize),
	}

	return Recommendation{
		Threads:     threads,
		Parallel:    parallel,
		ContextSize: ctxSize,
		AutoStart:   true,
		Notes:       notes,
	}
}

func recommendedContextSize(modelPath string) int {
	if modelPath == "" {
		return 16384
	}
	info, err := os.Stat(modelPath)
	if err != nil {
		return 16384
	}
	sizeGB := float64(info.Size()) / (1024 * 1024 * 1024)
	switch {
	case sizeGB >= 24:
		return 8192
	case sizeGB >= 12:
		return 12288
	default:
		return 16384
	}
}
