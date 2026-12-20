package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxHistoryBytes = 4 * 1024 * 1024
const maxFeedItems = 250
const sessionProbeBytes = 128 * 1024

type questionOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

type question struct {
	Question    string           `json:"question"`
	Header      string           `json:"header"`
	MultiSelect bool             `json:"multiSelect"`
	Options     []questionOption `json:"options"`
}

type feedItem struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Role      string            `json:"role,omitempty"`
	Text      string            `json:"text,omitempty"`
	HTML      string            `json:"html,omitempty"`
	Title     string            `json:"title,omitempty"`
	Command   string            `json:"command,omitempty"`
	At        int64             `json:"at"`
	RequestID string            `json:"requestId,omitempty"`
	ToolUseID string            `json:"toolUseId,omitempty"`
	Questions []question        `json:"questions,omitempty"`
	Answered  bool              `json:"answered,omitempty"`
	Answers   map[string]string `json:"answers,omitempty"`

	ImageID        string `json:"imageId,omitempty"`
	ImageMediaType string `json:"imageMediaType,omitempty"`
	ImageWidth     int    `json:"imageWidth,omitempty"`
	ImageHeight    int    `json:"imageHeight,omitempty"`
	ImageName      string `json:"imageName,omitempty"`

	TaskID string    `json:"taskId,omitempty"`
	Usage  *jobUsage `json:"usage,omitempty"`

	originalInput map[string]any
	imageContent  []byte
	imageOrdinal  int
	live          bool
	sourceUUID    string

	fromTranscript bool
	lineOffset     int64
}

type feedPage struct {
	Items          []feedItem      `json:"items"`
	Pending        []feedItem      `json:"pending"`
	LastActivity   int64           `json:"lastActivity"`
	DialogAt       int64           `json:"dialogAt,omitempty"`
	Activity       string          `json:"activity,omitempty"`
	Model          string          `json:"model,omitempty"`
	PermissionMode string          `json:"permissionMode,omitempty"`
	Jobs           []backgroundJob `json:"jobs,omitempty"`
	Older          string          `json:"older,omitempty"`
	ReadOnly       bool            `json:"readOnly,omitempty"`

	transcriptDupMin int64
	hasTranscriptDup bool
	// transcriptCutMax — наибольшее смещение строки транскрипта, вытесненной
	// из ленты ограничением maxFeedItems: такие строки не покрыты лентой и
	// должны остаться доступными более ранней странице.
	transcriptCutMax int64
	// transcriptScanMin — смещение самой старой строки, прочитанной окном
	// сканирования транскрипта (даже если элементов не нашлось): прогресс
	// для курсора более ранней истории.
	transcriptScanMin int64
}

// noteTranscriptDuplicate запоминает самое раннее смещение строки транскрипта,
// пропущенной как дубль уже показанного элемента: такие строки не должны
// попасть в более раннюю страницу и продублироваться в ленте.
func (page *feedPage) noteTranscriptDuplicate(item feedItem) {
	if !item.fromTranscript {
		return
	}
	if !page.hasTranscriptDup || item.lineOffset < page.transcriptDupMin {
		page.transcriptDupMin = item.lineOffset
		page.hasTranscriptDup = true
	}
}

type teeRecord struct {
	Lane string `json:"lane"`
	At   int64  `json:"ts"`
	Data string `json:"data"`
}

type streamFrame struct {
	Type           string `json:"type"`
	Subtype        string `json:"subtype"`
	Status         string `json:"status"`
	UUID           string `json:"uuid"`
	ParentUUID     string `json:"parentUuid"`
	RequestID      string `json:"request_id"`
	PermissionMode string `json:"permissionMode"`
	Request        struct {
		Subtype   string          `json:"subtype"`
		ToolName  string          `json:"tool_name"`
		ToolUseID string          `json:"tool_use_id"`
		Input     json.RawMessage `json:"input"`
	} `json:"request"`
	Response struct {
		RequestID string          `json:"request_id"`
		Subtype   string          `json:"subtype"`
		Payload   json.RawMessage `json:"response"`
	} `json:"response"`
	Message struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type     string `json:"type"`
			Thinking string `json:"thinking"`
		} `json:"delta"`
	} `json:"event"`
}

func readFeed(processID int) (feedPage, error) {
	sessionID := readMappedSessionID(processID)
	currentMatches, globErr := filepath.Glob(filepath.Join(logDir, fmt.Sprintf("session-%d-*.jsonl", processID)))
	if globErr != nil {
		return feedPage{}, globErr
	}
	sortTeePaths(currentMatches)
	currentTeePath := ""
	historyPaths := []string{}
	knownPaths := map[string]bool{}
	if len(currentMatches) > 0 {
		currentTeePath = currentMatches[len(currentMatches)-1]
		historyPaths = append(historyPaths, currentTeePath)
		knownPaths[currentTeePath] = true
	}
	if sessionID != "" {
		allMatches, allGlobErr := filepath.Glob(filepath.Join(logDir, "session-*.jsonl"))
		if allGlobErr != nil {
			return feedPage{}, allGlobErr
		}
		for _, candidatePath := range allMatches {
			if knownPaths[candidatePath] {
				continue
			}
			belongsToSession, probeErr := teeContainsSession(candidatePath, sessionID)
			if probeErr != nil || !belongsToSession {
				continue
			}
			historyPaths = append(historyPaths, candidatePath)
			knownPaths[candidatePath] = true
		}
		sortTeePaths(historyPaths)
		if currentTeePath != "" {
			olderPaths := []string{}
			for _, historyPath := range historyPaths {
				if historyPath != currentTeePath {
					olderPaths = append(olderPaths, historyPath)
				}
			}
			historyPaths = append(olderPaths, currentTeePath)
		}
	}

	readers := make([]io.Reader, 0, len(historyPaths))
	for _, historyPath := range historyPaths {
		file, openErr := openHistoryReader(historyPath)
		if openErr != nil {
			if historyPath == currentTeePath {
				return feedPage{}, openErr
			}
			continue
		}
		defer file.Close()
		readers = append(readers, file)
	}
	page := feedPage{Items: []feedItem{}, Pending: []feedItem{}}
	if len(readers) > 0 {
		var parseErr error
		if currentTeePath == "" {
			page, parseErr = parseRecordedHistory(-1, readers...)
		} else {
			page, parseErr = parseHistory(readers...)
		}
		if parseErr != nil {
			return feedPage{}, parseErr
		}
	}
	if sessionID != "" {
		page = mergeTranscript(page, sessionID)
	}
	page.Older = transcriptOlderCursor(page)
	registerFeedImages(&page, liveImageScope(processID))
	page.Model = latestSelectedModel(currentTeePath)
	page.PermissionMode = latestPermissionMode(currentTeePath)
	if len(page.Jobs) > 0 && !processAlive(processID) {
		for jobIndex := range page.Jobs {
			if page.Jobs[jobIndex].Status == "running" {
				page.Jobs[jobIndex].Status = "unknown"
				page.Jobs[jobIndex].Note = "Сессия не запущена; итог задания неизвестен"
			}
		}
	}
	return page, nil
}

func readMappedSessionID(processID int) string {
	rawMap, readErr := os.ReadFile(filepath.Join(mapDir, fmt.Sprintf("%d.json", processID)))
	if readErr != nil {
		return ""
	}
	var mappedSession sessionMap
	if json.Unmarshal(rawMap, &mappedSession) != nil || mappedSession.SessionID == "" {
		return ""
	}
	return mappedSession.SessionID
}

func teeContainsSession(teePath string, sessionID string) (bool, error) {
	file, openErr := os.Open(teePath)
	if openErr != nil {
		return false, openErr
	}
	defer file.Close()
	probe := make([]byte, sessionProbeBytes)
	bytesRead, readErr := io.ReadFull(file, probe)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return false, readErr
	}
	return bytes.Contains(probe[:bytesRead], []byte(sessionID)), nil
}

func openHistoryReader(teePath string) (*os.File, error) {
	file, openErr := os.Open(teePath)
	if openErr != nil {
		return nil, openErr
	}
	info, statErr := file.Stat()
	if statErr != nil {
		file.Close()
		return nil, statErr
	}
	if info.Size() > maxHistoryBytes {
		if _, seekErr := file.Seek(info.Size()-maxHistoryBytes, io.SeekStart); seekErr != nil {
			file.Close()
			return nil, seekErr
		}
	}
	return file, nil
}

func sortTeePaths(paths []string) {
	sort.Slice(paths, func(leftIndex int, rightIndex int) bool {
		leftStartedAt := teeStartedAt(paths[leftIndex])
		rightStartedAt := teeStartedAt(paths[rightIndex])
		if leftStartedAt == rightStartedAt {
			return paths[leftIndex] < paths[rightIndex]
		}
		return leftStartedAt < rightStartedAt
	})
}

func teeStartedAt(teePath string) int64 {
	var processID int
	var startedAt int64
	if _, scanErr := fmt.Sscanf(filepath.Base(teePath), "session-%d-%d.jsonl", &processID, &startedAt); scanErr != nil {
		return 0
	}
	return startedAt
}

// parseHistory разбирает tee с независимыми буферами направлений. stdout может
// делить кадр на части, а inject уже содержит законченный кадр без перевода строки.
// Несколько tee идут в хронологическом порядке: так объединяется история перезапусков.
func parseHistory(readers ...io.Reader) (feedPage, error) {
	return parseRecordedHistory(len(readers)-1, readers...)
}

func parseRecordedHistory(liveReaderIndex int, readers ...io.Reader) (feedPage, error) {
	events := []feedItem{}
	questionIndexes := map[string]int{}
	toolUseIndexes := map[string]int{}
	toolRowIndexes := map[string]int{}
	seenAssistantUUIDs := map[string]bool{}
	lastActivity := int64(0)
	activity := ""
	permissionMode := ""
	thinkingRunes := 0
	eventSequence := 0
	jobs := newBackgroundJobs()
	currentReaderIndex := 0
	imageIndexesByUUID := map[string][]int{}

	processFrame := func(lane string, at int64, dataLine string, questionIsLive bool) {
		dataLine = strings.TrimSpace(dataLine)
		if dataLine == "" || dataLine[0] != '{' {
			return
		}
		var frame streamFrame
		if json.Unmarshal([]byte(dataLine), &frame) != nil {
			return
		}
		if questionIsLive && lane == "out" {
			if mode := permissionModeFromFrame(frame); mode != "" {
				permissionMode = mode
			}
		}
		switch frame.Type {
		case "system":
			if lane != "out" {
				return
			}
			jobs.apply(currentReaderIndex, questionIsLive, frame.Subtype, at, dataLine)
			if !questionIsLive || frame.Subtype != "status" {
				return
			}
			if frame.Status == "requesting" {
				if thinkingRunes == 0 {
					activity = "Работает…"
				}
				return
			}
			activity = ""
			thinkingRunes = 0
		case "result":
			if !questionIsLive {
				return
			}
			activity = ""
			thinkingRunes = 0
		case "stream_event":
			if !questionIsLive || frame.Event.Delta.Type != "thinking_delta" || frame.Event.Delta.Thinking == "" {
				return
			}
			thinkingRunes += len([]rune(frame.Event.Delta.Thinking))
			tokenEstimate := thinkingRunes / 4
			if tokenEstimate < 1 {
				tokenEstimate = 1
			}
			activity = fmt.Sprintf("Думает… ~%d токенов", tokenEstimate)
		case "control_request":
			if lane != "out" || frame.Request.Subtype != "can_use_tool" || frame.RequestID == "" || frame.Request.ToolName == "" {
				return
			}
			kind := "permission"
			var questions []question
			var originalInput map[string]any
			if frame.Request.ToolName == "AskUserQuestion" {
				kind = "question"
				questions, originalInput = parseQuestions(frame.Request.Input)
				if len(questions) == 0 {
					return
				}
			} else if json.Unmarshal(frame.Request.Input, &originalInput) != nil || originalInput == nil {
				return
			}
			if _, alreadySeen := questionIndexes[frame.RequestID]; alreadySeen {
				return
			}
			eventSequence++
			events = append(events, feedItem{
				ID:            fmt.Sprintf("event-%d", eventSequence),
				Kind:          kind,
				Title:         frame.Request.ToolName,
				At:            at,
				RequestID:     frame.RequestID,
				ToolUseID:     frame.Request.ToolUseID,
				Questions:     questions,
				originalInput: originalInput,
				live:          questionIsLive,
			})
			if kind == "permission" {
				inputText, marshalErr := json.MarshalIndent(originalInput, "", "  ")
				if marshalErr == nil {
					events[len(events)-1].Command = string(inputText)
				}
			}
			questionIndexes[frame.RequestID] = len(events) - 1
			if frame.Request.ToolUseID != "" {
				toolUseIndexes[frame.Request.ToolUseID] = len(events) - 1
			}
		case "control_cancel_request":
			if lane != "out" {
				return
			}
			if index, found := questionIndexes[frame.RequestID]; found {
				events[index].Answered = true
				events[index].Text = "Запрос отменен"
			}
		case "control_response":
			if lane != "in" && lane != "inject" {
				return
			}
			index, found := questionIndexes[frame.Response.RequestID]
			if !found {
				return
			}
			answers, behavior := parseControlAnswers(frame.Response.Payload)
			events[index].Answered = true
			events[index].Answers = answers
			if behavior != "" && behavior != "allow" {
				events[index].Text = "Отклонено"
			}
		case "assistant":
			if lane != "out" {
				return
			}
			if frame.UUID != "" {
				if seenAssistantUUIDs[frame.UUID] {
					return
				}
				seenAssistantUUIDs[frame.UUID] = true
			}
			if questionIsLive {
				thinkingRunes = 0
				if activity != "" {
					activity = "Работает…"
				}
			}
			appendWalked(&events, toolRowIndexes, imageIndexesByUUID, &eventSequence, "event-", "assistant", at, frame.Message.Content, frame.UUID, frame.ParentUUID)
		case "user":
			if lane == "out" {
				for _, toolUseID := range answeredToolUseIDs(frame.Message.Content) {
					if index, found := toolUseIndexes[toolUseID]; found {
						events[index].Answered = true
					}
				}
				applyToolResults(events, toolRowIndexes, frame.Message.Content)
				return
			}
			role := "user"
			if lane == "inject" {
				role = "phone"
			}
			appendWalked(&events, toolRowIndexes, imageIndexesByUUID, &eventSequence, "event-", role, at, frame.Message.Content, frame.UUID, frame.ParentUUID)
		}
	}

	for readerIndex, reader := range readers {
		currentReaderIndex = readerIndex
		questionIsLive := readerIndex == liveReaderIndex
		laneBuffers := map[string]string{"out": "", "in": ""}
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 1024*1024), 4*1024*1024)
		for scanner.Scan() {
			var record teeRecord
			if json.Unmarshal(scanner.Bytes(), &record) != nil || record.Data == "" {
				continue
			}
			if record.Lane != "out" && record.Lane != "in" && record.Lane != "inject" {
				continue
			}
			if record.At > lastActivity {
				lastActivity = record.At
			}
			if record.Lane == "inject" {
				for _, dataLine := range strings.Split(record.Data, "\n") {
					processFrame(record.Lane, record.At, dataLine, questionIsLive)
				}
				continue
			}
			combined := laneBuffers[record.Lane] + record.Data
			lines := strings.Split(combined, "\n")
			laneBuffers[record.Lane] = lines[len(lines)-1]
			for _, dataLine := range lines[:len(lines)-1] {
				processFrame(record.Lane, record.At, dataLine, questionIsLive)
			}
		}
		if scanErr := scanner.Err(); scanErr != nil {
			return feedPage{}, scanErr
		}
	}

	page := feedPage{Items: []feedItem{}, Pending: []feedItem{}, LastActivity: lastActivity, Activity: activity, PermissionMode: permissionMode, Jobs: jobs.snapshot()}
	for _, item := range events {
		if (item.Kind == "question" || item.Kind == "permission") && !item.Answered && item.live {
			page.Pending = append(page.Pending, item)
			continue
		}
		if (item.Kind == "question" || item.Kind == "permission") && !item.Answered {
			item.Text = "Не отвечено до перезапуска"
		}
		page.Items = append(page.Items, item)
	}
	if len(page.Items) > maxFeedItems {
		page.Items = page.Items[len(page.Items)-maxFeedItems:]
	}
	page.DialogAt = lastDialogAt(page)
	return page, nil
}

func lastDialogAt(page feedPage) int64 {
	latest := int64(0)
	for _, item := range page.Items {
		if item.Kind == "message" && item.At > latest {
			latest = item.At
		}
	}
	for _, item := range page.Pending {
		if item.At > latest {
			latest = item.At
		}
	}
	return latest
}

func parseQuestions(rawInput json.RawMessage) ([]question, map[string]any) {
	var input struct {
		Questions []question `json:"questions"`
	}
	if json.Unmarshal(rawInput, &input) != nil {
		return nil, nil
	}
	originalInput := map[string]any{}
	if json.Unmarshal(rawInput, &originalInput) != nil {
		return nil, nil
	}
	validQuestions := []question{}
	for _, item := range input.Questions {
		if strings.TrimSpace(item.Question) != "" && len(item.Options) >= 2 {
			validQuestions = append(validQuestions, item)
		}
	}
	return validQuestions, originalInput
}

func parseControlAnswers(rawPayload json.RawMessage) (map[string]string, string) {
	var payload struct {
		Behavior     string `json:"behavior"`
		UpdatedInput struct {
			Answers map[string]string `json:"answers"`
		} `json:"updatedInput"`
	}
	if json.Unmarshal(rawPayload, &payload) != nil {
		return nil, ""
	}
	return payload.UpdatedInput.Answers, payload.Behavior
}

func answeredToolUseIDs(rawContent json.RawMessage) []string {
	var blocks []struct {
		Type      string `json:"type"`
		ToolUseID string `json:"tool_use_id"`
	}
	if json.Unmarshal(rawContent, &blocks) != nil {
		return nil
	}
	identifiers := []string{}
	for _, block := range blocks {
		if block.Type == "tool_result" && block.ToolUseID != "" {
			identifiers = append(identifiers, block.ToolUseID)
		}
	}
	return identifiers
}

func contentText(rawContent json.RawMessage) string {
	if len(rawContent) == 0 {
		return ""
	}
	var plainText string
	if json.Unmarshal(rawContent, &plainText) == nil {
		return strings.TrimSpace(plainText)
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(rawContent, &blocks) != nil {
		return ""
	}
	parts := []string{}
	for _, block := range blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			parts = append(parts, strings.TrimSpace(block.Text))
		}
	}
	return strings.Join(parts, "\n")
}
