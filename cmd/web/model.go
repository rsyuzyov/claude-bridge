package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const modelAnswerTimeout = 8 * time.Second

type modelOption struct {
	Value         string `json:"value"`
	ResolvedModel string `json:"resolvedModel,omitempty"`
	DisplayName   string `json:"displayName"`
	Description   string `json:"description,omitempty"`
	Disabled      bool   `json:"disabled,omitempty"`
}

type teeCursor struct {
	Path   string
	Offset int64
}

type controlAnswer struct {
	Subtype   string
	RequestID string
	Payload   json.RawMessage
	Error     string
	ErrorCode string
}

type controlEnvelope struct {
	Type     string `json:"type"`
	Response struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"`
		Payload   json.RawMessage `json:"response"`
		Error     string          `json:"error"`
		ErrorCode string          `json:"error_code"`
	} `json:"response"`
}

func handleModels(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	processID, pidErr := parseProcessID(request.URL.Query().Get("pid"))
	if pidErr != nil {
		http.Error(response, "pid", http.StatusBadRequest)
		return
	}
	session, found := findSession(processID)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	models, currentModel, catalogErr := requestModelCatalog(session)
	if catalogErr != nil {
		http.Error(response, catalogErr.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{
		"ok":      true,
		"pid":     session.Pid,
		"current": currentModel,
		"models":  models,
	})
}

func handleSetModel(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(response, "POST", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Pid   int    `json:"pid"`
		Model string `json:"model"`
	}
	request.Body = http.MaxBytesReader(response, request.Body, 64*1024)
	if json.NewDecoder(request.Body).Decode(&body) != nil || body.Pid <= 0 {
		http.Error(response, "pid and model", http.StatusBadRequest)
		return
	}
	modelName, cleanErr := cleanModelName(body.Model)
	if cleanErr != nil {
		http.Error(response, cleanErr.Error(), http.StatusBadRequest)
		return
	}
	session, found := findSession(body.Pid)
	if !found {
		http.Error(response, "session not live", http.StatusNotFound)
		return
	}
	if switchErr := requestModelSwitch(session, modelName); switchErr != nil {
		http.Error(response, switchErr.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(response, map[string]any{"ok": true, "pid": session.Pid, "model": modelName})
}

func requestModelCatalog(session sessionMap) ([]modelOption, string, error) {
	frame, requestID, buildErr := buildListModelsFrame()
	if buildErr != nil {
		return nil, "", buildErr
	}
	cursor := captureTeeCursor(session.Pid)
	if injectErr := injectFrame(session, frame); injectErr != nil {
		return nil, "", injectErr
	}
	answer, waitErr := waitForControlAnswer(session.Pid, requestID, cursor, modelAnswerTimeout)
	if waitErr != nil {
		return nil, "", waitErr
	}
	if failure := answer.failure(); failure != nil {
		return nil, "", failure
	}
	models, parseErr := parseModelCatalog(answer.Payload)
	if parseErr != nil {
		return nil, "", parseErr
	}
	return models, currentCatalogValue(models, latestSelectedModel(cursor.Path)), nil
}

func requestModelSwitch(session sessionMap, modelName string) error {
	frame, requestID, buildErr := buildSetModelFrame(modelName)
	if buildErr != nil {
		return buildErr
	}
	cursor := captureTeeCursor(session.Pid)
	if injectErr := injectFrame(session, frame); injectErr != nil {
		return injectErr
	}
	answer, waitErr := waitForControlAnswer(session.Pid, requestID, cursor, modelAnswerTimeout)
	if waitErr != nil {
		return waitErr
	}
	return answer.failure()
}

func buildListModelsFrame() (map[string]any, string, error) {
	requestID, identifierErr := newControlRequestID()
	if identifierErr != nil {
		return nil, "", identifierErr
	}
	frame := map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request": map[string]any{
			"subtype": "list_models",
		},
	}
	return frame, requestID, nil
}

func buildSetModelFrame(modelName string) (map[string]any, string, error) {
	cleanName, cleanErr := cleanModelName(modelName)
	if cleanErr != nil {
		return nil, "", cleanErr
	}
	requestID, identifierErr := newControlRequestID()
	if identifierErr != nil {
		return nil, "", identifierErr
	}
	frame := map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request": map[string]any{
			"subtype": "set_model",
			"model":   cleanName,
		},
	}
	return frame, requestID, nil
}

func cleanModelName(raw string) (string, error) {
	modelName := strings.TrimSpace(raw)
	if modelName == "" {
		return "", errors.New("укажите модель")
	}
	if len(modelName) > 80 {
		return "", errors.New("имя модели слишком длинное")
	}
	for _, character := range modelName {
		if character < 0x20 || character == 0x7f {
			return "", errors.New("имя модели содержит управляющий символ")
		}
	}
	return modelName, nil
}

func parseProcessID(raw string) (int, error) {
	processID := 0
	if _, scanErr := fmt.Sscanf(raw, "%d", &processID); scanErr != nil || processID <= 0 || fmt.Sprintf("%d", processID) != raw {
		return 0, errors.New("pid")
	}
	return processID, nil
}

func parseModelCatalog(payload json.RawMessage) ([]modelOption, error) {
	if len(payload) == 0 || string(payload) == "null" {
		return nil, errors.New("пустой ответ списка моделей")
	}
	var body struct {
		Models []modelOption `json:"models"`
	}
	if unmarshalErr := json.Unmarshal(payload, &body); unmarshalErr != nil {
		return nil, fmt.Errorf("ответ списка моделей не разобран: %w", unmarshalErr)
	}
	if body.Models == nil {
		return nil, errors.New("в ответе нет списка моделей")
	}
	return body.Models, nil
}

func (answer controlAnswer) failure() error {
	if answer.Subtype == "success" {
		return nil
	}
	if answer.Error != "" {
		return errors.New(answer.Error)
	}
	if answer.ErrorCode != "" {
		return errors.New(answer.ErrorCode)
	}
	return errors.New("сессия отклонила запрос модели")
}

func captureTeeCursor(processID int) teeCursor {
	teePath := latestTeePath(processID)
	if teePath == "" {
		return teeCursor{}
	}
	info, statErr := os.Stat(teePath)
	if statErr != nil {
		return teeCursor{Path: teePath}
	}
	return teeCursor{Path: teePath, Offset: info.Size()}
}

func latestTeePath(processID int) string {
	matches, globErr := filepath.Glob(filepath.Join(logDir, fmt.Sprintf("session-%d-*.jsonl", processID)))
	if globErr != nil || len(matches) == 0 {
		return ""
	}
	sortTeePaths(matches)
	return matches[len(matches)-1]
}

func waitForControlAnswer(processID int, requestID string, cursor teeCursor, timeout time.Duration) (controlAnswer, error) {
	deadline := time.Now().Add(timeout)
	for {
		answer, found, readErr := readControlAnswerSince(processID, requestID, cursor)
		if found {
			return answer, nil
		}
		if readErr != nil {
			return controlAnswer{}, readErr
		}
		if time.Now().After(deadline) {
			return controlAnswer{}, errors.New("сессия не ответила на запрос модели")
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func readControlAnswerSince(processID int, requestID string, cursor teeCursor) (controlAnswer, bool, error) {
	teePath := cursor.Path
	offset := cursor.Offset
	if teePath == "" {
		teePath = latestTeePath(processID)
		offset = 0
	}
	if teePath == "" {
		return controlAnswer{}, false, nil
	}
	file, openErr := os.Open(teePath)
	if openErr != nil {
		if os.IsNotExist(openErr) {
			return controlAnswer{}, false, nil
		}
		return controlAnswer{}, false, openErr
	}
	defer file.Close()
	info, statErr := file.Stat()
	if statErr != nil {
		return controlAnswer{}, false, statErr
	}
	if info.Size() < offset {
		offset = 0
	}
	if info.Size() == offset {
		return controlAnswer{}, false, nil
	}
	if _, seekErr := file.Seek(offset, io.SeekStart); seekErr != nil {
		return controlAnswer{}, false, seekErr
	}
	growth, readErr := io.ReadAll(file)
	if readErr != nil {
		return controlAnswer{}, false, readErr
	}
	answer, found := controlAnswerFromTee(string(growth), requestID)
	return answer, found, nil
}

func controlAnswerFromTee(raw string, requestID string) (controlAnswer, bool) {
	stdout := stdoutSince(raw)
	for _, line := range completeLines(stdout) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var envelope controlEnvelope
		if json.Unmarshal([]byte(line), &envelope) != nil {
			continue
		}
		if envelope.Type != "control_response" || envelope.Response.RequestID != requestID {
			continue
		}
		return controlAnswer{
			Subtype:   envelope.Response.Subtype,
			RequestID: envelope.Response.RequestID,
			Payload:   envelope.Response.Payload,
			Error:     envelope.Response.Error,
			ErrorCode: envelope.Response.ErrorCode,
		}, true
	}
	return controlAnswer{}, false
}

func stdoutSince(raw string) string {
	var stdout strings.Builder
	for _, line := range completeLines(raw) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var record teeRecord
		if json.Unmarshal([]byte(line), &record) != nil || record.Lane != "out" {
			continue
		}
		stdout.WriteString(record.Data)
	}
	return stdout.String()
}

func completeLines(raw string) []string {
	if raw == "" {
		return nil
	}
	if !strings.HasSuffix(raw, "\n") {
		cut := strings.LastIndex(raw, "\n")
		if cut < 0 {
			return nil
		}
		raw = raw[:cut]
	}
	return strings.Split(raw, "\n")
}

func latestAssistantModel(teePath string) string {
	if teePath == "" {
		return ""
	}
	file, openErr := os.Open(teePath)
	if openErr != nil {
		return ""
	}
	defer file.Close()
	info, statErr := file.Stat()
	if statErr != nil {
		return ""
	}
	offset := int64(0)
	const tailBytes = 512 * 1024
	if info.Size() > tailBytes {
		offset = info.Size() - tailBytes
	}
	if _, seekErr := file.Seek(offset, io.SeekStart); seekErr != nil {
		return ""
	}
	tail, readErr := io.ReadAll(file)
	if readErr != nil {
		return ""
	}
	modelName := ""
	for _, line := range completeLines(stdoutSince(string(tail))) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var frame struct {
			Type    string `json:"type"`
			Message struct {
				Model string `json:"model"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &frame) != nil || frame.Type != "assistant" {
			continue
		}
		if strings.TrimSpace(frame.Message.Model) != "" {
			modelName = strings.TrimSpace(frame.Message.Model)
		}
	}
	return modelName
}

const selectedModelTailBytes = 2 * 1024 * 1024

func latestSelectedModel(teePath string) string {
	return selectedModelFromTee(readTeeTail(teePath, selectedModelTailBytes))
}

func readTeeTail(teePath string, tailBytes int64) string {
	if teePath == "" || tailBytes <= 0 {
		return ""
	}
	file, openErr := os.Open(teePath)
	if openErr != nil {
		return ""
	}
	defer file.Close()
	info, statErr := file.Stat()
	if statErr != nil {
		return ""
	}
	offset := int64(0)
	if info.Size() > tailBytes {
		offset = info.Size() - tailBytes
	}
	if _, seekErr := file.Seek(offset, io.SeekStart); seekErr != nil {
		return ""
	}
	tail, readErr := io.ReadAll(file)
	if readErr != nil {
		return ""
	}
	return string(tail)
}

func selectedModelFromTee(raw string) string {
	laneBuffers := map[string]string{}
	selectedModel := ""
	for _, line := range completeLines(raw) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var record teeRecord
		if json.Unmarshal([]byte(line), &record) != nil || record.Data == "" {
			continue
		}
		if record.Lane != "out" && record.Lane != "in" && record.Lane != "inject" {
			continue
		}
		for _, frameLine := range framesFromLane(laneBuffers, record.Lane, record.Data) {
			if nextModel := modelFromFrame(record.Lane, frameLine); nextModel != "" {
				selectedModel = nextModel
			}
		}
	}
	return selectedModel
}

func framesFromLane(laneBuffers map[string]string, lane string, data string) []string {
	if lane == "inject" {
		return strings.Split(data, "\n")
	}
	combined := laneBuffers[lane] + data
	lines := strings.Split(combined, "\n")
	laneBuffers[lane] = lines[len(lines)-1]
	return lines[:len(lines)-1]
}

func modelFromFrame(lane string, frameLine string) string {
	frameLine = strings.TrimSpace(frameLine)
	if !strings.HasPrefix(frameLine, "{") {
		return ""
	}
	if lane == "out" {
		var frame struct {
			Type    string `json:"type"`
			Message struct {
				Model string `json:"model"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(frameLine), &frame) != nil || frame.Type != "assistant" {
			return ""
		}
		return strings.TrimSpace(frame.Message.Model)
	}
	if lane != "in" && lane != "inject" {
		return ""
	}
	var frame struct {
		Type    string `json:"type"`
		Request struct {
			Subtype  string `json:"subtype"`
			Model    string `json:"model"`
			Settings struct {
				Model string `json:"model"`
			} `json:"settings"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(frameLine), &frame) != nil || frame.Type != "control_request" {
		return ""
	}
	switch frame.Request.Subtype {
	case "set_model":
		return strings.TrimSpace(frame.Request.Model)
	case "apply_flag_settings":
		return strings.TrimSpace(frame.Request.Settings.Model)
	default:
		return ""
	}
}

func currentCatalogValue(models []modelOption, currentModel string) string {
	currentModel = strings.TrimSpace(currentModel)
	if currentModel == "" {
		return ""
	}
	for _, model := range models {
		if strings.EqualFold(model.Value, currentModel) || strings.EqualFold(model.ResolvedModel, currentModel) {
			return model.Value
		}
	}
	foldedCurrent := strings.ToLower(currentModel)
	for _, model := range models {
		displayName := strings.TrimSpace(model.DisplayName)
		if displayName == "" {
			continue
		}
		if strings.EqualFold(displayName, currentModel) {
			return model.Value
		}
		foldedDisplay := strings.ToLower(displayName)
		if !strings.HasPrefix(foldedDisplay, foldedCurrent) {
			continue
		}
		remainder := displayName[len(currentModel):]
		next, _ := utf8.DecodeRuneInString(remainder)
		if next == utf8.RuneError || isModelNameRune(next) {
			continue
		}
		return model.Value
	}
	return currentModel
}

func isModelNameRune(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character) || strings.ContainsRune(".-_[]", character)
}
