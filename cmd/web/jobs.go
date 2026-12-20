package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type jobUsage struct {
	DurationMS  int64 `json:"duration_ms,omitempty"`
	ToolUses    int   `json:"tool_uses,omitempty"`
	TotalTokens int64 `json:"total_tokens,omitempty"`
}

type backgroundJob struct {
	ID           string    `json:"id"`
	TaskID       string    `json:"taskId"`
	Name         string    `json:"name"`
	Type         string    `json:"type,omitempty"`
	Status       string    `json:"status"`
	At           int64     `json:"at"`
	LastTool     string    `json:"lastTool,omitempty"`
	Note         string    `json:"note,omitempty"`
	Usage        *jobUsage `json:"usage,omitempty"`
	readerIndex  int
	live         bool
	backgrounded *bool
	runID        string
}

type jobTaskInfo struct {
	TaskID       string `json:"task_id"`
	RunID        string `json:"run_id"`
	TaskType     string `json:"task_type"`
	Description  string `json:"description"`
	SubagentType string `json:"subagent_type"`
}

type backgroundJobs struct {
	byID map[string]*backgroundJob
	seen map[string]bool
}

func newBackgroundJobs() *backgroundJobs {
	return &backgroundJobs{byID: map[string]*backgroundJob{}, seen: map[string]bool{}}
}

func (jobs *backgroundJobs) find(readerIndex int, live bool, info jobTaskInfo) *backgroundJob {
	identifier := fmt.Sprintf("%d:%s", readerIndex, info.TaskID)
	job, found := jobs.byID[identifier]
	if !found {
		job = &backgroundJob{ID: identifier, TaskID: info.TaskID, Name: "Задание", Status: "running", readerIndex: readerIndex, live: live}
		jobs.byID[identifier] = job
	}
	if info.RunID != "" {
		if job.runID != "" && job.runID != info.RunID {
			job.Status = "running"
			job.Note = ""
			job.LastTool = ""
			job.Usage = nil
		}
		job.runID = info.RunID
	}
	if description := strings.TrimSpace(info.Description); description != "" {
		job.Name = description
	}
	if info.TaskType != "" {
		job.Type = info.TaskType
	}
	return job
}

func terminalJobStatus(status string) bool {
	return status == "completed" || status == "failed" || status == "cancelled" || status == "stopped"
}

type taskResultCard struct {
	TaskID string
	Title  string
	Result string
	Usage  *jobUsage
}

// parseTaskNotificationText разбирает служебное user-сообщение <task-notification>
// о завершении фонового задания. Конверт должен быть всем сообщением (допускается
// префикс system-reminder с SYSTEM NOTIFICATION): иначе это цитата или проза
// пользователя, и текст остается обычным сообщением. Карточка строится только для
// завершенного задания с отчетом; неполное уведомление тоже остается текстом.
func parseTaskNotificationText(text string) (taskResultCard, bool) {
	trimmed := strings.TrimSpace(text)
	openTag := "<task-notification>"
	openAt := strings.Index(trimmed, openTag)
	if openAt < 0 {
		return taskResultCard{}, false
	}
	prefix := strings.TrimSpace(trimmed[:openAt])
	if prefix != "" && (!strings.HasPrefix(prefix, "<system-reminder>") || !strings.Contains(prefix, "SYSTEM NOTIFICATION")) {
		return taskResultCard{}, false
	}
	rest := trimmed[openAt+len(openTag):]
	closeAt := strings.Index(rest, "</task-notification>")
	if closeAt < 0 {
		return taskResultCard{}, false
	}
	suffix := strings.TrimSpace(rest[closeAt+len("</task-notification>"):])
	if suffix != "" && suffix != "</system-reminder>" {
		return taskResultCard{}, false
	}
	body := rest[:closeAt]
	taskID := notificationTagValue(body, "task-id")
	summary := notificationTagValue(body, "summary")
	result := notificationTagValue(body, "result")
	if taskID == "" || summary == "" || result == "" || notificationTagValue(body, "status") != "completed" {
		return taskResultCard{}, false
	}
	return taskResultCard{TaskID: taskID, Title: notificationTitle(summary), Result: result, Usage: notificationUsage(body)}, true
}

func notificationTagValue(body string, tag string) string {
	openTag := "<" + tag + ">"
	openAt := strings.Index(body, openTag)
	if openAt < 0 {
		return ""
	}
	rest := body[openAt+len(openTag):]
	closeAt := strings.Index(rest, "</"+tag+">")
	if closeAt < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:closeAt])
}

// notificationTitle достает название задания из summary вида `Agent "..." finished`.
func notificationTitle(summary string) string {
	firstQuote := strings.Index(summary, `"`)
	if firstQuote < 0 {
		return capRunes(summary, 120)
	}
	rest := summary[firstQuote+1:]
	lastQuote := strings.LastIndex(rest, `"`)
	if lastQuote <= 0 {
		return capRunes(summary, 120)
	}
	return capRunes(rest[:lastQuote], 120)
}

func notificationUsage(body string) *jobUsage {
	rawUsage := notificationTagValue(body, "usage")
	if rawUsage == "" {
		return nil
	}
	usage := &jobUsage{
		DurationMS:  notificationTagInt(rawUsage, "duration_ms"),
		ToolUses:    int(notificationTagInt(rawUsage, "tool_uses")),
		TotalTokens: notificationTagInt(rawUsage, "subagent_tokens"),
	}
	if usage.DurationMS == 0 && usage.ToolUses == 0 && usage.TotalTokens == 0 {
		return nil
	}
	return usage
}

func notificationTagInt(body string, tag string) int64 {
	value, parseErr := strconv.ParseInt(notificationTagValue(body, tag), 10, 64)
	if parseErr != nil {
		return 0
	}
	return value
}

func (jobs *backgroundJobs) apply(readerIndex int, live bool, subtype string, at int64, rawFrame string) {
	if subtype != "task_started" && subtype != "task_progress" && subtype != "task_notification" && subtype != "background_tasks_changed" {
		return
	}
	var event struct {
		jobTaskInfo
		UUID         string         `json:"uuid"`
		Status       string         `json:"status"`
		Backgrounded *bool          `json:"is_backgrounded"`
		LastTool     string         `json:"last_tool_name"`
		Usage        *jobUsage      `json:"usage"`
		Tasks        *[]jobTaskInfo `json:"tasks"`
	}
	if json.Unmarshal([]byte(rawFrame), &event) != nil {
		return
	}
	if event.UUID != "" {
		key := fmt.Sprintf("%d:%s", readerIndex, event.UUID)
		if jobs.seen[key] {
			return
		}
		jobs.seen[key] = true
	}
	if subtype == "background_tasks_changed" {
		if event.Tasks == nil {
			return
		}
		listed := map[string]bool{}
		for _, info := range *event.Tasks {
			if info.TaskID == "" {
				continue
			}
			job := jobs.find(readerIndex, live, info)
			listed[job.ID] = true
			backgrounded := true
			job.backgrounded = &backgrounded
			if !terminalJobStatus(job.Status) {
				job.Status = "running"
				job.Note = ""
				job.At = at
			}
		}
		for _, job := range jobs.byID {
			if job.readerIndex == readerIndex && job.backgrounded != nil && *job.backgrounded && !listed[job.ID] && job.Status == "running" {
				job.Status = "unknown"
				job.Note = "Уже не в фоновом списке; итог еще не получен"
			}
		}
		return
	}
	if event.TaskID == "" {
		return
	}
	job := jobs.find(readerIndex, live, event.jobTaskInfo)
	if event.Backgrounded != nil {
		job.backgrounded = event.Backgrounded
	}
	if terminalJobStatus(job.Status) && subtype != "task_notification" {
		return
	}
	job.At = at
	if event.LastTool != "" {
		job.LastTool = event.LastTool
	}
	if event.Usage != nil {
		job.Usage = event.Usage
	}
	if subtype == "task_notification" {
		if terminalJobStatus(event.Status) {
			job.Status = event.Status
			job.Note = ""
		} else if !terminalJobStatus(job.Status) {
			job.Status = "unknown"
			job.Note = "Получено уведомление без известного итога"
		}
	} else if !terminalJobStatus(job.Status) {
		job.Status = "running"
		job.Note = ""
	}
}

func (jobs *backgroundJobs) snapshot() []backgroundJob {
	jobSnapshots := []backgroundJob{}
	for _, job := range jobs.byID {
		// Обычные синхронные shell-команды не являются фоновой работой.
		if job.Type == "local_bash" && job.backgrounded != nil && !*job.backgrounded {
			continue
		}
		jobSnapshot := *job
		if !jobSnapshot.live && !terminalJobStatus(jobSnapshot.Status) {
			jobSnapshot.Status = "unknown"
			jobSnapshot.Note = "Предыдущий запуск сессии; итог неизвестен"
		}
		jobSnapshots = append(jobSnapshots, jobSnapshot)
	}
	sort.Slice(jobSnapshots, func(leftIndex, rightIndex int) bool {
		leftRunning := jobSnapshots[leftIndex].Status == "running"
		rightRunning := jobSnapshots[rightIndex].Status == "running"
		if leftRunning != rightRunning {
			return leftRunning
		}
		if jobSnapshots[leftIndex].At != jobSnapshots[rightIndex].At {
			return jobSnapshots[leftIndex].At > jobSnapshots[rightIndex].At
		}
		return jobSnapshots[leftIndex].ID < jobSnapshots[rightIndex].ID
	})
	visibleJobs := []backgroundJob{}
	finishedCount := 0
	for _, job := range jobSnapshots {
		if job.Status != "running" {
			finishedCount++
			if finishedCount > 12 {
				continue
			}
		}
		visibleJobs = append(visibleJobs, job)
	}
	return visibleJobs
}
