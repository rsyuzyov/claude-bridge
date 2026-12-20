package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadLatestTitleUsesNewestAIWithoutCustom(testingT *testing.T) {
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	content := strings.Join([]string{
		`{"type":"ai-title","aiTitle":"Первый заголовок","sessionId":"session-1"}`,
		`{"type":"user","message":{"role":"user","content":"Проверка"}}`,
		`{"type":"ai-title","aiTitle":"Изолированный тест моста","sessionId":"session-1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[]}}`,
	}, "\n") + "\n"
	if writeErr := os.WriteFile(transcriptPath, []byte(content), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	title, found := readLatestTitle(transcriptPath)
	if !found || title != "Изолированный тест моста" {
		testingT.Fatalf("unexpected title %q, found=%v", title, found)
	}
}

func TestReadLatestTitleChecksHeadOfLargeTranscript(testingT *testing.T) {
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	content := `{"type":"ai-title","aiTitle":"Начальный заголовок"}` + "\n" + strings.Repeat("{}\n", titleSearchBytes)
	if writeErr := os.WriteFile(transcriptPath, []byte(content), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	title, found := readLatestTitle(transcriptPath)
	if !found || title != "Начальный заголовок" {
		testingT.Fatalf("unexpected title %q, found=%v", title, found)
	}
}

func TestReadLatestTitlePrefersCustomOverNewerAI(testingT *testing.T) {
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	content := strings.Join([]string{
		`{"type":"custom-title","customTitle":"Мой заголовок","sessionId":"session-1"}`,
		`{"type":"ai-title","aiTitle":"Автоматический заголовок","sessionId":"session-1"}`,
	}, "\n") + "\n"
	if writeErr := os.WriteFile(transcriptPath, []byte(content), 0o600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	title, found := readLatestTitle(transcriptPath)
	if !found || title != "Мой заголовок" {
		testingT.Fatalf("unexpected title %q, found=%v", title, found)
	}
}
