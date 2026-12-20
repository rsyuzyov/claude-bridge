package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPermissionModeSurvivesLargeQuietGap(testingT *testing.T) {
	teePath := filepath.Join(testingT.TempDir(), "session-1-1.jsonl")
	logText := teeLine(testingT, "out", 1, `{"type":"system","subtype":"init","permissionMode":"plan"}`+"\n") +
		strings.Repeat(teeLine(testingT, "out", 2, `{"type":"system","subtype":"status","status":null}`+"\n"), 20000)
	if writeErr := os.WriteFile(teePath, []byte(logText), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	if mode := latestPermissionMode(teePath); mode != "plan" {
		testingT.Fatalf("old but current mode lost: %q", mode)
	}
	appended := logText + teeLine(testingT, "out", 3, `{"type":"control_response","response":{"subtype":"success","response":{"mode":"manual"}}}`+"\n")
	if writeErr := os.WriteFile(teePath, []byte(appended), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	if mode := latestPermissionMode(teePath); mode != "manual" {
		testingT.Fatalf("appended mode ignored: %q", mode)
	}
	if writeErr := os.WriteFile(teePath, []byte(teeLine(testingT, "out", 4, `{"type":"system","subtype":"init","permissionMode":"acceptEdits"}`+"\n")), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	if mode := latestPermissionMode(teePath); mode != "acceptEdits" {
		testingT.Fatalf("truncated file kept old mode: %q", mode)
	}
}

func TestBuildPermissionModeFrameUsesConfirmedProtocol(testingT *testing.T) {
	for _, mode := range []string{"manual", "plan", "acceptEdits"} {
		frame, requestID, buildErr := buildPermissionModeFrame(mode)
		if buildErr != nil || requestID == "" {
			testingT.Fatalf("cannot build %s frame: %v", mode, buildErr)
		}
		encoded, marshalErr := json.Marshal(frame)
		if marshalErr != nil {
			testingT.Fatal(marshalErr)
		}
		var envelope struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype string `json:"subtype"`
				Mode    string `json:"mode"`
			} `json:"request"`
		}
		if json.Unmarshal(encoded, &envelope) != nil || envelope.Type != "control_request" || envelope.RequestID != requestID || envelope.Request.Subtype != "set_permission_mode" || envelope.Request.Mode != mode {
			testingT.Fatalf("wrong mode frame: %s", encoded)
		}
	}
	for _, unsupportedMode := range []string{"", "bypassPermissions", "auto", "dontAsk", "invalid"} {
		if _, _, buildErr := buildPermissionModeFrame(unsupportedMode); buildErr == nil {
			testingT.Fatalf("unsupported mode accepted: %q", unsupportedMode)
		}
	}
}

func TestParseHistoryTracksPermissionMode(testingT *testing.T) {
	logText := teeLine(testingT, "out", 1, `{"type":"system","subtype":"init","permissionMode":"manual"}`+"\n") +
		teeLine(testingT, "out", 2, `{"type":"system","subtype":"status","status":null,"permissionMode":"plan"}`+"\n")
	page, parseErr := parseHistory(strings.NewReader(logText))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	encoded, marshalErr := json.Marshal(page)
	if marshalErr != nil || !strings.Contains(string(encoded), `"permissionMode":"plan"`) {
		testingT.Fatalf("latest mode not exposed: %s %v", encoded, marshalErr)
	}
	if page.Activity != "" {
		testingT.Fatalf("mode update must not claim the worker is busy: %q", page.Activity)
	}
}

func TestParseHistoryPermissionModeFromSuccessfulAck(testingT *testing.T) {
	logText := teeLine(testingT, "out", 1, `{"type":"control_response","response":{"subtype":"success","request_id":"mode-1","response":{"mode":"manual"}}}`+"\n")
	page, parseErr := parseHistory(strings.NewReader(logText))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	encoded, marshalErr := json.Marshal(page)
	if marshalErr != nil || !strings.Contains(string(encoded), `"permissionMode":"manual"`) {
		testingT.Fatalf("acknowledged mode not exposed: %s %v", encoded, marshalErr)
	}
}

func TestParseHistoryDoesNotAssumeRequestedOrOldMode(testingT *testing.T) {
	oldTee := teeLine(testingT, "out", 1, `{"type":"system","subtype":"status","permissionMode":"plan"}`+"\n")
	currentTee := teeLine(testingT, "in", 2, `{"type":"control_request","request_id":"mode-2","request":{"subtype":"set_permission_mode","mode":"acceptEdits"}}`+"\n") +
		teeLine(testingT, "out", 3, `{"type":"control_response","response":{"subtype":"error","request_id":"mode-2","response":{"mode":"acceptEdits"}}}`+"\n")
	page, parseErr := parseHistory(strings.NewReader(oldTee), strings.NewReader(currentTee))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	encoded, marshalErr := json.Marshal(page)
	if marshalErr != nil || strings.Contains(string(encoded), `"permissionMode":`) {
		testingT.Fatalf("unconfirmed mode exposed: %s %v", encoded, marshalErr)
	}
}
