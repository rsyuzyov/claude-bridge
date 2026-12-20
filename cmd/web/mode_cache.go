package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
)

// Режим меняется редко и быстро выпадает из хвоста диалога. При первом чтении
// ищем последнее подтверждение с конца файла, затем проверяем только прирост.
// Кеш не является источником состояния: усечение tee сбрасывает его.
type permissionModeSnapshot struct {
	mutex  sync.Mutex
	offset int64
	mode   string
}

var permissionModeSnapshots = struct {
	sync.Mutex
	byPath map[string]*permissionModeSnapshot
}{byPath: map[string]*permissionModeSnapshot{}}

func latestPermissionMode(teePath string) string {
	if teePath == "" {
		return ""
	}
	file, openErr := os.Open(teePath)
	if openErr != nil {
		return ""
	}
	defer file.Close()
	info, statErr := file.Stat()
	if statErr != nil {
		return ""
	}
	permissionModeSnapshots.Lock()
	snapshot := permissionModeSnapshots.byPath[teePath]
	if snapshot == nil {
		if len(permissionModeSnapshots.byPath) >= 64 {
			for cachedPath := range permissionModeSnapshots.byPath {
				delete(permissionModeSnapshots.byPath, cachedPath)
				break
			}
		}
		snapshot = &permissionModeSnapshot{}
		permissionModeSnapshots.byPath[teePath] = snapshot
	}
	permissionModeSnapshots.Unlock()
	snapshot.mutex.Lock()
	defer snapshot.mutex.Unlock()
	info, statErr = file.Stat()
	if statErr != nil {
		return snapshot.mode
	}
	if info.Size() < snapshot.offset {
		snapshot.offset = 0
		snapshot.mode = ""
	}
	if info.Size() == snapshot.offset {
		return snapshot.mode
	}
	const windowBytes int64 = 512 * 1024
	const overlapBytes int64 = 64 * 1024
	lowerBound := snapshot.offset - overlapBytes
	if lowerBound < 0 {
		lowerBound = 0
	}
	endOffset := info.Size()
	for endOffset > lowerBound {
		startOffset := endOffset - windowBytes
		if startOffset < lowerBound {
			startOffset = lowerBound
		}
		window := make([]byte, endOffset-startOffset)
		bytesRead, readErr := file.ReadAt(window, startOffset)
		if readErr != nil && readErr != io.EOF {
			return snapshot.mode
		}
		if mode := permissionModeInTee(string(window[:bytesRead])); mode != "" {
			snapshot.mode = mode
			break
		}
		if startOffset == lowerBound {
			break
		}
		endOffset = startOffset + overlapBytes
	}
	snapshot.offset = info.Size()
	return snapshot.mode
}

func permissionModeInTee(raw string) string {
	if !strings.Contains(raw, "permissionMode") && !strings.Contains(raw, `\"mode\"`) {
		return ""
	}
	latestMode := ""
	for _, frameLine := range completeLines(stdoutSince(raw)) {
		if !strings.Contains(frameLine, "permissionMode") && !strings.Contains(frameLine, `"mode"`) {
			continue
		}
		var frame streamFrame
		if json.Unmarshal([]byte(frameLine), &frame) != nil {
			continue
		}
		if mode := permissionModeFromFrame(frame); mode != "" {
			latestMode = mode
		}
	}
	return latestMode
}
