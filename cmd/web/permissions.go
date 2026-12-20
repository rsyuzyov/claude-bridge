package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func buildPermissionFrame(item feedItem, behavior string) (map[string]any, error) {
	if item.Kind != "permission" || item.RequestID == "" || item.ToolUseID == "" || item.Answered || !item.live {
		return nil, fmt.Errorf("permission request is incomplete or expired")
	}
	payload := map[string]any{"behavior": behavior, "toolUseID": item.ToolUseID}
	switch behavior {
	case "allow":
		if item.originalInput == nil {
			return nil, fmt.Errorf("original tool input is unavailable")
		}
		payload["updatedInput"] = item.originalInput
		payload["updatedPermissions"] = []any{}
	case "deny":
		payload["message"] = "Запрос отклонен с телефона / браузера."
		payload["interrupt"] = false
	default:
		return nil, fmt.Errorf("behavior must be allow or deny")
	}
	return map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": item.RequestID,
			"response":   payload,
		},
	}, nil
}

func handlePermission(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid       int    `json:"pid"`
		RequestID string `json:"requestId"`
		Behavior  string `json:"behavior"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, 4096)
	if json.NewDecoder(request.Body).Decode(&body) != nil || body.Pid <= 0 || body.RequestID == "" {
		http.Error(response, "pid, requestId and behavior", http.StatusBadRequest)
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
	for _, pending := range history.Pending {
		if pending.RequestID != body.RequestID || pending.Kind != "permission" {
			continue
		}
		frame, buildErr := buildPermissionFrame(pending, body.Behavior)
		if buildErr != nil {
			http.Error(response, buildErr.Error(), http.StatusBadRequest)
			return
		}
		if injectErr := injectFrame(session, frame); injectErr != nil {
			http.Error(response, injectErr.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(response, map[string]any{"ok": true, "pid": session.Pid, "requestId": body.RequestID})
		return
	}
	http.Error(response, "permission already answered or expired", http.StatusConflict)
}
