package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadTranscriptMessagesMarksCompactSummary(testingT *testing.T) {
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	transcript := "" +
		`{"type":"user","uuid":"compact-1","timestamp":"2026-10-17T12:00:00Z","isCompactSummary":true,"message":{"role":"user","content":"This session is being continued from a previous conversation.\n\nSummary of earlier work"}}` + "\n" +
		`{"type":"user","uuid":"user-1","timestamp":"2026-10-17T12:01:00Z","message":{"role":"user","content":[{"type":"text","text":"Обычное сообщение"}]}}` + "\n"
	if writeErr := os.WriteFile(transcriptPath, []byte(transcript), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	items, readErr := readTranscriptMessages(transcriptPath)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	if len(items) != 2 {
		testingT.Fatalf("unexpected transcript items: %#v", items)
	}
	if items[0].Kind != "compact" || !strings.Contains(items[0].Title, "Compact") || !strings.Contains(items[0].Text, "Summary of earlier work") {
		testingT.Fatalf("compact summary was not converted to a collapsed block: %#v", items[0])
	}
	if items[1].Kind != "message" || items[1].Text != "Обычное сообщение" {
		testingT.Fatalf("regular user message must remain a message: %#v", items[1])
	}
}

func TestReadTranscriptMessagesConvertsTaskNotification(testingT *testing.T) {
	notificationLine, marshalErr := json.Marshal(map[string]any{
		"type": "user", "uuid": "notification-1", "timestamp": "2026-10-18T18:20:00Z",
		"message": map[string]any{"role": "user", "content": taskNotificationEnvelope},
	})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	blockNotificationLine, marshalErr := json.Marshal(map[string]any{
		"type": "user", "uuid": "notification-2", "timestamp": "2026-10-18T18:25:00Z",
		"message": map[string]any{"role": "user", "content": []map[string]any{{"type": "text", "text": taskNotificationBody}}},
	})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	assistantQuoteLine, marshalErr := json.Marshal(map[string]any{
		"type": "assistant", "uuid": "assistant-quote", "timestamp": "2026-10-18T18:26:00Z",
		"message": map[string]any{"role": "assistant", "content": []map[string]any{{"type": "text", "text": "Пример конверта:\n" + taskNotificationBody}}},
	})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	malformedLine, marshalErr := json.Marshal(map[string]any{
		"type": "user", "uuid": "notification-broken", "timestamp": "2026-10-18T18:27:00Z",
		"message": map[string]any{"role": "user", "content": strings.Replace(taskNotificationBody, "</task-notification>", "", 1)},
	})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	transcript := string(notificationLine) + "\n" + string(blockNotificationLine) + "\n" + string(assistantQuoteLine) + "\n" + string(malformedLine) + "\n"
	if writeErr := os.WriteFile(transcriptPath, []byte(transcript), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	items, readErr := readTranscriptMessages(transcriptPath)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	if len(items) != 4 {
		testingT.Fatalf("unexpected transcript items: %#v", items)
	}
	for _, item := range items[:2] {
		if item.Kind != "task_result" || item.Role != "user" || item.TaskID != "a86ee3ac65487df86" || item.Title != "Разбор транскрипта Astra" {
			testingT.Fatalf("notification was not converted to a result card: %#v", item)
		}
		if !strings.Contains(item.Text, "**Места:**") || strings.Contains(item.Text, "subagent_tokens") || strings.Contains(item.Text, "task-notification") {
			testingT.Fatalf("card text must be the plain report: %q", item.Text)
		}
	}
	if items[0].Usage == nil || items[0].Usage.TotalTokens != 30601 || items[1].Usage == nil || items[1].Usage.DurationMS != 192643 {
		testingT.Fatalf("usage must follow the envelope: %#v / %#v", items[0].Usage, items[1].Usage)
	}
	rendered := renderMarkdownHTML(items[0].Text)
	if strings.Contains(rendered, "script") || !strings.Contains(rendered, "<strong>Места:</strong>") {
		testingT.Fatalf("report markdown must render sanitized: %q", rendered)
	}
	if items[2].Kind != "message" || items[2].Role != "assistant" || !strings.Contains(items[2].Text, "<task-notification>") {
		testingT.Fatalf("assistant quote must stay an ordinary message: %#v", items[2])
	}
	if items[3].Kind != "message" || !strings.Contains(items[3].Text, "<task-notification>") {
		testingT.Fatalf("malformed notification must keep the original text: %#v", items[3])
	}
}
