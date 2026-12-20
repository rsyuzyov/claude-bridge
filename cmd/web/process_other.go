//go:build !windows

package main

import "syscall"

func processAlive(processID int) bool {
	if processID <= 0 {
		return false
	}
	return syscall.Kill(processID, 0) == nil
}
