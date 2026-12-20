package main

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestBuildUserMessageContentWithImageAndFile(testingT *testing.T) {
	attachmentRoot := testingT.TempDir()
	pngData := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	contentBlocks, buildErr := buildUserMessageContent("Проверь вложения", []incomingAttachment{
		{Name: "..\\..\\note.bin", MediaType: "application/octet-stream", Data: base64.StdEncoding.EncodeToString([]byte{0, 1, 2, 3})},
		{Name: "pixel.png", MediaType: "image/png", Data: pngData},
	}, attachmentRoot)
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	if len(contentBlocks) != 3 {
		testingT.Fatalf("unexpected content blocks: %#v", contentBlocks)
	}
	notes, notesOk := contentBlocks[1]["text"].(string)
	if !notesOk || !strings.Contains(notes, "Изображение из браузера: pixel.png") || !strings.Contains(notes, "Вложение из браузера сохранено") {
		testingT.Fatalf("attachment notes are incomplete: %#v", contentBlocks[1])
	}
	if contentBlocks[2]["type"] != "image" {
		testingT.Fatalf("image block was not appended: %#v", contentBlocks[2])
	}
	source, sourceOk := contentBlocks[2]["source"].(map[string]any)
	if !sourceOk || source["type"] != "base64" || source["media_type"] != "image/png" || source["data"] != pngData {
		testingT.Fatalf("wrong image source: %#v", contentBlocks[2]["source"])
	}
	savedFiles, readErr := os.ReadDir(attachmentRoot)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	if len(savedFiles) != 1 || !strings.HasSuffix(savedFiles[0].Name(), "-note.bin") {
		testingT.Fatalf("only the sanitized regular file should be saved: %#v", savedFiles)
	}
	savedContent, readErr := os.ReadFile(attachmentRoot + string(os.PathSeparator) + savedFiles[0].Name())
	if readErr != nil || string(savedContent) != string([]byte{0, 1, 2, 3}) {
		testingT.Fatalf("saved attachment differs: %q, %v", savedContent, readErr)
	}
}

func TestPrepareAttachmentsRejectsInvalidDataAndUnsupportedImage(testingT *testing.T) {
	if _, buildErr := buildUserMessageContent("", []incomingAttachment{{Name: "bad.txt", Data: "not base64"}}, testingT.TempDir()); buildErr == nil {
		testingT.Fatal("invalid base64 must be rejected")
	}
	heicData := base64.StdEncoding.EncodeToString([]byte("heic content"))
	if _, buildErr := buildUserMessageContent("", []incomingAttachment{{Name: "photo.heic", MediaType: "image/heic", Data: heicData}}, testingT.TempDir()); buildErr == nil || !strings.Contains(buildErr.Error(), "не поддерживается") {
		testingT.Fatalf("unsupported image must return a clear error, got %v", buildErr)
	}
}

func TestBuildUserMessageContentWithTextDocument(testingT *testing.T) {
	contentBlocks, buildErr := buildUserMessageContent("", []incomingAttachment{
		{Name: "notes.txt", MediaType: "text/plain", Data: base64.StdEncoding.EncodeToString([]byte("первая строка\nвторая строка"))},
	}, testingT.TempDir())
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	if len(contentBlocks) != 2 || contentBlocks[1]["type"] != "document" || contentBlocks[1]["title"] != "notes.txt" {
		testingT.Fatalf("text document was not inlined: %#v", contentBlocks)
	}
	source, sourceOk := contentBlocks[1]["source"].(map[string]any)
	if !sourceOk || source["type"] != "text" || source["media_type"] != "text/plain" || source["data"] != "первая строка\nвторая строка" {
		testingT.Fatalf("wrong text document source: %#v", contentBlocks[1])
	}
}

func TestSmallPDFIsInlined(testingT *testing.T) {
	pdfContent := []byte("%PDF-1.5\n%%EOF\n")
	encodedPDF := base64.StdEncoding.EncodeToString(pdfContent)
	attachmentRoot := testingT.TempDir()
	contentBlocks, buildErr := buildUserMessageContent("", []incomingAttachment{
		{Name: "document.pdf", MediaType: "application/pdf", Data: encodedPDF},
	}, attachmentRoot)
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	if len(contentBlocks) != 2 || contentBlocks[1]["type"] != "document" || contentBlocks[1]["title"] != "document.pdf" {
		testingT.Fatalf("small PDF must be an inline document: %#v", contentBlocks)
	}
	source, sourceOk := contentBlocks[1]["source"].(map[string]any)
	if !sourceOk || source["type"] != "base64" || source["media_type"] != "application/pdf" || source["data"] != encodedPDF {
		testingT.Fatalf("wrong PDF source: %#v", contentBlocks[1]["source"])
	}
	savedFiles, readErr := os.ReadDir(attachmentRoot)
	if readErr != nil || len(savedFiles) != 0 {
		testingT.Fatalf("small PDF must not be saved: %#v, %v", savedFiles, readErr)
	}
}

func TestLargePDFUsesSavedPath(testingT *testing.T) {
	pdfContent := append([]byte("%PDF-1.5\n"), make([]byte, maxInlineAttachmentBytes+1)...)
	attachmentRoot := testingT.TempDir()
	contentBlocks, buildErr := buildUserMessageContent("", []incomingAttachment{
		{Name: "document.pdf", MediaType: "application/pdf", Data: base64.StdEncoding.EncodeToString(pdfContent)},
	}, attachmentRoot)
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	if len(contentBlocks) != 1 || contentBlocks[0]["type"] != "text" {
		testingT.Fatalf("large PDF must use a saved path: %#v", contentBlocks)
	}
	note, noteOk := contentBlocks[0]["text"].(string)
	if !noteOk || !strings.Contains(note, "Открой сохраненный файл инструментом Read") {
		testingT.Fatalf("saved PDF must include a Read instruction: %#v", contentBlocks[0])
	}
	savedFiles, readErr := os.ReadDir(attachmentRoot)
	if readErr != nil || len(savedFiles) != 1 || !strings.HasSuffix(savedFiles[0].Name(), "-document.pdf") {
		testingT.Fatalf("large PDF was not saved: %#v, %v", savedFiles, readErr)
	}
}

func TestLargeImageUsesSavedPathCompatibleWithRunningWrapper(testingT *testing.T) {
	largeJPEG := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, maxInlineAttachmentBytes+1)...)
	attachmentRoot := testingT.TempDir()
	contentBlocks, buildErr := buildUserMessageContent("", []incomingAttachment{
		{Name: "large.jpg", MediaType: "image/jpeg", Data: base64.StdEncoding.EncodeToString(largeJPEG)},
	}, attachmentRoot)
	if buildErr != nil {
		testingT.Fatal(buildErr)
	}
	if len(contentBlocks) != 1 || contentBlocks[0]["type"] != "text" {
		testingT.Fatalf("large image must use a path instead of a large stream frame: %#v", contentBlocks)
	}
	note, noteOk := contentBlocks[0]["text"].(string)
	if !noteOk || !strings.Contains(note, "Открой сохраненный файл инструментом Read") || !strings.Contains(note, "учти изображение при ответе") {
		testingT.Fatalf("saved image must include an explicit Read instruction: %#v", contentBlocks[0])
	}
	savedFiles, readErr := os.ReadDir(attachmentRoot)
	if readErr != nil || len(savedFiles) != 1 || !strings.HasSuffix(savedFiles[0].Name(), "-large.jpg") {
		testingT.Fatalf("large image was not saved: %#v, %v", savedFiles, readErr)
	}
}
