//go:build windows

package main

import "golang.org/x/sys/windows"

func processAlive(processID int) bool {
	if processID <= 0 {
		return false
	}
	handle, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(processID))
	if openErr != nil {
		return false
	}
	windows.CloseHandle(handle)
	return true
}
