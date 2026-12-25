// Package gpu provides GPU detection and configuration for GGUF model loading.
package gpu

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// GPUInfo contains information about a detected GPU.
type GPUInfo struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Driver      string  `json:"driver"`
	MemoryMB    int64   `json:"memory_mb"`
	ComputeCap  string  `json:"compute_capability,omitempty"`
	IsAvailable bool    `json:"is_available"`
	Type        GPUType `json:"type"`
}

// GPUType represents the GPU vendor.
type GPUType string

const (
	GPUNvidia  GPUType = "nvidia"
	GPUAmd     GPUType = "amd"
	GPUIntel   GPUType = "intel"
	GPUUnknown GPUType = "unknown"
)

// SystemInfo contains system-wide hardware information.
type SystemInfo struct {
	// CPU
	CPUCount int    `json:"cpu_count"`
	CPUModel string `json:"cpu_model"`

	// Memory
	TotalRAMMB int64 `json:"total_ram_mb"`
	FreeRAMMB  int64 `json:"free_ram_mb"`

	// GPU
	GPUs      []GPUInfo `json:"gpus"`
	HasNVIDIA bool      `json:"has_nvidia"`
	HasAMD    bool      `json:"has_amd"`

	// Platform
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

// DetectSystem detects all hardware information.
func DetectSystem() (*SystemInfo, error) {
	info := &SystemInfo{
		CPUCount: runtime.NumCPU(),
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
	}

	// Detect CPU model
	if model, err := detectCPUModel(); err == nil {
		info.CPUModel = model
	}

	// Detect memory
	if total, free, err := detectMemory(); err == nil {
		info.TotalRAMMB = total
		info.FreeRAMMB = free
	}

	// Detect GPUs
	gpus, err := detectGPUs()
	if err == nil {
		info.GPUs = gpus
		for _, gpu := range gpus {
			switch gpu.Type {
			case GPUNvidia:
				info.HasNVIDIA = true
			case GPUAmd:
				info.HasAMD = true
			}
		}
	}

	return info, nil
}

// detectCPUModel attempts to detect the CPU model.
func detectCPUModel() (string, error) {
	switch runtime.GOOS {
	case "linux":
		data, err := os.ReadFile("/proc/cpuinfo")
		if err != nil {
			return "", err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "model name") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					return strings.TrimSpace(parts[1]), nil
				}
			}
		}
	case "darwin":
		cmd := exec.CommandContext(context.Background(), "sysctl", "-n", "machdep.cpu.brand_string")
		out, err := cmd.Output()
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return runtime.GOARCH + " CPU", nil
}

// detectMemory attempts to detect total and free memory.
func detectMemory() (totalMB, freeMB int64, err error) {
	switch runtime.GOOS {
	case "linux":
		// Read /proc/meminfo
		data, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return 0, 0, err
		}

		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}

			key := strings.TrimSuffix(fields[0], ":")
			val, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				continue
			}

			// Value is in kB
			valMB := val / 1024

			switch key {
			case "MemTotal":
				totalMB = valMB
			case "MemAvailable":
				freeMB = valMB
			}
		}

	case "darwin":
		// Use vm_stat
		cmd := exec.CommandContext(context.Background(), "sysctl", "-n", "hw.memsize")
		out, err := cmd.Output()
		if err == nil {
			val, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
			totalMB = val / (1024 * 1024)
		}

		// Free memory (approximate)
		freeMB = totalMB / 2 // Estimate
	}

	return totalMB, freeMB, nil
}

// detectGPUs detects available GPUs.
func detectGPUs() ([]GPUInfo, error) {
	var gpus []GPUInfo

	// Try NVIDIA first
	if nvidiaGPUs, err := detectNVIDIAGPUs(); err == nil {
		gpus = append(gpus, nvidiaGPUs...)
	}

	// Try AMD
	if amdGPUs, err := detectAMDGPUs(); err == nil {
		gpus = append(gpus, amdGPUs...)
	}

	return gpus, nil
}

// detectNVIDIAGPUs detects NVIDIA GPUs using nvidia-smi.
func detectNVIDIAGPUs() ([]GPUInfo, error) {
	// Check if nvidia-smi is available
	path, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi not found")
	}

	// Query GPU info
	cmd := exec.CommandContext(context.Background(), path, "--query-gpu=index,name,driver_version,memory.total,compute_capability", "--format=csv,noheader,nounits")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi query failed: %w", err)
	}

	var gpus []GPUInfo
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Split(line, ",")
		if len(parts) < 4 {
			continue
		}

		id, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
		name := strings.TrimSpace(parts[1])
		driver := strings.TrimSpace(parts[2])
		memMB, _ := strconv.ParseInt(strings.TrimSpace(parts[3]), 10, 64)

		gpu := GPUInfo{
			ID:          id,
			Name:        name,
			Driver:      driver,
			MemoryMB:    memMB,
			IsAvailable: true,
			Type:        GPUNvidia,
		}

		if len(parts) >= 5 {
			gpu.ComputeCap = strings.TrimSpace(parts[4])
		}

		gpus = append(gpus, gpu)
	}

	return gpus, nil
}

// detectAMDGPUs detects AMD GPUs.
func detectAMDGPUs() ([]GPUInfo, error) {
	// Check for AMD GPU via sysfs on Linux
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("AMD detection only supported on Linux")
	}

	// Check for AMD GPU in PCI devices
	data, err := os.ReadFile("/proc/driver/amdgpu/gpu_info")
	if err != nil {
		return nil, fmt.Errorf("AMD GPU info not found")
	}

	// Parse basic info
	var gpus []GPUInfo
	lines := strings.Split(string(data), "\n")

	gpu := GPUInfo{
		ID:          0,
		Type:        GPUAmd,
		IsAvailable: true,
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "Marketing Name:") {
			gpu.Name = strings.TrimSpace(strings.TrimPrefix(line, "Marketing Name:"))
		}
	}

	if gpu.Name != "" {
		gpus = append(gpus, gpu)
	}

	return gpus, nil
}

// GetRecommendedGPULayers calculates the recommended GPU layers for a model.
func GetRecommendedGPULayers(gpuInfo GPUInfo, modelSizeGB float64) int {
	if gpuInfo.MemoryMB == 0 {
		return 0 // No GPU or unknown memory
	}

	// Available GPU memory (leave some headroom)
	availableMB := float64(gpuInfo.MemoryMB) * 0.9 // Use 90% of GPU memory
	availableGB := availableMB / 1024

	// If model fits entirely in GPU, offload all layers
	if modelSizeGB < availableGB {
		return -1 // -1 means all layers
	}

	// Otherwise, calculate proportional layers
	// Assume linear scaling (simplified)
	ratio := availableGB / modelSizeGB
	if ratio < 0.1 {
		return 0 // Too small to be useful
	}

	// Return a percentage-based layer count (will be clamped by llama.cpp)
	return int(ratio * 100)
}

// GetBestGPU returns the best available GPU for model loading.
func GetBestGPU(gpus []GPUInfo) *GPUInfo {
	if len(gpus) == 0 {
		return nil
	}

	// Prefer NVIDIA with most memory
	var best *GPUInfo
	var bestMem int64

	for i := range gpus {
		if !gpus[i].IsAvailable {
			continue
		}
		if gpus[i].MemoryMB > bestMem {
			best = &gpus[i]
			bestMem = gpus[i].MemoryMB
		}
	}

	return best
}

// FormatMemory returns a human-readable memory string.
func FormatMemory(mb int64) string {
	if mb >= 1024 {
		return fmt.Sprintf("%.1f GB", float64(mb)/1024)
	}
	return fmt.Sprintf("%d MB", mb)
}

// CanRunModel checks if the system can run a model with given memory requirements.
func (s *SystemInfo) CanRunModel(requiredGB float64) (bool, string) {
	// Check GPU memory first
	for _, gpu := range s.GPUs {
		if gpu.IsAvailable {
			gpuGB := float64(gpu.MemoryMB) / 1024
			if gpuGB >= requiredGB {
				return true, fmt.Sprintf("GPU %d (%s) has %.1f GB, model needs %.1f GB", gpu.ID, gpu.Name, gpuGB, requiredGB)
			}
		}
	}

	// Check RAM
	ramGB := float64(s.FreeRAMMB) / 1024
	if ramGB >= requiredGB {
		return true, fmt.Sprintf("System has %.1f GB free RAM, model needs %.1f GB", ramGB, requiredGB)
	}

	return false, fmt.Sprintf("Need %.1f GB but only %.1f GB available", requiredGB, ramGB)
}

// String returns a human-readable system info string.
func (s *SystemInfo) String() string {
	var b strings.Builder

	fmt.Fprintf(&b, "CPU: %d cores", s.CPUCount)
	if s.CPUModel != "" {
		fmt.Fprintf(&b, " (%s)", s.CPUModel)
	}
	fmt.Fprintf(&b, "\n")

	fmt.Fprintf(&b, "RAM: %s total, %s free\n",
		FormatMemory(s.TotalRAMMB),
		FormatMemory(s.FreeRAMMB))

	if len(s.GPUs) > 0 {
		fmt.Fprintf(&b, "GPUs:\n")
		for _, gpu := range s.GPUs {
			fmt.Fprintf(&b, "  [%d] %s (%s) - %s VRAM",
				gpu.ID, gpu.Name, gpu.Type, FormatMemory(gpu.MemoryMB))
			if gpu.ComputeCap != "" {
				fmt.Fprintf(&b, " (CC %s)", gpu.ComputeCap)
			}
			fmt.Fprintf(&b, "\n")
		}
	} else {
		fmt.Fprintf(&b, "GPUs: None detected (CPU only)\n")
	}

	return b.String()
}
