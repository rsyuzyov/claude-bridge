package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func teeLine(testingT *testing.T, lane string, at int64, rawData string) string {
	testingT.Helper()
	encoded, marshalErr := json.Marshal(teeRecord{Lane: lane, At: at, Data: rawData})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	return string(encoded) + "\n"
}

const askQuestionFrame = `{"type":"control_request","request_id":"request-1","request":{"subtype":"can_use_tool","tool_name":"AskUserQuestion","tool_use_id":"tool-1","input":{"questions":[{"question":"Как продолжить?","header":"Действие","multiSelect":false,"options":[{"label":"Собрать","description":"Собрать проект"},{"label":"Остановиться","description":"Ничего не менять"}]}]}}}`

func TestParseHistoryPendingQuestionAndInjectWithoutNewline(testingT *testing.T) {
	var logText strings.Builder
	assistantFrame := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Нужен выбор"}]}}`
	splitAt := len(assistantFrame) / 2
	logText.WriteString(teeLine(testingT, "out", 1000, assistantFrame[:splitAt]))
	logText.WriteString(teeLine(testingT, "out", 1001, assistantFrame[splitAt:]+"\n"))
	logText.WriteString(teeLine(testingT, "inject", 1002, `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"Ответ из браузера"}]}}`))
	logText.WriteString(teeLine(testingT, "out", 1003, askQuestionFrame+"\n"))

	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Items) != 2 {
		testingT.Fatalf("expected 2 visible items, got %d: %#v", len(page.Items), page.Items)
	}
	if page.Items[0].Text != "Нужен выбор" || page.Items[1].Role != "phone" {
		testingT.Fatalf("unexpected messages: %#v", page.Items)
	}
	if len(page.Pending) != 1 || page.Pending[0].RequestID != "request-1" {
		testingT.Fatalf("expected one pending question: %#v", page.Pending)
	}
	if page.LastActivity != 1003 {
		testingT.Fatalf("unexpected last activity: %d", page.LastActivity)
	}
}

func TestParseHistoryMarksAnsweredQuestion(testingT *testing.T) {
	var logText strings.Builder
	logText.WriteString(teeLine(testingT, "out", 2000, askQuestionFrame+"\n"))
	responseFrame := `{"type":"control_response","response":{"subtype":"success","request_id":"request-1","response":{"behavior":"allow","updatedInput":{"answers":{"Как продолжить?":"Собрать"}},"updatedPermissions":[],"toolUseID":"tool-1"}}}`
	logText.WriteString(teeLine(testingT, "in", 2001, responseFrame+"\n"))

	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 0 || len(page.Items) != 1 {
		testingT.Fatalf("question should be answered: %#v", page)
	}
	answer := page.Items[0].Answers["Как продолжить?"]
	if answer != "Собрать" {
		testingT.Fatalf("unexpected answer: %q", answer)
	}
}

func TestBuildAnswerFrameUsesProtocolEnvelope(testingT *testing.T) {
	page, parseErr := parseHistory(strings.NewReader(teeLine(testingT, "out", 3000, askQuestionFrame+"\n")))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	frame, buildErr := buildAnswerFrame(page.Pending[0], map[string]string{"Как продолжить?": "Собрать"})
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	encoded, marshalErr := json.Marshal(frame)
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	var decoded struct {
		Type     string `json:"type"`
		Response struct {
			RequestID string `json:"request_id"`
			Payload   struct {
				Behavior     string `json:"behavior"`
				ToolUseID    string `json:"toolUseID"`
				UpdatedInput struct {
					Questions []question        `json:"questions"`
					Answers   map[string]string `json:"answers"`
				} `json:"updatedInput"`
			} `json:"response"`
		} `json:"response"`
	}
	if json.Unmarshal(encoded, &decoded) != nil {
		testingT.Fatalf("cannot decode answer frame: %s", encoded)
	}
	if decoded.Type != "control_response" || decoded.Response.RequestID != "request-1" {
		testingT.Fatalf("wrong envelope: %s", encoded)
	}
	if decoded.Response.Payload.ToolUseID != "tool-1" || decoded.Response.Payload.Behavior != "allow" {
		testingT.Fatalf("wrong payload: %s", encoded)
	}
	if len(decoded.Response.Payload.UpdatedInput.Questions) != 1 || decoded.Response.Payload.UpdatedInput.Answers["Как продолжить?"] != "Собрать" {
		testingT.Fatalf("questions and answers were not preserved: %s", encoded)
	}
}

func TestParseHistoryMergesRestartedTeesWithoutReplayDuplicates(testingT *testing.T) {
	oldAssistantFrame := `{"type":"assistant","uuid":"assistant-old","message":{"role":"assistant","content":[{"type":"text","text":"Ответ до перезапуска"}]}}`
	newAssistantFrame := `{"type":"assistant","uuid":"assistant-new","message":{"role":"assistant","content":[{"type":"text","text":"Ответ после перезапуска"}]}}`
	userFrame := `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"Сообщение до перезапуска"}]}}`
	var oldLog strings.Builder
	oldLog.WriteString(teeLine(testingT, "in", 4000, userFrame+"\n"))
	oldLog.WriteString(teeLine(testingT, "out", 4001, oldAssistantFrame+"\n"))
	var newLog strings.Builder
	newLog.WriteString(teeLine(testingT, "out", 5000, oldAssistantFrame+"\n"))
	newLog.WriteString(teeLine(testingT, "out", 5001, newAssistantFrame+"\n"))

	page, parseErr := parseHistory(strings.NewReader(oldLog.String()), strings.NewReader(newLog.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Items) != 3 {
		testingT.Fatalf("expected user and two assistant messages, got %d: %#v", len(page.Items), page.Items)
	}
	expectedTexts := []string{"Сообщение до перезапуска", "Ответ до перезапуска", "Ответ после перезапуска"}
	for itemIndex, expectedText := range expectedTexts {
		if page.Items[itemIndex].Text != expectedText {
			testingT.Fatalf("unexpected item %d: %#v", itemIndex, page.Items[itemIndex])
		}
	}
	if page.LastActivity != 5001 {
		testingT.Fatalf("unexpected last activity: %d", page.LastActivity)
	}
}

func TestParseHistoryConnectsAnswerFromNextTee(testingT *testing.T) {
	var oldLog strings.Builder
	oldLog.WriteString(teeLine(testingT, "out", 6000, askQuestionFrame+"\n"))
	responseFrame := `{"type":"control_response","response":{"subtype":"success","request_id":"request-1","response":{"behavior":"allow","updatedInput":{"answers":{"Как продолжить?":"Собрать"}},"updatedPermissions":[],"toolUseID":"tool-1"}}}`
	var newLog strings.Builder
	newLog.WriteString(teeLine(testingT, "out", 6001, askQuestionFrame+"\n"))
	newLog.WriteString(teeLine(testingT, "in", 6002, responseFrame+"\n"))

	page, parseErr := parseHistory(strings.NewReader(oldLog.String()), strings.NewReader(newLog.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 0 || len(page.Items) != 1 {
		testingT.Fatalf("expected one answered question across tees: %#v", page)
	}
	if page.Items[0].Answers["Как продолжить?"] != "Собрать" {
		testingT.Fatalf("unexpected answers: %#v", page.Items[0].Answers)
	}
}

func TestParseHistoryDoesNotReviveQuestionFromPreviousProcess(testingT *testing.T) {
	var oldLog strings.Builder
	oldLog.WriteString(teeLine(testingT, "out", 7000, askQuestionFrame+"\n"))
	var newLog strings.Builder
	newLog.WriteString(teeLine(testingT, "out", 7001, `{"type":"assistant","uuid":"assistant-after-restart","message":{"role":"assistant","content":[{"type":"text","text":"Процесс уже новый"}]}}`+"\n"))

	page, parseErr := parseHistory(strings.NewReader(oldLog.String()), strings.NewReader(newLog.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Pending) != 0 {
		testingT.Fatalf("old question must not be answerable: %#v", page.Pending)
	}
	if len(page.Items) != 2 || page.Items[0].Text != "Не отвечено до перезапуска" {
		testingT.Fatalf("old question should remain in history: %#v", page.Items)
	}
}

func TestSortTeePathsUsesStartTimeRatherThanPID(testingT *testing.T) {
	paths := []string{
		"session-51224-1792161792.jsonl",
		"session-44828-1792160000.jsonl",
	}
	sortTeePaths(paths)
	if paths[0] != "session-44828-1792160000.jsonl" {
		testingT.Fatalf("wrong chronological order: %#v", paths)
	}
}

func TestParseHistoryShowsWorkingAndThinking(testingT *testing.T) {
	var logText strings.Builder
	logText.WriteString(teeLine(testingT, "out", 8000, `{"type":"system","subtype":"status","status":"requesting"}`+"\n"))
	logText.WriteString(teeLine(testingT, "out", 8001, `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"размышляю"}}}`+"\n"))
	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if page.Activity == "" || !strings.Contains(page.Activity, "Думает") {
		testingT.Fatalf("expected thinking activity, got %q", page.Activity)
	}
}

func TestMergeTranscriptSkipsTextAlreadyInTee(testingT *testing.T) {
	page := feedPage{Items: []feedItem{{Kind: "message", Role: "assistant", Text: "Уже в tee", At: 2000}}, Pending: []feedItem{}}
	merged := appendTranscriptItems(page, []feedItem{
		{Kind: "message", Role: "user", Text: "Старый вопрос", At: 1000},
		{Kind: "message", Role: "assistant", Text: "Уже в tee", At: 2000},
	})
	if len(merged.Items) != 2 || merged.Items[0].Text != "Старый вопрос" || merged.Items[1].Text != "Уже в tee" {
		testingT.Fatalf("unexpected merge: %#v", merged.Items)
	}
}

func TestParseHistoryClearsActivityWhenTurnResultArrives(testingT *testing.T) {
	var logText strings.Builder
	logText.WriteString(teeLine(testingT, "out", 9000, `{"type":"system","subtype":"status","status":"requesting"}`+"\n"))
	logText.WriteString(teeLine(testingT, "out", 9001, `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Готово"}]}}`+"\n"))
	logText.WriteString(teeLine(testingT, "out", 9002, `{"type":"result","subtype":"success"}`+"\n"))
	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if page.Activity != "" {
		testingT.Fatalf("finished turn must not stay working, got %q", page.Activity)
	}
}
