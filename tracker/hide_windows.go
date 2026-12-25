package tracker

import (
	"os/exec"
	"syscall"
)

// hideWindow stops a black window flashing up each time Git runs.
func hideWindow(c *exec.Cmd) {
	const createNoWindow = 0x08000000
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
