package main

import (
	"encoding/json"
	"testing"
)

func TestBuildRenameFrameUsesStreamJSONProtocol(testingT *testing.T) {
	session := sessionMap{SessionID: "0398fdfa-83b1-43b9-9ae0-80218ec432b4"}
	frame, requestID, buildErr := buildRenameFrame(session, "  Новый заголовок  ")
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	encoded, marshalErr := json.Marshal(frame)
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	var decoded struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Request   struct {
			Subtype   string `json:"subtype"`
			Title     string `json:"title"`
			Source    string `json:"source"`
			SessionID string `json:"session_id"`
		} `json:"request"`
	}
	if json.Unmarshal(encoded, &decoded) != nil {
		testingT.Fatalf("cannot decode rename frame: %s", encoded)
	}
	if decoded.Type != "control_request" || decoded.RequestID == "" || decoded.RequestID != requestID {
		testingT.Fatalf("wrong envelope: %s", encoded)
	}
	if decoded.Request.Subtype != "rename_session" || decoded.Request.Title != "Новый заголовок" {
		testingT.Fatalf("wrong rename payload: %s", encoded)
	}
	if decoded.Request.Source != "remote" || decoded.Request.SessionID != session.SessionID {
		testingT.Fatalf("wrong rename routing: %s", encoded)
	}
}

func TestBuildRenameFrameRequiresSessionID(testingT *testing.T) {
	if _, _, buildErr := buildRenameFrame(sessionMap{}, "Заголовок"); buildErr == nil {
		testingT.Fatal("expected missing session id error")
	}
}
