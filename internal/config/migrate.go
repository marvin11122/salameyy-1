package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/salamey/salamey/internal/home"
)

type MigrationOptions struct {
	WorkingDir    string
	SourceDataDir string
	TargetDataDir string
	Force         bool
	DryRun        bool
}

type MigrationStep struct {
	Label       string
	Source      string
	Destination string
	Status      string
}

type MigrationReport struct {
	SourceDataDir string
	TargetDataDir string
	Steps         []MigrationStep
}

type LegacyState struct {
	Detected      bool
	SourceDataDir string
	TargetDataDir string
	Pending       []MigrationStep
}

func Migrate(opts MigrationOptions) (MigrationReport, error) {
	report := PlanMigration(opts)
	if opts.DryRun {
		return report, nil
	}

	for index := range report.Steps {
		step := &report.Steps[index]
		if step.Status != "planned" {
			continue
		}
		if err := copyMigrationPath(step.Source, step.Destination, opts.Force); err != nil {
			step.Status = "error"
			return report, fmt.Errorf("failed to migrate %s: %w", step.Label, err)
		}
		step.Status = "copied"
	}

	return report, nil
}

func PlanMigration(opts MigrationOptions) MigrationReport {
	sourceDataDir := resolveMigrationSourceDataDir(opts.WorkingDir, opts.SourceDataDir)
	targetDataDir := resolveMigrationTargetDataDir(opts.WorkingDir, opts.TargetDataDir)

	steps := []MigrationStep{
		planMigrationStep("global.config", legacyGlobalConfigPath(), GlobalConfig(), opts.Force),
		planMigrationStep("global.data_config", legacyGlobalDataConfigPath(), GlobalConfigData(), opts.Force),
		planMigrationStep("project.db", filepath.Join(sourceDataDir, RuntimeFallbackDatabaseFileName()), filepath.Join(targetDataDir, RuntimeDatabaseFileName()), opts.Force),
		planMigrationStep("project.log", filepath.Join(sourceDataDir, "logs", RuntimeFallbackAppName()+".log"), filepath.Join(targetDataDir, "logs", RuntimeLogFileName()), opts.Force),
		planMigrationStep("project.commands", filepath.Join(sourceDataDir, "commands"), filepath.Join(targetDataDir, "commands"), opts.Force),
		planMigrationStep("project.init", filepath.Join(sourceDataDir, InitFlagFilename), filepath.Join(targetDataDir, InitFlagFilename), opts.Force),
	}

	return MigrationReport{
		SourceDataDir: sourceDataDir,
		TargetDataDir: targetDataDir,
		Steps:         steps,
	}
}

func DetectLegacyState(workingDir, targetDataDir string) LegacyState {
	report := PlanMigration(MigrationOptions{
		WorkingDir:    workingDir,
		TargetDataDir: targetDataDir,
	})

	state := LegacyState{
		SourceDataDir: report.SourceDataDir,
		TargetDataDir: report.TargetDataDir,
		Pending:       make([]MigrationStep, 0, len(report.Steps)),
	}

	for _, step := range report.Steps {
		if step.Status == "planned" {
			state.Detected = true
			state.Pending = append(state.Pending, step)
		}
	}

	return state
}

func planMigrationStep(label, source, destination string, force bool) MigrationStep {
	step := MigrationStep{
		Label:       label,
		Source:      source,
		Destination: destination,
	}

	sourceInfo, err := os.Stat(source)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			step.Status = "missing"
			return step
		}
		step.Status = "error"
		return step
	}

	destInfo, err := os.Stat(destination)
	switch {
	case err == nil && !force:
		step.Status = "skipped"
	case err == nil && force:
		if sourceInfo.IsDir() != destInfo.IsDir() {
			step.Status = "error"
		} else {
			step.Status = "planned"
		}
	case errors.Is(err, os.ErrNotExist):
		step.Status = "planned"
	default:
		step.Status = "error"
	}

	return step
}

func resolveMigrationSourceDataDir(workingDir, override string) string {
	if override != "" {
		return override
	}
	if found, ok := lookupClosestFallbackDataDirectory(workingDir); ok {
		return found
	}
	return filepath.Join(workingDir, RuntimeFallbackDataDirectoryName())
}

func resolveMigrationTargetDataDir(workingDir, override string) string {
	if override != "" {
		return override
	}
	if found, ok := lookupClosestPrimaryDataDirectory(workingDir); ok {
		return found
	}
	return filepath.Join(workingDir, RuntimeDataDirectoryName())
}

func lookupClosestPrimaryDataDirectory(workingDir string) (string, bool) {
	return lookupClosestDataDirectoryByName(workingDir, RuntimeDataDirectoryName())
}

func lookupClosestFallbackDataDirectory(workingDir string) (string, bool) {
	return lookupClosestDataDirectoryByName(workingDir, RuntimeFallbackDataDirectoryName())
}

func lookupClosestDataDirectoryByName(workingDir, name string) (string, bool) {
	found, ok := lookupClosestDataDirectory(workingDir)
	if ok && filepath.Base(found) == name {
		return found, true
	}

	current, err := filepath.Abs(workingDir)
	if err != nil {
		current = workingDir
	}

	for {
		candidate := filepath.Join(current, name)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", false
		}
		current = parent
	}
}

func legacyGlobalConfigPath() string {
	if value, ok := lookupNonEmptyEnv("CRUSH_GLOBAL_CONFIG", "SALAMEY_GLOBAL_CONFIG"); ok {
		return filepath.Join(value, configFileName(appName))
	}
	if xdgConfigHome := os.Getenv("XDG_CONFIG_HOME"); xdgConfigHome != "" {
		return filepath.Join(xdgConfigHome, appName, configFileName(appName))
	}
	return filepath.Join(home.Dir(), ".config", appName, configFileName(appName))
}

func legacyGlobalDataConfigPath() string {
	if value, ok := lookupNonEmptyEnv("CRUSH_GLOBAL_DATA", "SALAMEY_GLOBAL_DATA"); ok {
		return filepath.Join(value, configFileName(appName))
	}
	if xdgDataHome := os.Getenv("XDG_DATA_HOME"); xdgDataHome != "" {
		return filepath.Join(xdgDataHome, appName, configFileName(appName))
	}
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
		}
		return filepath.Join(localAppData, appName, configFileName(appName))
	}
	return filepath.Join(home.Dir(), ".local", "share", appName, configFileName(appName))
}

func copyMigrationPath(source, destination string, force bool) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyMigrationDir(source, destination, force)
	}
	return copyMigrationFile(source, destination, force)
}

func copyMigrationDir(source, destination string, force bool) error {
	if _, err := os.Stat(destination); err == nil && !force {
		return nil
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == source {
			return nil
		}

		relPath, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(destination, relPath)

		if entry.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}

		return copyMigrationFile(path, targetPath, force)
	})
}

func copyMigrationFile(source, destination string, force bool) error {
	if _, err := os.Stat(destination); err == nil && !force {
		return nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}

	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()

	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if !force {
		flags |= os.O_EXCL
	}
	dst, err := os.OpenFile(destination, flags, 0o644)
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	return err
}
