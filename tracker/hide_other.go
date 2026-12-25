//go:build !windows

package tracker

import "os/exec"

func hideWindow(*exec.Cmd) {}
