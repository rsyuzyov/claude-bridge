// send — CLI: список живых сессий моста и инжект user-сообщения.
//
//	claude-bridge-send list
//	claude-bridge-send send <pid|sessionId-prefix> <текст>
//
// Карта: <каталог данных>/map/<pid>.json (пишет wrapper).
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type sessionMap struct {
	Pid       int      `json:"pid"`
	Port      int      `json:"port"`
	Binary    string   `json:"binary"`
	Args      []string `json:"args"`
	SessionID string   `json:"sessionId,omitempty"`
	Name      string   `json:"name,omitempty"`
	Cwd       string   `json:"cwd,omitempty"`
	StartedAt int64    `json:"startedAt"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: claude-bridge-send list | send <pid|sid-prefix> <text>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "list":
		sessions := loadSessions()
		if len(sessions) == 0 {
			fmt.Println("(нет живых сессий моста)")
			return
		}
		sort.Slice(sessions, func(left, right int) bool {
			return sessions[left].StartedAt > sessions[right].StartedAt
		})
		for _, session := range sessions {
			age := time.Since(time.Unix(session.StartedAt, 0)).Round(time.Second)
			kind := "cli"
			for _, argument := range session.Args {
				if argument == "stdio" || strings.Contains(argument, "permission-prompt-tool") {
					kind = "panel"
				}
			}
			name := session.Name
			if name == "" {
				name = "-"
			}
			cwd := session.Cwd
			if cwd == "" {
				cwd = "-"
			}
			fmt.Printf("%-6d %-5s %-8s %-24s %s  sid=%s\n",
				session.Pid, kind, age, name, cwd, shortSID(session.SessionID))
		}
	case "send":
		if len(os.Args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: claude-bridge-send send <pid|sid-prefix> <text>")
			os.Exit(2)
		}
		target := os.Args[2]
		text := strings.Join(os.Args[3:], " ")
		session, findErr := findSession(target)
		if findErr != nil {
			fmt.Fprintln(os.Stderr, findErr)
			os.Exit(1)
		}
		frame := map[string]any{
			"type": "user",
			"message": map[string]any{
				"role":    "user",
				"content": []map[string]string{{"type": "text", "text": text}},
			},
		}
		encoded, _ := json.Marshal(frame)
		connection, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", session.Port), 3*time.Second)
		if dialErr != nil {
			fmt.Fprintf(os.Stderr, "connect pid=%d port=%d: %v\n", session.Pid, session.Port, dialErr)
			os.Exit(1)
		}
		defer connection.Close()
		if _, writeErr := connection.Write(append(encoded, '\n')); writeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr)
			os.Exit(1)
		}
		fmt.Printf("sent → pid=%d sid=%s port=%d (%d bytes)\n",
			session.Pid, shortSID(session.SessionID), session.Port, len(encoded)+1)
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", os.Args[1])
		os.Exit(2)
	}
}

func loadSessions() []sessionMap {
	entries, err := os.ReadDir(mapDir)
	if err != nil {
		return nil
	}
	var sessions []sessionMap
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(mapDir, entry.Name()))
		if readErr != nil {
			continue
		}
		var session sessionMap
		if json.Unmarshal(raw, &session) != nil || session.Port == 0 {
			continue
		}
		// жив ли порт — иначе карта-призрак
		probe, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", session.Port), 200*time.Millisecond)
		if dialErr != nil {
			os.Remove(filepath.Join(mapDir, entry.Name()))
			continue
		}
		probe.Close()
		sessions = append(sessions, session)
	}
	return sessions
}

func findSession(target string) (sessionMap, error) {
	sessions := loadSessions()
	if processID, err := strconv.Atoi(target); err == nil {
		for _, session := range sessions {
			if session.Pid == processID {
				return session, nil
			}
		}
		return sessionMap{}, fmt.Errorf("pid %d not in live map", processID)
	}
	matches := []sessionMap{}
	for _, session := range sessions {
		if strings.HasPrefix(session.SessionID, target) || strings.HasPrefix(session.Name, target) {
			matches = append(matches, session)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) == 0 {
		return sessionMap{}, fmt.Errorf("no session matching %q", target)
	}
	return sessionMap{}, fmt.Errorf("ambiguous sid prefix %q (%d matches)", target, len(matches))
}

func shortSID(sessionID string) string {
	if len(sessionID) >= 8 {
		return sessionID[:8]
	}
	if sessionID == "" {
		return "-"
	}
	return sessionID
}
