package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildListModelsFrameAsksWorkerCatalog(testingT *testing.T) {
	frame, requestID, buildErr := buildListModelsFrame()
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
			Subtype              string `json:"subtype"`
			SystemPrompt         string `json:"system_prompt"`
			OnlyIfModelIsCurrent *bool  `json:"only_if_model_is_current"`
		} `json:"request"`
	}
	if json.Unmarshal(encoded, &decoded) != nil {
		testingT.Fatalf("cannot decode list frame: %s", encoded)
	}
	if decoded.Type != "control_request" || decoded.RequestID != requestID || decoded.Request.Subtype != "list_models" {
		testingT.Fatalf("wrong list frame: %s", encoded)
	}
	if decoded.Request.SystemPrompt != "" || decoded.Request.OnlyIfModelIsCurrent != nil {
		testingT.Fatalf("list frame must not send internal fields: %s", encoded)
	}
	if strings.Contains(string(encoded), "system_prompt") || strings.Contains(string(encoded), "only_if_model_is_current") {
		testingT.Fatalf("internal keys leaked: %s", encoded)
	}
}

func TestBuildSetModelFrameSendsOnlyModel(testingT *testing.T) {
	frame, requestID, buildErr := buildSetModelFrame("  sonnet  ")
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
		testingT.Fatalf("cannot decode set frame: %s", encoded)
	}
	if decoded.Type != "control_request" || decoded.RequestID != requestID {
		testingT.Fatalf("wrong envelope: %s", encoded)
	}
	if decoded.Request["subtype"] != "set_model" || decoded.Request["model"] != "sonnet" {
		testingT.Fatalf("wrong set payload: %s", encoded)
	}
	if _, present := decoded.Request["system_prompt"]; present {
		testingT.Fatal("system_prompt must not be sent")
	}
	if _, present := decoded.Request["only_if_model_is_current"]; present {
		testingT.Fatal("only_if_model_is_current must not be sent")
	}
}

func TestBuildSetModelFrameKeepsDefaultToken(testingT *testing.T) {
	frame, _, buildErr := buildSetModelFrame("default")
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	encoded, marshalErr := json.Marshal(frame)
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	if !strings.Contains(string(encoded), `"model":"default"`) {
		testingT.Fatalf("default must be sent explicitly: %s", encoded)
	}
}

func TestBuildSetModelFrameRejectsBlankName(testingT *testing.T) {
	if _, _, buildErr := buildSetModelFrame("   "); buildErr == nil {
		testingT.Fatal("expected blank model error")
	}
}

func TestControlAnswerFromTeeReadsMatchingResponse(testingT *testing.T) {
	catalog := `{"type":"control_response","response":{"subtype":"success","request_id":"request-model","response":{"models":[{"value":"sonnet","displayName":"Sonnet","description":"Быстрая","disabled":false},{"value":"old","displayName":"Old","description":"Недоступна","disabled":true}]}}}`
	other := `{"type":"control_response","response":{"subtype":"success","request_id":"other","response":{"models":[]}}}`
	teeText := teeLine(testingT, "inject", 1, `{"type":"control_request","request_id":"request-model"}`) +
		teeLine(testingT, "out", 2, other+"\n"+catalog+"\n")
	answer, found := controlAnswerFromTee(teeText, "request-model")
	if !found {
		testingT.Fatal("expected matching control_response")
	}
	if failure := answer.failure(); failure != nil {
		testingT.Fatal(failure)
	}
	models, parseErr := parseModelCatalog(answer.Payload)
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(models) != 2 || models[0].Value != "sonnet" || models[0].DisplayName != "Sonnet" || models[1].Disabled != true {
		testingT.Fatalf("unexpected catalog: %+v", models)
	}
}

func TestControlAnswerFromTeeJoinsSplitChunks(testingT *testing.T) {
	responseLine := `{"type":"control_response","response":{"subtype":"error","request_id":"request-split","error":"Модель недоступна","error_code":"restricted_by_org"}}`
	cut := len(responseLine) / 2
	teeText := teeLine(testingT, "out", 1, responseLine[:cut]) +
		teeLine(testingT, "out", 2, responseLine[cut:]+"\n")
	answer, found := controlAnswerFromTee(teeText, "request-split")
	if !found {
		testingT.Fatal("expected joined error response")
	}
	failure := answer.failure()
	if failure == nil || failure.Error() != "Модель недоступна" {
		testingT.Fatalf("unexpected failure: %v", failure)
	}
}

func TestControlAnswerFromTeeIgnoresPartialTrailingLine(testingT *testing.T) {
	partial := teeLine(testingT, "out", 1, `{"type":"control_response","response":{"subtype":"success","request_id":"request-partial"`)
	partial = strings.TrimSuffix(partial, "\n")
	if _, found := controlAnswerFromTee(partial, "request-partial"); found {
		testingT.Fatal("partial line must wait for the rest")
	}
}

func TestCurrentCatalogValueMatchesShortReplyName(testingT *testing.T) {
	models := []modelOption{
		{Value: "default", ResolvedModel: "ccs-claude-kimi--k3[1m]", DisplayName: "Default (recommended)"},
		{Value: "ccs-claude-xai--grok-4.7[1M]", ResolvedModel: "ccs-claude-xai--grok-4.7[1m]", DisplayName: "grok-4.7（xAI (Grok)）"},
	}
	if matched := currentCatalogValue(models, "grok-4.7"); matched != "ccs-claude-xai--grok-4.7[1M]" {
		testingT.Fatalf("short name matched %q", matched)
	}
	if matched := currentCatalogValue(models, "ccs-claude-xai--grok-4.7[1m]"); matched != "ccs-claude-xai--grok-4.7[1M]" {
		testingT.Fatalf("resolved id matched %q", matched)
	}
	if matched := currentCatalogValue(models, "grok-4"); matched == "ccs-claude-xai--grok-4.7[1M]" {
		testingT.Fatal("shorter prefix must not select grok-4.7")
	}
}

func TestSelectedModelFollowsLaterSwitchNotLastReply(testingT *testing.T) {
	panelSwitch := `{"type":"control_request","request_id":"panel-1","request":{"subtype":"apply_flag_settings","settings":{"model":"ccs-claude-openai--gpt-6.1-sol"}}}`
	phoneSwitch := `{"type":"control_request","request_id":"phone-1","request":{"subtype":"set_model","model":"ccs-claude-xai--grok-4.7[1M]"}}`
	assistantReply := `{"type":"assistant","message":{"role":"assistant","model":"gpt-6.1-sol","content":[]}}`
	teeText := teeLine(testingT, "out", 1, assistantReply+"\n") +
		teeLine(testingT, "in", 2, panelSwitch+"\n") +
		teeLine(testingT, "inject", 3, phoneSwitch+"\n")
	if selected := selectedModelFromTee(teeText); selected != "ccs-claude-xai--grok-4.7[1M]" {
		testingT.Fatalf("phone switch must win over the previous reply, got %q", selected)
	}
	panelAfterPhone := teeText + teeLine(testingT, "in", 4, panelSwitch+"\n")
	if selected := selectedModelFromTee(panelAfterPhone); selected != "ccs-claude-openai--gpt-6.1-sol" {
		testingT.Fatalf("later panel switch must win, got %q", selected)
	}
}

func TestLatestAssistantModelUsesLastReply(testingT *testing.T) {
	teePath := filepath.Join(testingT.TempDir(), "session-1-1.jsonl")
	teeText := teeLine(testingT, "out", 1, `{"type":"assistant","message":{"role":"assistant","model":"claude-sonnet-5","content":[]}}`+"\n") +
		teeLine(testingT, "out", 2, `{"type":"assistant","message":{"role":"assistant","model":"claude-opus-5","content":[]}}`+"\n")
	if writeErr := os.WriteFile(teePath, []byte(teeText), 0o644); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	if modelName := latestAssistantModel(teePath); modelName != "claude-opus-5" {
		testingT.Fatalf("last model = %q", modelName)
	}
}
