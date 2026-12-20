package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// mapDir и logDir — в paths_windows.go / paths_other.go.
// Ключ обязателен: слушаем LAN, а инжект сообщения равен управлению сессией.
const defaultListenAddr = "0.0.0.0:17333"
const maxInjectFrameBytes = 1024 * 1024

func listenAddress() string {
	if address := strings.TrimSpace(os.Getenv("CLAUDE_BRIDGE_LISTEN")); address != "" {
		return address
	}
	return defaultListenAddr
}

type sessionMap struct {
	Pid          int    `json:"pid,omitempty"`
	Port         int    `json:"port,omitempty"`
	SessionID    string `json:"sessionId,omitempty"`
	Key          string `json:"key,omitempty"`
	Status       string `json:"status,omitempty"`
	Name         string `json:"name,omitempty"`
	Cwd          string `json:"cwd,omitempty"`
	Project      string `json:"project,omitempty"`
	StartedAt    int64  `json:"startedAt,omitempty"`
	LastActivity int64  `json:"lastActivity,omitempty"`
	DialogAt     int64  `json:"dialogAt,omitempty"`
	Pending      int    `json:"pending"`
	Activity     string `json:"activity,omitempty"`
}

func main() {
	if runAsWindowsService() {
		return
	}
	address := listenAddress()
	fmt.Println("bridge web: listening on " + address + " (access key required)")
	if listenErr := serveBridge(address); listenErr != nil {
		fmt.Fprintln(os.Stderr, listenErr)
		os.Exit(1)
	}
}

func buildMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", handlePage)
	mux.HandleFunc("/manifest.webmanifest", handlePWAManifest)
	mux.HandleFunc("/icon-192.png", handlePWAIcon192)
	mux.HandleFunc("/icon-512.png", handlePWAIcon512)
	mux.HandleFunc("/pwa-ca.crt", handlePWACA)
	mux.HandleFunc("/api/sessions", handleSessions)
	mux.HandleFunc("/api/feed", handleFeed)
	mux.HandleFunc("/api/image", handleImage)
	mux.HandleFunc("/api/send", handleSend)
	mux.HandleFunc("/api/answer", handleAnswer)
	mux.HandleFunc("/api/permission", handlePermission)
	mux.HandleFunc("/api/rename", handleRename)
	mux.HandleFunc("/api/models", handleModels)
	mux.HandleFunc("/api/model", handleSetModel)
	mux.HandleFunc("/api/mode", handleSetPermissionMode)
	mux.HandleFunc("/api/stop", handleStop)
	return requireAccessKey(mux)
}

func handlePage(response http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/" {
		http.NotFound(response, request)
		return
	}
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(response, pageHTML)
}

func handleSessions(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	sessions := loadSessions()
	for index := range sessions {
		sessions[index].Project = projectLabel(sessions[index].Cwd)
		history, readErr := readFeed(sessions[index].Pid)
		if readErr != nil {
			continue
		}
		sessions[index].LastActivity = history.LastActivity
		sessions[index].DialogAt = history.DialogAt
		sessions[index].Pending = len(history.Pending)
		sessions[index].Activity = history.Activity
	}
	sessions = mergeArchiveIntoSessions(sessions, feedArchiveCatalog())
	sortSessionsByDialog(sessions)
	writeJSON(response, sessions)
}

func sortSessionsByDialog(sessions []sessionMap) {
	sort.SliceStable(sessions, func(leftIndex int, rightIndex int) bool {
		return sessionListTime(sessions[leftIndex]) > sessionListTime(sessions[rightIndex])
	})
}

func sessionListTime(session sessionMap) int64 {
	if session.DialogAt > 0 {
		return session.DialogAt
	}
	return session.StartedAt * 1000
}

func projectLabel(workingDirectory string) string {
	cleaned := strings.TrimSpace(workingDirectory)
	if cleaned == "" {
		return "Без проекта"
	}
	normalized := strings.ReplaceAll(cleaned, `\`, "/")
	trimmed := strings.TrimRight(normalized, "/")
	if trimmed == "" || (len(trimmed) == 2 && trimmed[1] == ':') {
		return cleaned
	}
	baseName := filepath.Base(trimmed)
	if baseName == "." || baseName == "/" || baseName == "" || baseName == string(filepath.Separator) {
		return cleaned
	}
	return baseName
}

func handleFeed(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	beforeRaw := strings.TrimSpace(request.URL.Query().Get("before"))
	if key := strings.TrimSpace(request.URL.Query().Get("key")); key != "" {
		if !archiveKeyPattern.MatchString(key) {
			http.Error(response, "key", http.StatusBadRequest)
			return
		}
		handleArchiveFeed(response, request, key, beforeRaw)
		return
	}
	processID, parseErr := strconv.Atoi(request.URL.Query().Get("pid"))
	if parseErr != nil || processID <= 0 {
		http.Error(response, "pid", http.StatusBadRequest)
		return
	}
	if beforeRaw != "" {
		handleLiveFeedPage(response, processID, beforeRaw)
		return
	}
	history, readErr := readFeed(processID)
	if readErr != nil {
		http.Error(response, readErr.Error(), http.StatusInternalServerError)
		return
	}
	renderFeedHTML(&history)
	writeJSON(response, history)
}

// handleLiveFeedPage отдает более раннюю страницу транскрипта живой сессии:
// только элементы ленты, без pending/jobs — они живут в последней странице.
func handleLiveFeedPage(response http.ResponseWriter, processID int, beforeRaw string) {
	sessionID := readMappedSessionID(processID)
	if sessionID == "" {
		http.Error(response, "session not mapped", http.StatusNotFound)
		return
	}
	transcriptPath := findTranscriptPath(sessionID)
	if transcriptPath == "" {
		http.Error(response, "transcript not found", http.StatusNotFound)
		return
	}
	cursor, cursorErr := parseFeedCursor(beforeRaw, transcriptPath)
	if cursorErr != nil {
		if cursorErr == errInvalidFeedCursor {
			http.Error(response, "before", http.StatusBadRequest)
			return
		}
		http.Error(response, cursorErr.Error(), http.StatusInternalServerError)
		return
	}
	page, readErr := readTranscriptPage(transcriptPath, cursor)
	if readErr != nil {
		http.Error(response, readErr.Error(), http.StatusInternalServerError)
		return
	}
	registerFeedImages(&page, liveImageScope(processID))
	renderFeedHTML(&page)
	writeJSON(response, page)
}

func renderFeedHTML(page *feedPage) {
	for index := range page.Items {
		if page.Items[index].Kind == "message" || page.Items[index].Kind == "task_result" {
			page.Items[index].HTML = renderMarkdownHTML(page.Items[index].Text)
		}
	}
}

func handleSend(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid         int                  `json:"pid"`
		Text        string               `json:"text"`
		Attachments []incomingAttachment `json:"attachments"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, maxSendBodyBytes)
	decodeErr := json.NewDecoder(request.Body).Decode(&body)
	if decodeErr != nil || body.Pid <= 0 || (strings.TrimSpace(body.Text) == "" && len(body.Attachments) == 0) {
		http.Error(response, "pid, text or attachments", http.StatusBadRequest)
		return
	}
	session, found := findSession(body.Pid)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	content, contentErr := buildUserMessageContent(body.Text, body.Attachments, filepath.Join(logDir, "attachments", strconv.Itoa(body.Pid)))
	if contentErr != nil {
		http.Error(response, contentErr.Error(), http.StatusBadRequest)
		return
	}
	frame := map[string]any{
		"type": "user",
		"message": map[string]any{
			"role":    "user",
			"content": content,
		},
	}
	if injectErr := injectFrame(session, frame); injectErr != nil {
		http.Error(response, injectErr.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{"ok": true, "pid": session.Pid})
}

func handleAnswer(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid       int               `json:"pid"`
		RequestID string            `json:"requestId"`
		Answers   map[string]string `json:"answers"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, 1024*1024)
	if json.NewDecoder(request.Body).Decode(&body) != nil || body.Pid <= 0 || body.RequestID == "" {
		http.Error(response, "pid, requestId and answers", http.StatusBadRequest)
		return
	}
	session, found := findSession(body.Pid)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	history, readErr := readFeed(body.Pid)
	if readErr != nil {
		http.Error(response, readErr.Error(), http.StatusInternalServerError)
		return
	}
	var pendingQuestion *feedItem
	for index := range history.Pending {
		if history.Pending[index].RequestID == body.RequestID {
			pendingQuestion = &history.Pending[index]
			break
		}
	}
	if pendingQuestion == nil {
		http.Error(response, "question already answered or expired", http.StatusConflict)
		return
	}
	frame, buildErr := buildAnswerFrame(*pendingQuestion, body.Answers)
	if buildErr != nil {
		http.Error(response, buildErr.Error(), http.StatusBadRequest)
		return
	}
	if injectErr := injectFrame(session, frame); injectErr != nil {
		http.Error(response, injectErr.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{"ok": true, "pid": session.Pid, "requestId": body.RequestID})
}

func injectFrame(session sessionMap, frame map[string]any) error {
	encoded, marshalErr := json.Marshal(frame)
	if marshalErr != nil {
		return marshalErr
	}
	if len(encoded) >= maxInjectFrameBytes {
		return fmt.Errorf("сообщение больше 1 МиБ для текущей сессии; сократите текст или вложения")
	}
	connection, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", session.Port), 3*time.Second)
	if dialErr != nil {
		return dialErr
	}
	defer connection.Close()
	if deadlineErr := connection.SetDeadline(time.Now().Add(3 * time.Second)); deadlineErr != nil {
		return deadlineErr
	}
	payload := append(encoded, byte(10))
	writtenBytes := 0
	for writtenBytes < len(payload) {
		writeCount, writeErr := connection.Write(payload[writtenBytes:])
		if writeErr != nil {
			return writeErr
		}
		writtenBytes += writeCount
	}
	return nil
}

func writeJSON(response http.ResponseWriter, payload any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(response).Encode(payload)
}

func loadSessions() []sessionMap {
	sessions := []sessionMap{}
	seenPorts := map[int]bool{}
	sessions = append(sessions, readMapDirectory(mapDir, seenPorts)...)
	sort.Slice(sessions, func(left, right int) bool {
		return sessions[left].StartedAt > sessions[right].StartedAt
	})
	return sessions
}

func readMapDirectory(directory string, seenPorts map[int]bool) []sessionMap {
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		return nil
	}
	sessions := []sessionMap{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		mapPath := filepath.Join(directory, entry.Name())
		rawMap, fileErr := os.ReadFile(mapPath)
		if fileErr != nil {
			continue
		}
		var session sessionMap
		if json.Unmarshal(rawMap, &session) != nil || session.Port == 0 || seenPorts[session.Port] {
			continue
		}
		probe, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", session.Port), 800*time.Millisecond)
		if dialErr != nil {
			if !processAlive(session.Pid) {
				os.Remove(mapPath)
			}
			continue
		}
		probe.Close()
		seenPorts[session.Port] = true
		sessions = append(sessions, session)
	}
	return sessions
}

func findSession(processID int) (sessionMap, bool) {
	for _, session := range loadSessions() {
		if session.Pid == processID {
			return session, true
		}
	}
	return sessionMap{}, false
}
