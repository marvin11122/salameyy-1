package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type BootstrapResult struct {
	Created  []string
	Existing []string
}

func Bootstrap() (BootstrapResult, error) {
	paths := []string{GlobalConfig(), GlobalConfigData()}
	result := BootstrapResult{
		Created:  make([]string, 0, len(paths)),
		Existing: make([]string, 0, len(paths)),
	}

	for _, path := range paths {
		created, err := ensureBootstrapConfig(path)
		if err != nil {
			return result, err
		}
		if created {
			result.Created = append(result.Created, path)
			continue
		}
		result.Existing = append(result.Existing, path)
	}

	return result, nil
}

func ensureBootstrapConfig(path string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("failed to create config directory %q: %w", filepath.Dir(path), err)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return false, nil
		}
		return false, fmt.Errorf("failed to create bootstrap config %q: %w", path, err)
	}
	defer file.Close()

	if _, err := file.WriteString("{}\n"); err != nil {
		return false, fmt.Errorf("failed to write bootstrap config %q: %w", path, err)
	}

	return true, nil
}
