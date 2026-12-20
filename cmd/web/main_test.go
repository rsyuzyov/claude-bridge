package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInjectFrameRejectsFrameTooLargeForRunningWrapper(testingT *testing.T) {
	injectErr := injectFrame(sessionMap{}, map[string]any{"text": strings.Repeat("x", maxInjectFrameBytes)})
	if injectErr == nil || !strings.Contains(injectErr.Error(), "больше 1 МиБ") {
		testingT.Fatalf("oversized frame must fail before dialing, got %v", injectErr)
	}
}

func TestReadMapDirectoryKeepsMapWhenProcessIsAlive(testingT *testing.T) {
	listener, listenErr := net.Listen("tcp", "127.0.0.1:0")
	if listenErr != nil {
		testingT.Fatal(listenErr)
	}
	unusedPort := listener.Addr().(*net.TCPAddr).Port
	if closeErr := listener.Close(); closeErr != nil {
		testingT.Fatal(closeErr)
	}

	directory := testingT.TempDir()
	mappedSession := sessionMap{Pid: os.Getpid(), Port: unusedPort, Name: "Проверка живой карты"}
	encodedMap, marshalErr := json.Marshal(mappedSession)
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	mapPath := filepath.Join(directory, "123.json")
	if writeErr := os.WriteFile(mapPath, encodedMap, 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}

	sessions := readMapDirectory(directory, map[int]bool{})
	if len(sessions) != 0 {
		testingT.Fatalf("closed port must not produce a reachable session: %#v", sessions)
	}
	if _, statErr := os.Stat(mapPath); statErr != nil {
		testingT.Fatalf("map of a live process was removed: %v", statErr)
	}
}
