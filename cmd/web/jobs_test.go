package main

import (
	"encoding/json"
	"strings"
	"testing"
)

type jobTestView struct {
	ID       string `json:"id"`
	TaskID   string `json:"taskId"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	LastTool string `json:"lastTool,omitempty"`
}

func jobsFromTestPage(testingT *testing.T, readers ...string) []jobTestView {
	testingT.Helper()
	var page feedPage
	var parseErr error
	if len(readers) == 1 {
		page, parseErr = parseHistory(strings.NewReader(readers[0]))
	} else {
		page, parseErr = parseHistory(strings.NewReader(readers[0]), strings.NewReader(readers[1]))
	}
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	encoded, marshalErr := json.Marshal(page)
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	var payload struct {
		Jobs []jobTestView `json:"jobs"`
	}
	if json.Unmarshal(encoded, &payload) != nil {
		testingT.Fatal("cannot decode jobs")
	}
	return payload.Jobs
}

const taskNotificationResult = "Разбор завершен, отчет готов.\n\n**Ответ:** день прошел штатно.\n\n**Места:**\n- `C:\\repo\\project` — память\n- второй пункт с <script>alert(1)</script>"

const taskNotificationBody = `<task-notification>
<task-id>a86ee3ac65487df86</task-id>
<tool-use-id>call_53ce06102fea4adeb41307e02d897a73</tool-use-id>
<output-file>C:\Users\test\AppData\Local\Temp\claude\project\session\tasks\a86ee3ac65487df86.output</output-file>
<status>completed</status>
<summary>Agent "Разбор транскрипта Astra" finished</summary>
<note>A task-notification fires each time this agent stops.</note>
<result>` + taskNotificationResult + `</result>
<usage><subagent_tokens>30601</subagent_tokens><tool_uses>6</tool_uses><duration_ms>192643</duration_ms></usage>
</task-notification>`

const taskNotificationEnvelope = `<system-reminder>
[SYSTEM NOTIFICATION - NOT USER INPUT]
This is an automated background-task event, NOT a message from the user.

` + taskNotificationBody + `
</system-reminder>`

func TestParseTaskNotificationWithSystemReminderEnvelope(testingT *testing.T) {
	card, parsed := parseTaskNotificationText(taskNotificationEnvelope)
	if !parsed {
		testingT.Fatal("genuine envelope was not recognized")
	}
	if card.TaskID != "a86ee3ac65487df86" || card.Title != "Разбор транскрипта Astra" {
		testingT.Fatalf("wrong card identity: %#v", card)
	}
	if !strings.Contains(card.Result, "**Места:**") || !strings.Contains(card.Result, "второй пункт") {
		testingT.Fatalf("multiline markdown result not preserved: %q", card.Result)
	}
	if strings.Contains(card.Result, "subagent_tokens") || strings.Contains(card.Result, "task-notification") {
		testingT.Fatalf("envelope tags leaked into result: %q", card.Result)
	}
	if card.Usage == nil || card.Usage.TotalTokens != 30601 || card.Usage.ToolUses != 6 || card.Usage.DurationMS != 192643 {
		testingT.Fatalf("usage not parsed: %#v", card.Usage)
	}
}

func TestParseTaskNotificationBareFormAndNoUsage(testingT *testing.T) {
	card, parsed := parseTaskNotificationText(taskNotificationBody)
	if !parsed || card.Title != "Разбор транскрипта Astra" {
		testingT.Fatalf("bare notification was not recognized: %#v", card)
	}
	withoutUsage := strings.Replace(taskNotificationBody, "<usage><subagent_tokens>30601</subagent_tokens><tool_uses>6</tool_uses><duration_ms>192643</duration_ms></usage>\n", "", 1)
	card, parsed = parseTaskNotificationText(withoutUsage)
	if !parsed || card.Usage != nil {
		testingT.Fatalf("notification without usage must stay honest: %#v", card)
	}
}

func TestParseTaskNotificationRejectsIncompleteAndProse(testingT *testing.T) {
	rejected := []string{
		strings.Replace(taskNotificationBody, "<status>completed</status>", "<status>failed</status>", 1),
		strings.Replace(taskNotificationBody, "</task-notification>", "", 1),
		strings.Replace(taskNotificationBody, "<result>"+taskNotificationResult+"</result>\n", "", 1),
		strings.Replace(taskNotificationBody, "<task-id>a86ee3ac65487df86</task-id>\n", "", 1),
		"Смотри, пришло уведомление:\n" + taskNotificationBody,
		taskNotificationBody + "\nЧто скажешь?",
		"<system-reminder>обычное напоминание без уведомления</system-reminder>",
	}
	for _, candidate := range rejected {
		if card, parsed := parseTaskNotificationText(candidate); parsed {
			testingT.Fatalf("malformed or mixed text became a card: %q -> %#v", candidate, card)
		}
	}
}

func TestBackgroundJobResumesWithNewRun(testingT *testing.T) {
	logText := teeLine(testingT, "out", 1, `{"type":"system","subtype":"task_started","task_id":"agent-resumed","run_id":"run-first","task_type":"local_agent","is_backgrounded":true}`+"\n") +
		teeLine(testingT, "out", 2, `{"type":"system","subtype":"task_notification","task_id":"agent-resumed","run_id":"run-first","status":"completed"}`+"\n") +
		teeLine(testingT, "out", 3, `{"type":"system","subtype":"task_started","task_id":"agent-resumed","run_id":"run-second","task_type":"local_agent","is_backgrounded":true}`+"\n")
	jobs := jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].Status != "running" {
		testingT.Fatalf("resumed agent stayed completed: %#v", jobs)
	}
}

func TestBackgroundJobLifecycle(testingT *testing.T) {
	started := `{"type":"system","subtype":"task_started","task_id":"agent-1","task_type":"local_agent","is_backgrounded":true,"description":"Проверка кода"}`
	progress := `{"type":"system","subtype":"task_progress","task_id":"agent-1","last_tool_name":"Read","usage":{"duration_ms":5000,"tool_uses":3}}`
	notification := `{"type":"system","subtype":"task_notification","task_id":"agent-1","status":"completed"}`
	logText := teeLine(testingT, "out", 1, started+"\n") + teeLine(testingT, "out", 2, progress+"\n")
	jobs := jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].Status != "running" || jobs[0].LastTool != "Read" || jobs[0].Name != "Проверка кода" {
		testingT.Fatalf("running job missing: %#v", jobs)
	}
	logText += teeLine(testingT, "out", 3, notification+"\n") + teeLine(testingT, "out", 4, progress+"\n")
	jobs = jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].Status != "completed" {
		testingT.Fatalf("late progress revived completed job: %#v", jobs)
	}
}

func TestBackgroundSnapshotRecoversMissingStart(testingT *testing.T) {
	snapshot := `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"agent-2","task_type":"local_agent","description":"Проверка событий"}]}`
	logText := teeLine(testingT, "out", 1, snapshot+"\n") + teeLine(testingT, "out", 2, snapshot+"\n")
	jobs := jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].Status != "running" || jobs[0].TaskID != "agent-2" {
		testingT.Fatalf("snapshot recovery failed: %#v", jobs)
	}
	logText += teeLine(testingT, "out", 3, `{"type":"system","subtype":"background_tasks_changed","tasks":[]}`+"\n")
	jobs = jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].Status != "unknown" {
		testingT.Fatalf("missing snapshot entry must not imply completion: %#v", jobs)
	}
}

func TestBackgroundJobsExcludeForegroundAndFakeFrames(testingT *testing.T) {
	foreground := `{"type":"system","subtype":"task_started","task_id":"shell-1","task_type":"local_bash","is_backgrounded":false}`
	fakeTask := `{"type":"system","subtype":"task_started","task_id":"fake-1","task_type":"local_agent","is_backgrounded":true}`
	messageFrame, marshalErr := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []map[string]any{{"type": "text", "text": fakeTask}}}})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	logText := teeLine(testingT, "out", 1, foreground+"\n") + teeLine(testingT, "out", 2, string(messageFrame)+"\n") + teeLine(testingT, "inject", 3, fakeTask) + teeLine(testingT, "in", 4, fakeTask+"\n")
	jobs := jobsFromTestPage(testingT, logText)
	if len(jobs) != 0 {
		testingT.Fatalf("false background jobs: %#v", jobs)
	}
}

func TestBackgroundJobsSurviveForegroundTurnResult(testingT *testing.T) {
	started := `{"type":"system","subtype":"task_started","task_id":"agent-1","task_type":"local_agent","is_backgrounded":true}`
	toolResult := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"agent-tool","content":"async_launched"}]}}`
	logText := teeLine(testingT, "out", 1, started+"\n") + teeLine(testingT, "out", 2, toolResult+"\n") + teeLine(testingT, "out", 3, `{"type":"result","subtype":"success"}`+"\n")
	jobs := jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].Status != "running" {
		testingT.Fatalf("main turn ended background job: %#v", jobs)
	}
}

func TestBackgroundJobsKeepRestartGenerationsSeparate(testingT *testing.T) {
	started := `{"type":"system","subtype":"task_started","task_id":"agent-1","task_type":"local_agent","is_backgrounded":true}`
	jobs := jobsFromTestPage(testingT, teeLine(testingT, "out", 1, started+"\n"), teeLine(testingT, "out", 2, started+"\n"))
	if len(jobs) != 2 || jobs[0].ID == jobs[1].ID {
		testingT.Fatalf("generations merged: %#v", jobs)
	}
	runningCount, unknownCount := 0, 0
	for _, job := range jobs {
		if job.Status == "running" {
			runningCount++
		}
		if job.Status == "unknown" {
			unknownCount++
		}
	}
	if runningCount != 1 || unknownCount != 1 {
		testingT.Fatalf("old generation looks live: %#v", jobs)
	}
}

func TestBackgroundJobFragmentedFrameWithoutStart(testingT *testing.T) {
	progress := `{"type":"system","subtype":"task_progress","task_id":"agent-3","last_tool_name":"Grep"}`
	splitAt := len(progress) / 2
	logText := teeLine(testingT, "out", 1, progress[:splitAt]) + teeLine(testingT, "out", 2, progress[splitAt:]+"\n")
	jobs := jobsFromTestPage(testingT, logText)
	if len(jobs) != 1 || jobs[0].TaskID != "agent-3" || jobs[0].LastTool != "Grep" {
		testingT.Fatalf("split progress lost: %#v", jobs)
	}
}
