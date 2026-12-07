//go:build darwin

package process

import (
	"bytes"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// Only trusted executable/argv reach this boundary. Input text travels through stdin, never argv.
func command(spec Spec, stdout, stderr io.Writer) *exec.Cmd {
	cmd := exec.Command(spec.Executable, spec.Args...)
	cmd.Dir = spec.CWD
	cmd.Env = append([]string{}, spec.Env...)
	cmd.Stdin = bytes.NewReader(spec.Stdin)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 100 * time.Millisecond
	return cmd
}
