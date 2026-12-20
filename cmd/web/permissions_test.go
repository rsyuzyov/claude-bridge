package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const skillPermissionFrame = `{"type":"control_request","request_id":"skill-permission","request":{"subtype":"can_use_tool","tool_name":"Skill","tool_use_id":"skill-tool","input":{"skill":"claude-api","args":""}}}`

func TestParseHistoryIncludesToolPermissions(testingT *testing.T) {
	logText := teeLine(testingT, "out", 1000, skillPermissionFrame+"\n")
	page, parseErr := parseHistory(strings.NewReader(logText))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 1 || page.Pending[0].Kind != "permission" || page.Pending[0].Title != "Skill" {
		testingT.Fatalf("skill permission missing: %#v", page.Pending)
	}
	if !strings.Contains(page.Pending[0].Command, "claude-api") {
		testingT.Fatalf("permission must show its input: %#v", page.Pending[0])
	}
}

func TestParseHistoryResolvesPermissionFromPanel(testingT *testing.T) {
	logText := teeLine(testingT, "out", 1000, skillPermissionFrame+"\n") +
		teeLine(testingT, "in", 1001, `{"type":"control_response","response":{"subtype":"success","request_id":"skill-permission","response":{"behavior":"deny","message":"No"}}}`+"\n")
	page, parseErr := parseHistory(strings.NewReader(logText))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 0 || len(page.Items) != 1 || !page.Items[0].Answered || page.Items[0].Text != "Отклонено" {
		testingT.Fatalf("panel answer not reflected: %#v", page)
	}
}

func TestParseHistoryExpiresCancelledPermission(testingT *testing.T) {
	logText := teeLine(testingT, "out", 1000, skillPermissionFrame+"\n") +
		teeLine(testingT, "out", 1001, `{"type":"control_cancel_request","request_id":"skill-permission"}`+"\n")
	page, parseErr := parseHistory(strings.NewReader(logText))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 0 {
		testingT.Fatalf("cancelled permission must not remain answerable: %#v", page.Pending)
	}
}

func TestParseHistoryOldPermissionIsNotLive(testingT *testing.T) {
	page, parseErr := parseHistory(strings.NewReader(teeLine(testingT, "out", 1000, skillPermissionFrame+"\n")), strings.NewReader(""))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 0 || len(page.Items) != 1 || page.Items[0].Text != "Не отвечено до перезапуска" {
		testingT.Fatalf("old permission revived: %#v", page)
	}
}

func TestBuildPermissionFrameOnlyAllowsOriginalInputOnce(testingT *testing.T) {
	page, parseErr := parseHistory(strings.NewReader(teeLine(testingT, "out", 1000, skillPermissionFrame+"\n")))
	if parseErr != nil || len(page.Pending) != 1 {
		testingT.Fatalf("missing permission: %v %#v", parseErr, page.Pending)
	}
	for _, behavior := range []string{"allow", "deny"} {
		frame, buildErr := buildPermissionFrame(page.Pending[0], behavior)
		if buildErr != nil {
			testingT.Fatal(buildErr)
		}
		encoded, marshalErr := json.Marshal(frame)
		if marshalErr != nil {
			testingT.Fatal(marshalErr)
		}
		var envelope struct {
			Response struct {
				RequestID string `json:"request_id"`
				Payload   struct {
					Behavior           string         `json:"behavior"`
					UpdatedInput       map[string]any `json:"updatedInput"`
					UpdatedPermissions []any          `json:"updatedPermissions"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(encoded, &envelope) != nil || envelope.Response.RequestID != "skill-permission" || envelope.Response.Payload.Behavior != behavior {
			testingT.Fatalf("wrong permission response: %s", encoded)
		}
		if len(envelope.Response.Payload.UpdatedPermissions) != 0 {
			testingT.Fatal("one-shot permission must not change persistent rules")
		}
		if behavior == "allow" && envelope.Response.Payload.UpdatedInput["skill"] != "claude-api" {
			testingT.Fatalf("original input lost: %s", encoded)
		}
	}
	if _, buildErr := buildPermissionFrame(page.Pending[0], "always"); buildErr == nil {
		testingT.Fatal("unsupported permission decision accepted")
	}
	if _, buildErr := buildPermissionFrame(feedItem{Kind: "question", RequestID: "skill-permission", ToolUseID: "skill-tool"}, "allow"); buildErr == nil {
		testingT.Fatal("permission endpoint must not answer question requests")
	}
}
