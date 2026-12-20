//go:build !windows

package main

// На не-Windows службы SCM нет — всегда обычный запуск.

func runAsWindowsService() bool { return false }
