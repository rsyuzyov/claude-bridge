package main

import (
	"encoding/json"
	"net/http"
)

func handleStop(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid int `json:"pid"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, 64*1024)
	if json.NewDecoder(request.Body).Decode(&body) != nil || body.Pid <= 0 {
		http.Error(response, "pid", http.StatusBadRequest)
		return
	}
	session, found := findSession(body.Pid)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	frame, _, buildErr := buildInterruptFrame()
	if buildErr != nil {
		http.Error(response, buildErr.Error(), http.StatusInternalServerError)
		return
	}
	if injectErr := injectFrame(session, frame); injectErr != nil {
		http.Error(response, injectErr.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{"ok": true, "pid": session.Pid})
}

func buildInterruptFrame() (map[string]any, string, error) {
	requestID, identifierErr := newControlRequestID()
	if identifierErr != nil {
		return nil, "", identifierErr
	}
	frame := map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request": map[string]any{
			"subtype": "interrupt",
			"reason":  "remote-cancel",
		},
	}
	return frame, requestID, nil
}
