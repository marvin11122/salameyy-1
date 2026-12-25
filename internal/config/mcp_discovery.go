package config

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/salamey/salamey/internal/home"
)

const manusMCPName = "manus"

func (c *Config) applyDiscoveredMCPDefaults() {
	if c == nil || c.MCP == nil {
		return
	}
	if _, exists := c.MCP[manusMCPName]; exists {
		return
	}
	if manus, ok := discoverLocalManusMCP(c.workingDir); ok {
		c.MCP[manusMCPName] = manus
	}
}

func discoverLocalManusMCP(workingDir string) (MCPConfig, bool) {
	return discoverLocalManusMCPForDirs(home.Dir(), workingDir)
}

func discoverLocalManusMCPForDirs(homeDir, workingDir string) (MCPConfig, bool) {
	for _, root := range manusDiscoveryRoots(homeDir, workingDir) {
		runScript := filepath.Join(root, "mcp-run.sh")
		if fileExists(runScript) {
			cfg := MCPConfig{
				Type:    MCPStdio,
				Timeout: 30,
				Env: map[string]string{
					"PYTHONUNBUFFERED": "1",
				},
			}
			if isExecutableFile(runScript) {
				cfg.Command = runScript
				return cfg, true
			}
			cfg.Command = "bash"
			cfg.Args = []string{runScript}
			return cfg, true
		}

		pythonEntry := filepath.Join(root, "mcp-manus.py")
		if fileExists(pythonEntry) {
			return MCPConfig{
				Type:    MCPStdio,
				Command: "python3",
				Args:    []string{pythonEntry},
				Timeout: 30,
				Env: map[string]string{
					"PYTHONUNBUFFERED": "1",
				},
			}, true
		}
	}
	return MCPConfig{}, false
}

func manusDiscoveryRoots(homeDir, workingDir string) []string {
	candidates := []string{
		filepath.Join(homeDir, "manus-open"),
		filepath.Join(workingDir, "manus-open"),
		filepath.Join(filepath.Dir(workingDir), "manus-open"),
	}
	roots := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if !slices.Contains(roots, candidate) {
			roots = append(roots, candidate)
		}
	}
	return roots
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return info.Mode().Perm()&0o111 != 0
}
