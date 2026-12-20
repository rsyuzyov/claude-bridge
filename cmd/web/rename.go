package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func handleRename(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid   int    `json:"pid"`
		Title string `json:"title"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, 1024*1024)
	if json.NewDecoder(request.Body).Decode(&body) != nil || body.Pid <= 0 || strings.TrimSpace(body.Title) == "" {
		http.Error(response, "pid and title", http.StatusBadRequest)
		return
	}
	session, found := findSession(body.Pid)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	frame, requestID, buildErr := buildRenameFrame(session, body.Title)
	if buildErr != nil {
		http.Error(response, buildErr.Error(), http.StatusConflict)
		return
	}
	if injectErr := injectFrame(session, frame); injectErr != nil {
		http.Error(response, injectErr.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{"ok": true, "pid": session.Pid, "requestId": requestID, "title": strings.TrimSpace(body.Title)})
}

func buildRenameFrame(session sessionMap, title string) (map[string]any, string, error) {
	if strings.TrimSpace(session.SessionID) == "" {
		return nil, "", errors.New("session id is not ready")
	}
	requestID, identifierErr := newControlRequestID()
	if identifierErr != nil {
		return nil, "", identifierErr
	}
	frame := map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request": map[string]any{
			"subtype":    "rename_session",
			"title":      strings.TrimSpace(title),
			"source":     "remote",
			"session_id": session.SessionID,
		},
	}
	return frame, requestID, nil
}

func newControlRequestID() (string, error) {
	identifierBytes := make([]byte, 16)
	if _, readErr := rand.Read(identifierBytes); readErr != nil {
		return "", fmt.Errorf("create request id: %w", readErr)
	}
	identifierBytes[6] = identifierBytes[6]&0x0f | 0x40
	identifierBytes[8] = identifierBytes[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", identifierBytes[0:4], identifierBytes[4:6], identifierBytes[6:8], identifierBytes[8:10], identifierBytes[10:16]), nil
}
