package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func permissionModeFromFrame(frame streamFrame) string {
	if frame.Type == "system" && (frame.Subtype == "init" || frame.Subtype == "status") {
		return strings.TrimSpace(frame.PermissionMode)
	}
	if frame.Type == "control_response" && frame.Response.Subtype == "success" {
		var payload struct {
			Mode string `json:"mode"`
		}
		if json.Unmarshal(frame.Response.Payload, &payload) == nil {
			return strings.TrimSpace(payload.Mode)
		}
	}
	return ""
}

func buildPermissionModeFrame(mode string) (map[string]any, string, error) {
	// Имена подтверждены --help установленного CLI. Режимы auto/dontAsk/bypass
	// здесь не включаем: это не разовое подтверждение запроса.
	if mode != "manual" && mode != "plan" && mode != "acceptEdits" {
		return nil, "", fmt.Errorf("supported modes: manual, plan, acceptEdits")
	}
	requestID, requestErr := newControlRequestID()
	if requestErr != nil {
		return nil, "", requestErr
	}
	return map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request":    map[string]any{"subtype": "set_permission_mode", "mode": mode},
	}, requestID, nil
}

func handleSetPermissionMode(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid  int    `json:"pid"`
		Mode string `json:"mode"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4096)
	if json.NewDecoder(request.Body).Decode(&body) != nil || body.Pid <= 0 {
		http.Error(response, "pid and mode", http.StatusBadRequest)
		return
	}
	frame, requestID, buildErr := buildPermissionModeFrame(body.Mode)
	if buildErr != nil {
		http.Error(response, buildErr.Error(), http.StatusBadRequest)
		return
	}
	session, found := findSession(body.Pid)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	cursor := captureTeeCursor(session.Pid)
	if injectErr := injectFrame(session, frame); injectErr != nil {
		http.Error(response, injectErr.Error(), http.StatusBadGateway)
		return
	}
	answer, waitErr := waitForControlAnswer(session.Pid, requestID, cursor, modelAnswerTimeout)
	if waitErr != nil {
		http.Error(response, waitErr.Error(), http.StatusBadGateway)
		return
	}
	if failure := answer.failure(); failure != nil {
		http.Error(response, failure.Error(), http.StatusBadGateway)
		return
	}
	var payload struct {
		Mode string `json:"mode"`
	}
	if json.Unmarshal(answer.Payload, &payload) != nil || payload.Mode == "" {
		http.Error(response, "session did not confirm permission mode", http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{"ok": true, "pid": session.Pid, "mode": payload.Mode})
}
