//go:build windows

package llamacpp

import "os/exec"

func detachCommand(cmd *exec.Cmd) {}

func processRunning(pid int) bool {
	return pid > 0
}

func signalProcess(pid int, force bool) error {
	return nil
}
