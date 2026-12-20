package main

import (
	"encoding/json"
	"testing"
)

func TestBuildInterruptFrameCancelsFromPhone(testingT *testing.T) {
	frame, requestID, buildErr := buildInterruptFrame()
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	encoded, marshalErr := json.Marshal(frame)
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	var decoded struct {
		Type      string         `json:"type"`
		RequestID string         `json:"request_id"`
		Request   map[string]any `json:"request"`
	}
	if json.Unmarshal(encoded, &decoded) != nil {
		testingT.Fatalf("cannot decode interrupt frame: %s", encoded)
	}
	if decoded.Type != "control_request" || decoded.RequestID != requestID {
		testingT.Fatalf("wrong envelope: %s", encoded)
	}
	if decoded.Request["subtype"] != "interrupt" || decoded.Request["reason"] != "remote-cancel" {
		testingT.Fatalf("wrong interrupt payload: %s", encoded)
	}
	if _, present := decoded.Request["cancel_queued"]; present {
		testingT.Fatal("stop must not clear the queue")
	}
}
