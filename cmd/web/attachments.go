package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxSendBodyBytes = 32 * 1024 * 1024
const maxAttachments = 4
const maxAttachmentBytes = 10 * 1024 * 1024
const maxTotalAttachmentBytes = 20 * 1024 * 1024

// Суммарный запас оставляет кадр заметно меньше лимита 1 МиБ у уже запущенных wrapper.
const maxInlineAttachmentBytes = 512 * 1024

type incomingAttachment struct {
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Data      string `json:"data"`
}

type preparedAttachment struct {
	Name        string
	MediaType   string
	EncodedData string
	Content     []byte
}

func buildUserMessageContent(text string, attachments []incomingAttachment, attachmentRoot string) ([]map[string]any, error) {
	prepared, prepareErr := prepareAttachments(attachments)
	if prepareErr != nil {
		return nil, prepareErr
	}
	contentBlocks := []map[string]any{}
	if strings.TrimSpace(text) != "" {
		contentBlocks = append(contentBlocks, map[string]any{"type": "text", "text": strings.TrimSpace(text)})
	}
	attachmentNotes := []string{}
	inlineBlocks := []map[string]any{}
	remainingInlineBytes := maxInlineAttachmentBytes
	for _, attachment := range prepared {
		inlineBlock, inlineNote := makeInlineAttachmentBlock(attachment)
		if inlineBlock != nil && len(attachment.Content) <= remainingInlineBytes {
			attachmentNotes = append(attachmentNotes, inlineNote)
			inlineBlocks = append(inlineBlocks, inlineBlock)
			remainingInlineBytes -= len(attachment.Content)
			continue
		}
		savedPath, saveErr := saveIncomingAttachment(attachmentRoot, attachment)
		if saveErr != nil {
			return nil, saveErr
		}
		attachmentNotes = append(attachmentNotes, savedAttachmentNote(attachment, savedPath))
	}
	if len(attachmentNotes) > 0 {
		contentBlocks = append(contentBlocks, map[string]any{"type": "text", "text": strings.Join(attachmentNotes, "\n")})
	}
	contentBlocks = append(contentBlocks, inlineBlocks...)
	if len(contentBlocks) == 0 {
		return nil, fmt.Errorf("пустое сообщение")
	}
	return contentBlocks, nil
}

// PDF до бюджета встраивается блоком document. Большой PDF остается файлом:
// уже запущенный wrapper принимает inject-кадр только до 1 МиБ.
func makeInlineAttachmentBlock(attachment preparedAttachment) (map[string]any, string) {
	if supportedImageMediaType(attachment.MediaType) {
		return map[string]any{
			"type": "image",
			"source": map[string]any{
				"type":       "base64",
				"media_type": attachment.MediaType,
				"data":       attachment.EncodedData,
			},
		}, "Изображение из браузера: " + attachment.Name
	}
	if attachment.MediaType == "text/plain" && utf8.Valid(attachment.Content) {
		return map[string]any{
			"type":  "document",
			"title": attachment.Name,
			"source": map[string]any{
				"type":       "text",
				"media_type": attachment.MediaType,
				"data":       string(attachment.Content),
			},
		}, "Текстовый файл из браузера: " + attachment.Name
	}
	if attachment.MediaType == "application/pdf" {
		return map[string]any{
			"type":  "document",
			"title": attachment.Name,
			"source": map[string]any{
				"type":       "base64",
				"media_type": attachment.MediaType,
				"data":       attachment.EncodedData,
			},
		}, "PDF из браузера: " + attachment.Name
	}
	return nil, ""
}

func savedAttachmentNote(attachment preparedAttachment, savedPath string) string {
	if supportedImageMediaType(attachment.MediaType) {
		return "Пользователь прикрепил изображение " + attachment.Name + ". Открой сохраненный файл инструментом Read и учти изображение при ответе: " + savedPath
	}
	if attachment.MediaType == "application/pdf" {
		return "Пользователь прикрепил PDF " + attachment.Name + ". Открой сохраненный файл инструментом Read и учти документ при ответе: " + savedPath
	}
	return "Вложение из браузера сохранено на компьютере: " + savedPath + " — путь доступен инструменту Read."
}

func prepareAttachments(attachments []incomingAttachment) ([]preparedAttachment, error) {
	if len(attachments) > maxAttachments {
		return nil, fmt.Errorf("не больше %d вложений за одно сообщение", maxAttachments)
	}
	prepared := []preparedAttachment{}
	totalBytes := 0
	for _, attachment := range attachments {
		if strings.TrimSpace(attachment.Data) == "" {
			return nil, fmt.Errorf("пустое вложение %s", attachment.Name)
		}
		decoded, decodeErr := base64.StdEncoding.DecodeString(attachment.Data)
		if decodeErr != nil {
			return nil, fmt.Errorf("вложение %s не в base64", attachment.Name)
		}
		if len(decoded) == 0 {
			return nil, fmt.Errorf("пустое вложение %s", attachment.Name)
		}
		if len(decoded) > maxAttachmentBytes {
			return nil, fmt.Errorf("вложение %s больше 10 МБ", attachment.Name)
		}
		totalBytes += len(decoded)
		if totalBytes > maxTotalAttachmentBytes {
			return nil, fmt.Errorf("общий размер вложений больше 20 МБ")
		}
		mediaType, mediaErr := resolveAttachmentMediaType(attachment.MediaType, decoded)
		if mediaErr != nil {
			return nil, fmt.Errorf("%s: %w", attachment.Name, mediaErr)
		}
		prepared = append(prepared, preparedAttachment{
			Name:        cleanAttachmentName(attachment.Name),
			MediaType:   mediaType,
			EncodedData: attachment.Data,
			Content:     decoded,
		})
	}
	return prepared, nil
}

func resolveAttachmentMediaType(declared string, content []byte) (string, error) {
	declared = strings.ToLower(strings.TrimSpace(strings.Split(declared, ";")[0]))
	if declared == "image/jpg" {
		declared = "image/jpeg"
	}
	detected := strings.ToLower(http.DetectContentType(content))
	detected = strings.TrimSpace(strings.Split(detected, ";")[0])
	if strings.HasPrefix(declared, "image/") {
		if !supportedImageMediaType(declared) {
			return "", fmt.Errorf("формат изображения %s не поддерживается", declared)
		}
		if detected != declared {
			return "", fmt.Errorf("содержимое не соответствует %s", declared)
		}
		return declared, nil
	}
	if supportedImageMediaType(detected) {
		return detected, nil
	}
	return detected, nil
}

func supportedImageMediaType(mediaType string) bool {
	switch mediaType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func cleanAttachmentName(name string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	cleaned := strings.Map(func(character rune) rune {
		if unicode.IsControl(character) {
			return '_'
		}
		switch character {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '_'
		default:
			return character
		}
	}, path.Base(normalized))
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" || cleaned == "." {
		return "attachment.bin"
	}
	runes := []rune(cleaned)
	if len(runes) > 120 {
		cleaned = string(runes[:120])
	}
	return cleaned
}

func saveIncomingAttachment(attachmentRoot string, attachment preparedAttachment) (string, error) {
	if mkdirErr := os.MkdirAll(attachmentRoot, 0o750); mkdirErr != nil {
		return "", mkdirErr
	}
	randomBytes := make([]byte, 8)
	if _, randomErr := rand.Read(randomBytes); randomErr != nil {
		return "", randomErr
	}
	savedPath := filepath.Join(attachmentRoot, hex.EncodeToString(randomBytes)+"-"+attachment.Name)
	file, openErr := os.OpenFile(savedPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if openErr != nil {
		return "", openErr
	}
	if _, writeErr := file.Write(attachment.Content); writeErr != nil {
		file.Close()
		return "", writeErr
	}
	if closeErr := file.Close(); closeErr != nil {
		return "", closeErr
	}
	return savedPath, nil
}
