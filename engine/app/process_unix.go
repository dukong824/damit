//go:build !windows

package app

import (
	"os"
	"os/exec"
	"syscall"
)

func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func watchProcess(cmd *exec.Cmd) (func(), func()) {
	return func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }, func() {}
}

func publish(src, dst string) error { return os.Link(src, dst) }
