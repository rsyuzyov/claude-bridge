package main

import (
	"strings"
	"testing"
)

func TestParseHistoryIncludesThinkingMessageAndToolResult(testingT *testing.T) {
	var logText strings.Builder
	assistantFrame := `{"type":"assistant","uuid":"assistant-blocks","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Сначала проверю проект"},{"type":"text","text":"Запускаю проверку"},{"type":"tool_use","id":"tool-power-shell","name":"PowerShell","input":{"description":"Проверить проект","command":"go test ./..."}}]}}`
	resultFrame := `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool-power-shell","content":"PASS"}]}}`
	logText.WriteString(teeLine(testingT, "out", 10000, assistantFrame+"\n"))
	logText.WriteString(teeLine(testingT, "out", 10001, resultFrame+"\n"))

	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Items) != 3 {
		testingT.Fatalf("expected thinking, message and tool, got %#v", page.Items)
	}
	if page.Items[0].Kind != "thinking" || page.Items[0].Text != "Сначала проверю проект" {
		testingT.Fatalf("unexpected thinking block: %#v", page.Items[0])
	}
	if page.Items[1].Kind != "message" || page.Items[1].Text != "Запускаю проверку" {
		testingT.Fatalf("unexpected message block: %#v", page.Items[1])
	}
	toolItem := page.Items[2]
	if toolItem.Kind != "tool" || toolItem.Title != "PowerShell Проверить проект" || toolItem.Command != "go test ./..." || toolItem.Text != "PASS" {
		testingT.Fatalf("tool result was not attached: %#v", toolItem)
	}
}

func TestAppendTranscriptItemsKeepsDistinctBlocksWithSameUUID(testingT *testing.T) {
	page := feedPage{Items: []feedItem{}, Pending: []feedItem{}}
	merged := appendTranscriptItems(page, []feedItem{
		{ID: "transcript-1", Kind: "thinking", Text: "Размышление", At: 1000, sourceUUID: "shared-assistant-uuid"},
		{ID: "transcript-2", Kind: "message", Role: "assistant", Text: "Ответ", At: 1000, sourceUUID: "shared-assistant-uuid"},
	})
	if len(merged.Items) != 2 {
		testingT.Fatalf("blocks from one assistant frame were deduplicated: %#v", merged.Items)
	}
}

func TestAppendTranscriptItemsMergesToolDetailsWithoutDuplicate(testingT *testing.T) {
	page := feedPage{Items: []feedItem{
		{ID: "event-1", Kind: "tool", Title: "Read file", Command: "C:\\project\\file.go", ToolUseID: "tool-read", At: 1000},
	}, Pending: []feedItem{}}
	merged := appendTranscriptItems(page, []feedItem{
		{ID: "transcript-1", Kind: "tool", Title: "Read file", Text: "содержимое", ToolUseID: "tool-read", At: 1000},
	})
	if len(merged.Items) != 1 || merged.Items[0].Text != "содержимое" || merged.Items[0].Command != "C:\\project\\file.go" {
		testingT.Fatalf("tool details were not merged: %#v", merged.Items)
	}
}
