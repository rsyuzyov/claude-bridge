package main

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var imageSourceRefPattern = regexp.MustCompile(`^\[Image: source: (.+?)(?:, original [0-9]+x[0-9]+(?:, displayed at [0-9]+x[0-9]+)?(?:\. Multiply coordinates by [0-9.]+ to map to original image\.)?)?\]$`)

type contentPiece struct {
	Kind           string
	Text           string
	Title          string
	Command        string
	ToolUseID      string
	ImageID        string
	ImageMediaType string
	ImageWidth     int
	ImageHeight    int
	ImageName      string
	imageContent   []byte
}

func walkContent(rawContent json.RawMessage) []contentPiece {
	if len(rawContent) == 0 {
		return nil
	}
	var plainText string
	if json.Unmarshal(rawContent, &plainText) == nil {
		plainText = strings.TrimSpace(plainText)
		if plainText == "" {
			return nil
		}
		return []contentPiece{{Kind: "message", Text: plainText}}
	}
	var blocks []json.RawMessage
	if json.Unmarshal(rawContent, &blocks) != nil {
		return nil
	}
	pieces := []contentPiece{}
	for _, rawBlock := range blocks {
		var block struct {
			Type      string          `json:"type"`
			Text      string          `json:"text"`
			Thinking  string          `json:"thinking"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
			Source    json.RawMessage `json:"source"`
		}
		if json.Unmarshal(rawBlock, &block) != nil {
			continue
		}
		switch block.Type {
		case "text":
			text := strings.TrimSpace(block.Text)
			if text == "" || strings.Contains(text, "Base directory for this skill:") {
				continue
			}
			if refMatch := imageSourceRefPattern.FindStringSubmatch(text); refMatch != nil {
				pieces = append(pieces, contentPiece{Kind: "image_ref", Text: text, ImageName: filepath.Base(strings.ReplaceAll(strings.TrimSpace(refMatch[1]), `\`, "/"))})
				continue
			}
			pieces = append(pieces, contentPiece{Kind: "message", Text: text})
		case "thinking":
			thinking := strings.TrimSpace(block.Thinking)
			if thinking != "" {
				pieces = append(pieces, contentPiece{Kind: "thinking", Title: "Thinking", Text: capRunes(thinking, 8000)})
			}
		case "tool_use":
			if block.Name == "AskUserQuestion" {
				continue
			}
			title, command := toolHeading(block.Name, block.Input)
			pieces = append(pieces, contentPiece{
				Kind:      "tool",
				Title:     title,
				Command:   capRunes(command, 4000),
				ToolUseID: block.ID,
			})
		case "tool_result":
			pieces = append(pieces, contentPiece{
				Kind:      "tool_result",
				ToolUseID: block.ToolUseID,
				Text:      capRunes(strings.TrimSpace(contentText(block.Content)), 12000),
			})
		case "image":
			if imagePiece, ok := parseImagePiece(block.Source); ok {
				pieces = append(pieces, imagePiece)
			}
		}
	}
	return pieces
}

func toolHeading(toolName string, rawInput json.RawMessage) (string, string) {
	fields := map[string]any{}
	if json.Unmarshal(rawInput, &fields) != nil {
		return toolName, ""
	}
	if toolName == "Skill" {
		return strings.TrimSpace(firstString(fields, "skill") + " skill"), ""
	}
	hint := firstString(fields, "description", "pattern", "file_path", "path")
	command := firstString(fields, "command")
	if hint == "" && command != "" {
		hint = firstLine(command)
	}
	if hint == "" {
		return toolName, command
	}
	if command == "" {
		command = firstString(fields, "file_path", "pattern", "path")
	}
	if filePath := firstString(fields, "file_path"); filePath != "" && hint == filePath {
		hint = filepath.Base(filePath)
		command = filePath
	}
	return strings.TrimSpace(toolName + " " + hint), command
}

func firstString(fields map[string]any, names ...string) string {
	for _, name := range names {
		value, ok := fields[name].(string)
		if ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if index := strings.IndexAny(text, "\r\n"); index >= 0 {
		text = text[:index]
	}
	return capRunes(text, 120)
}

func capRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "\n… обрезано"
}

// appendWalked раскладывает блоки одного кадра в ленту. imageIndexesByUUID
// связывает записи-заглушки вида "[Image: source: путь]" с чипами кадра-родителя:
// у такой записи parentUuid указывает на кадр с блоками image, а имя файла
// переносится в чип. Заглушка без родителя с изображениями остается обычным текстом.
func appendWalked(events *[]feedItem, toolRowIndexes map[string]int, imageIndexesByUUID map[string][]int, sequence *int, idPrefix string, role string, at int64, rawContent json.RawMessage, sourceUUID string, parentUUID string) {
	pieces := walkContent(rawContent)
	imageOrdinal := 0
	refPieces := []contentPiece{}
	appendPiece := func(piece contentPiece) {
		*sequence++
		item := feedItem{
			ID:             idPrefix + strconv.Itoa(*sequence),
			Kind:           piece.Kind,
			Role:           role,
			Text:           piece.Text,
			Title:          piece.Title,
			Command:        piece.Command,
			At:             at,
			ToolUseID:      piece.ToolUseID,
			ImageID:        piece.ImageID,
			ImageMediaType: piece.ImageMediaType,
			ImageWidth:     piece.ImageWidth,
			ImageHeight:    piece.ImageHeight,
			imageContent:   piece.imageContent,
			imageOrdinal:   imageOrdinal,
			sourceUUID:     sourceUUID,
		}
		if piece.Kind != "message" && piece.Kind != "image" {
			item.Role = ""
		}
		*events = append(*events, item)
		if piece.Kind == "tool" && piece.ToolUseID != "" {
			toolRowIndexes[piece.ToolUseID] = len(*events) - 1
		}
		if piece.Kind == "image" && sourceUUID != "" {
			imageIndexesByUUID[sourceUUID] = append(imageIndexesByUUID[sourceUUID], len(*events)-1)
		}
	}
	for _, piece := range pieces {
		if piece.Kind == "tool_result" {
			if index, found := toolRowIndexes[piece.ToolUseID]; found && piece.Text != "" {
				(*events)[index].Text = piece.Text
			}
			continue
		}
		if piece.Kind == "image_ref" {
			refPieces = append(refPieces, piece)
			continue
		}
		if piece.Kind == "image" {
			imageOrdinal++
		}
		appendPiece(piece)
	}
	refOwnerUUID := parentUUID
	if refOwnerUUID == "" {
		refOwnerUUID = sourceUUID
	}
	for _, refPiece := range refPieces {
		if queue := imageIndexesByUUID[refOwnerUUID]; len(queue) > 0 {
			(*events)[queue[0]].ImageName = refPiece.ImageName
			imageIndexesByUUID[refOwnerUUID] = queue[1:]
			continue
		}
		appendPiece(contentPiece{Kind: "message", Text: refPiece.Text})
	}
}

func appendCompact(events *[]feedItem, sequence *int, idPrefix string, at int64, rawContent json.RawMessage, sourceUUID string) {
	compactText := contentText(rawContent)
	if compactText == "" {
		return
	}
	*sequence++
	*events = append(*events, feedItem{
		ID:         idPrefix + strconv.Itoa(*sequence),
		Kind:       "compact",
		Title:      "Compact — продолжение сессии",
		Text:       capRunes(compactText, 30000),
		At:         at,
		sourceUUID: sourceUUID,
	})
}

func applyToolResults(events []feedItem, toolRowIndexes map[string]int, rawContent json.RawMessage) {
	for _, piece := range walkContent(rawContent) {
		if piece.Kind != "tool_result" || piece.Text == "" {
			continue
		}
		if index, found := toolRowIndexes[piece.ToolUseID]; found {
			events[index].Text = piece.Text
		}
	}
}
