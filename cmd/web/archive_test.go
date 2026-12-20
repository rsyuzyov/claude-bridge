package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const archiveTestSessionID = "123e4567-e89b-42d3-a456-426614174000"
const archiveTestSessionOther = "223e4567-e89b-42d3-a456-426614174001"

// writeArchiveTranscript раскладывает строки транскрипта по проекту внутри корня.
func writeArchiveTranscript(testingT *testing.T, root string, projectDir string, fileName string, lines []string) string {
	testingT.Helper()
	projectPath := filepath.Join(root, projectDir)
	if mkdirErr := os.MkdirAll(projectPath, 0o755); mkdirErr != nil {
		testingT.Fatalf("mkdir: %v", mkdirErr)
	}
	transcriptPath := filepath.Join(projectPath, fileName)
	if writeErr := os.WriteFile(transcriptPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); writeErr != nil {
		testingT.Fatalf("write transcript: %v", writeErr)
	}
	return transcriptPath
}

func archiveDialogueLines(cwd string) []string {
	return []string{
		fmt.Sprintf(`{"type":"user","timestamp":"2026-10-01T10:00:00Z","cwd":%q,"uuid":"u1","message":{"role":"user","content":"привет"}}`, cwd),
		fmt.Sprintf(`{"type":"assistant","timestamp":"2026-10-01T10:05:00Z","cwd":%q,"uuid":"a1","message":{"role":"assistant","content":[{"type":"text","text":"здравствуй"}]}}`, cwd),
	}
}

func archiveDialogAtFixture() int64 {
	return time.Date(2026, 10, 1, 10, 5, 0, 0, time.UTC).UnixMilli()
}

func TestArchiveCatalogListsTopLevelSessionsOnly(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "-c-users-dev-proj", archiveTestSessionID+".jsonl", archiveDialogueLines(`C:\Users\dev\proj`))

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()

	if len(sessions) != 1 {
		testingT.Fatalf("expected 1 archived session, got %#v", sessions)
	}
	if sessions[0].SessionID != archiveTestSessionID {
		testingT.Fatalf("unexpected sessionId: %#v", sessions[0])
	}
	if sessions[0].Cwd != `C:\Users\dev\proj` {
		testingT.Fatalf("cwd must come from transcript lines: %#v", sessions[0])
	}
	if sessions[0].Project != "proj" {
		testingT.Fatalf("project label mismatch: %#v", sessions[0])
	}
	if sessions[0].DialogAt != archiveDialogAtFixture() {
		testingT.Fatalf("dialogAt = %d, want %d", sessions[0].DialogAt, archiveDialogAtFixture())
	}
}

func TestArchiveCatalogSkipsSubagentsAndInvalidNames(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	// Транскрипт сабагента во вложенном каталоге — не верхний уровень.
	writeArchiveTranscript(testingT, root, filepath.Join("proj", "subagents"), archiveTestSessionOther+".jsonl", archiveDialogueLines("/home/dev/proj"))
	// Служебные и невалидные имена не проходят sessionIDPattern.
	writeArchiveTranscript(testingT, root, "proj", "agent-a1b2c3.jsonl", archiveDialogueLines("/home/dev/proj"))
	writeArchiveTranscript(testingT, root, "proj", "not a session.jsonl", archiveDialogueLines("/home/dev/proj"))
	// Файл без диалога (только system-события) не считается сессией.
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionOther+".jsonl", []string{
		`{"type":"system","subtype":"init","timestamp":"2026-10-01T09:00:00Z","cwd":"/home/dev/proj"}`,
	})

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()

	if len(sessions) != 1 || sessions[0].SessionID != archiveTestSessionID {
		testingT.Fatalf("only the top-level dialogue session must be listed: %#v", sessions)
	}
}

func TestArchiveCatalogSkipsSymlinks(testingT *testing.T) {
	root := testingT.TempDir()
	target := writeArchiveTranscript(testingT, testingT.TempDir(), "outside", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	projectPath := filepath.Join(root, "proj")
	if mkdirErr := os.MkdirAll(projectPath, 0o755); mkdirErr != nil {
		testingT.Fatalf("mkdir: %v", mkdirErr)
	}
	linkPath := filepath.Join(projectPath, archiveTestSessionOther+".jsonl")
	if linkErr := os.Symlink(target, linkPath); linkErr != nil {
		testingT.Skipf("symlinks unavailable here: %v", linkErr)
	}

	catalog := newArchiveCatalog([]string{root})
	if sessions := catalog.refresh(); len(sessions) != 0 {
		testingT.Fatalf("symlinked transcripts outside the root must be skipped: %#v", sessions)
	}
}

func TestArchiveCatalogSkipsMalformedLines(testingT *testing.T) {
	root := testingT.TempDir()
	lines := append([]string{
		`{not json at all`,
		``,
		`"plain string"`,
	}, archiveDialogueLines("/home/dev/proj")...)
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", lines)

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()

	if len(sessions) != 1 {
		testingT.Fatalf("malformed lines must be ignored: %#v", sessions)
	}
}

func TestArchiveDialogAtIgnoresNonDialogueTimestamps(testingT *testing.T) {
	root := testingT.TempDir()
	lines := append(archiveDialogueLines("/home/dev/proj"),
		`{"type":"system","subtype":"status","status":"requesting","timestamp":"2026-10-03T12:00:00Z","cwd":"/home/dev/proj"}`,
		`{"type":"custom-title","customTitle":"поздний заголовок","timestamp":"2026-10-04T12:00:00Z"}`,
	)
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", lines)

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()

	if len(sessions) != 1 {
		testingT.Fatalf("expected 1 session: %#v", sessions)
	}
	if sessions[0].DialogAt != archiveDialogAtFixture() {
		testingT.Fatalf("dialogAt must track only user/assistant lines: %d, want %d", sessions[0].DialogAt, archiveDialogAtFixture())
	}
	if sessions[0].Name != "поздний заголовок" {
		testingT.Fatalf("custom-title must still be picked up: %#v", sessions[0])
	}
}

func TestArchiveTitlePriorityAndXssStaysText(testingT *testing.T) {
	xssTitle := `<script>alert(1)</script>`
	root := testingT.TempDir()
	lines := append(archiveDialogueLines("/home/dev/proj"),
		`{"type":"summary","summary":"сводка"}`,
		fmt.Sprintf(`{"type":"ai-title","aiTitle":"автоназвание","sessionId":%q}`, archiveTestSessionID),
		fmt.Sprintf(`{"type":"custom-title","customTitle":%q,"sessionId":%q}`, xssTitle, archiveTestSessionID),
	)
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", lines)

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()

	if len(sessions) != 1 || sessions[0].Name != xssTitle {
		testingT.Fatalf("custom-title must win and stay plain text: %#v", sessions)
	}
	encoded, marshalErr := json.Marshal(sessions[0])
	if marshalErr != nil {
		testingT.Fatalf("marshal: %v", marshalErr)
	}
	var decoded map[string]any
	if json.Unmarshal(encoded, &decoded) != nil || decoded["name"] != xssTitle {
		testingT.Fatalf("title must survive JSON round-trip as text: %s", encoded)
	}

	rootAI := testingT.TempDir()
	writeArchiveTranscript(testingT, rootAI, "proj", archiveTestSessionID+".jsonl", append(archiveDialogueLines("/home/dev/proj"),
		`{"type":"summary","summary":"сводка"}`,
		`{"type":"ai-title","aiTitle":"автоназвание"}`,
	))
	catalogAI := newArchiveCatalog([]string{rootAI})
	sessionsAI := catalogAI.refresh()
	if len(sessionsAI) != 1 || sessionsAI[0].Name != "автоназвание" {
		testingT.Fatalf("ai-title must beat summary: %#v", sessionsAI)
	}

	rootFallback := testingT.TempDir()
	writeArchiveTranscript(testingT, rootFallback, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	catalogFallback := newArchiveCatalog([]string{rootFallback})
	sessionsFallback := catalogFallback.refresh()
	if len(sessionsFallback) != 1 || sessionsFallback[0].Name != "привет" {
		testingT.Fatalf("first user message must be the fallback title: %#v", sessionsFallback)
	}
}

func TestArchiveKeyIsStableAndOpaque(testingT *testing.T) {
	rootOne := testingT.TempDir()
	rootTwo := testingT.TempDir()
	writeArchiveTranscript(testingT, rootOne, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	writeArchiveTranscript(testingT, rootTwo, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))

	catalog := newArchiveCatalog([]string{rootOne})
	firstKey := catalog.refresh()[0].Key
	secondKey := catalog.refresh()[0].Key
	if firstKey != secondKey {
		testingT.Fatalf("key must be stable across refreshes: %q vs %q", firstKey, secondKey)
	}
	if strings.Contains(firstKey, archiveTestSessionID) || strings.Contains(firstKey, string(filepath.Separator)) {
		testingT.Fatalf("key must not leak sessionId or path: %q", firstKey)
	}
	otherCatalog := newArchiveCatalog([]string{rootTwo})
	otherKey := otherCatalog.refresh()[0].Key
	if otherKey == firstKey {
		testingT.Fatalf("key must bind to the config root: %q", otherKey)
	}
	encoded, _ := json.Marshal(catalog.refresh()[0])
	if strings.Contains(string(encoded), ".jsonl") || strings.Contains(string(encoded), rootOne) {
		testingT.Fatalf("absolute transcript path must not leak into JSON: %s", encoded)
	}
}

func TestArchiveKeyDistinguishesCopiedSessionAcrossProjects(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj-one", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj-one"))
	writeArchiveTranscript(testingT, root, "proj-two", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj-two"))

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()

	if len(sessions) != 2 {
		testingT.Fatalf("copied transcript under two project dirs must give two entries: %#v", sessions)
	}
	if sessions[0].Key == sessions[1].Key {
		testingT.Fatalf("keys must differ for different transcript paths: %#v", sessions)
	}
}

func TestUnifiedSessionsMergeWithoutDuplicates(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionOther+".jsonl", archiveDialogueLines("/home/dev/other"))

	live := []sessionMap{{Pid: 7, SessionID: archiveTestSessionID, Cwd: "/home/dev/proj", Name: "живая"}}
	catalog := newArchiveCatalog([]string{root})

	merged := mergeArchiveIntoSessions(live, catalog)

	if len(merged) != 2 {
		testingT.Fatalf("live row must absorb its transcript, the other stays: %#v", merged)
	}
	bySession := map[string]sessionMap{}
	for _, session := range merged {
		bySession[session.SessionID] = session
	}
	liveRow := bySession[archiveTestSessionID]
	if liveRow.Status != "live" || liveRow.Pid != 7 || liveRow.Key == "" {
		testingT.Fatalf("matched row must stay live and gain the stable key: %#v", liveRow)
	}
	historyRow := bySession[archiveTestSessionOther]
	if historyRow.Status != "history" || historyRow.Pid != 0 || historyRow.Key == "" || historyRow.Project != "other" {
		testingT.Fatalf("unmatched transcript must be an honest history row: %#v", historyRow)
	}

	// Живой сессии с тем же sessionId, но в другом cwd, нет: поглощения быть не должно.
	mergedMismatch := mergeArchiveIntoSessions([]sessionMap{{Pid: 8, SessionID: archiveTestSessionID, Cwd: "/home/dev/elsewhere"}}, newArchiveCatalog([]string{root}))
	historyCount := 0
	for _, session := range mergedMismatch {
		if session.Status == "history" {
			historyCount++
		}
	}
	if len(mergedMismatch) != 3 || historyCount != 2 {
		testingT.Fatalf("cwd mismatch must keep the archive row separate: %#v", mergedMismatch)
	}

	// Один и тот же sessionId+cwd в двух корнях: живая строка поглощает один
	// транскрипт, второй остается видимой историей.
	rootSecond := testingT.TempDir()
	writeArchiveTranscript(testingT, rootSecond, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	mergedTwins := mergeArchiveIntoSessions([]sessionMap{{Pid: 9, SessionID: archiveTestSessionID, Cwd: "/home/dev/proj"}}, newArchiveCatalog([]string{root, rootSecond}))
	liveCount := 0
	mainRows := 0
	for _, session := range mergedTwins {
		if session.Status == "live" {
			liveCount++
		}
		if session.SessionID == archiveTestSessionID {
			mainRows++
		}
	}
	if liveCount != 1 || mainRows != 2 {
		testingT.Fatalf("duplicate transcript across roots must stay visible: %#v", mergedTwins)
	}

	// Те же два корня без живых сессий: обе копии — самостоятельные строки истории.
	twinCatalog := newArchiveCatalog([]string{root, rootSecond})
	twinKeys := map[string]bool{}
	for _, session := range twinCatalog.refresh() {
		twinKeys[session.Key] = true
	}
	mergedNoLive := mergeArchiveIntoSessions(nil, twinCatalog)
	if len(mergedNoLive) != 3 {
		testingT.Fatalf("without live sessions both twin transcripts must be listed: %#v", mergedNoLive)
	}
	keyRows := map[string]int{}
	for _, session := range mergedNoLive {
		keyRows[session.Key]++
	}
	if len(keyRows) != 3 {
		testingT.Fatalf("every transcript must keep its own key: %#v", mergedNoLive)
	}

	// Живая сессия другого sessionId не должна влиять: второй транскрипт того же
	// sessionId+cwd не сливается с уже добавленной строкой истории и не затирает ее ключ.
	mergedUnrelatedLive := mergeArchiveIntoSessions([]sessionMap{{Pid: 11, SessionID: "999e4567-e89b-42d3-a456-426614174999", Cwd: "/home/dev/unrelated"}}, newArchiveCatalog([]string{root, rootSecond}))
	mainRows = 0
	seenKeys := map[string]bool{}
	for _, session := range mergedUnrelatedLive {
		seenKeys[session.Key] = true
		if session.SessionID == archiveTestSessionID {
			mainRows++
			if session.Status != "history" {
				testingT.Fatalf("unrelated live session must not absorb transcripts: %#v", session)
			}
		}
	}
	if len(mergedUnrelatedLive) != 4 || mainRows != 2 || len(seenKeys) != 4 {
		testingT.Fatalf("both twin transcripts must survive with distinct keys: %#v", mergedUnrelatedLive)
	}
}

func TestArchiveMetadataCacheByMtimeAndSize(testingT *testing.T) {
	root := testingT.TempDir()
	transcriptPath := writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))

	catalog := newArchiveCatalog([]string{root})
	firstMeta, firstErr := catalog.metadata(transcriptPath)
	if firstErr != nil {
		testingT.Fatalf("metadata: %v", firstErr)
	}
	cachedMeta, cachedErr := catalog.metadata(transcriptPath)
	if cachedErr != nil {
		testingT.Fatalf("metadata cached: %v", cachedErr)
	}
	if firstMeta != cachedMeta {
		testingT.Fatalf("unchanged file must hit cache: %#v vs %#v", firstMeta, cachedMeta)
	}
	if len(catalog.metaCache) != 1 {
		testingT.Fatalf("cache must hold one entry: %d", len(catalog.metaCache))
	}

	updated := append(archiveDialogueLines("/home/dev/proj"), `{"type":"custom-title","customTitle":"новое название"}`)
	if writeErr := os.WriteFile(transcriptPath, []byte(strings.Join(updated, "\n")+"\n"), 0o644); writeErr != nil {
		testingT.Fatalf("rewrite: %v", writeErr)
	}
	newerModTime := time.Now().Add(2 * time.Second)
	if chtimesErr := os.Chtimes(transcriptPath, newerModTime, newerModTime); chtimesErr != nil {
		testingT.Fatalf("chtimes: %v", chtimesErr)
	}
	updatedMeta, updatedErr := catalog.metadata(transcriptPath)
	if updatedErr != nil {
		testingT.Fatalf("metadata after change: %v", updatedErr)
	}
	if updatedMeta.customTitle != "новое название" {
		testingT.Fatalf("changed file must be re-read: %#v", updatedMeta)
	}
}

func TestArchiveMetadataCachePrunesDeletedFiles(testingT *testing.T) {
	root := testingT.TempDir()
	transcriptPath := writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))

	catalog := newArchiveCatalog([]string{root})
	catalog.refresh()
	if len(catalog.metaCache) != 1 {
		testingT.Fatalf("cache must hold the listed transcript: %d", len(catalog.metaCache))
	}
	if removeErr := os.Remove(transcriptPath); removeErr != nil {
		testingT.Fatalf("remove: %v", removeErr)
	}
	if sessions := catalog.refresh(); len(sessions) != 0 {
		testingT.Fatalf("deleted transcript must disappear: %#v", sessions)
	}
	if len(catalog.metaCache) != 0 {
		testingT.Fatalf("cache must forget deleted files: %d", len(catalog.metaCache))
	}
}

func TestArchiveMetadataReadsTailOfLargeFile(testingT *testing.T) {
	root := testingT.TempDir()
	lines := archiveDialogueLines("/home/dev/proj")
	padding := strings.Repeat("x", 1024)
	for index := 0; index < 400; index++ {
		lines = append(lines, fmt.Sprintf(`{"type":"assistant","timestamp":"2026-10-01T11:%02d:00Z","cwd":"/home/dev/proj","uuid":"pad-%d","message":{"role":"assistant","content":[{"type":"text","text":%q}]}}`, index%60, index, padding))
	}
	lines = append(lines,
		`{"type":"custom-title","customTitle":"хвостовой заголовок"}`,
		`{"type":"user","timestamp":"2026-10-02T08:00:00Z","cwd":"/home/dev/proj","uuid":"last","message":{"role":"user","content":"последний"}}`,
	)
	transcriptPath := writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", lines)

	info, statErr := os.Stat(transcriptPath)
	if statErr != nil {
		testingT.Fatalf("stat: %v", statErr)
	}
	if info.Size() <= archiveMetaHeadBytes {
		testingT.Fatalf("fixture must exceed the head window: %d", info.Size())
	}

	catalog := newArchiveCatalog([]string{root})
	meta, metaErr := catalog.metadata(transcriptPath)
	if metaErr != nil {
		testingT.Fatalf("metadata: %v", metaErr)
	}
	if meta.customTitle != "хвостовой заголовок" {
		testingT.Fatalf("tail title must be found without full reread: %#v", meta)
	}
	expectedUpdatedAt := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC).UnixMilli()
	if meta.updatedAt != expectedUpdatedAt {
		testingT.Fatalf("updatedAt = %d, want %d", meta.updatedAt, expectedUpdatedAt)
	}
	if meta.createdAt != time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC).UnixMilli() {
		testingT.Fatalf("createdAt must come from the head: %#v", meta)
	}
}

func TestArchiveFeedIsReadOnlyWithoutStalePending(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))

	catalog := newArchiveCatalog([]string{root})
	sessions := catalog.refresh()
	page, feedErr := catalog.feed(sessions[0].Key, "")
	if feedErr != nil {
		testingT.Fatalf("feed: %v", feedErr)
	}
	if len(page.Items) != 2 {
		testingT.Fatalf("expected 2 items: %#v", page.Items)
	}
	if !page.ReadOnly || len(page.Pending) != 0 || len(page.Jobs) != 0 {
		testingT.Fatalf("archived feed must be read-only without stale pending/jobs: %#v", page)
	}
	if page.Older != "" {
		testingT.Fatalf("two messages fit one page, no older cursor expected: %q", page.Older)
	}
	if page.DialogAt != sessions[0].DialogAt {
		testingT.Fatalf("feed dialogAt must match the catalog: %d vs %d", page.DialogAt, sessions[0].DialogAt)
	}

	if _, missingErr := catalog.feed("arch-0000000000000000000000000000000000000000000000000000000000000000", ""); missingErr == nil {
		testingT.Fatalf("unknown key must fail")
	}
	if _, pathErr := catalog.feed("arch-../../etc/passwd", ""); pathErr == nil {
		testingT.Fatalf("forged path-like key must fail")
	}
}

// feed по закладке после рестарта процесса: ключ есть, снимок пуст — один refresh.
func TestArchiveFeedRefreshesOnceOnMiss(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))

	warmCatalog := newArchiveCatalog([]string{root})
	key := warmCatalog.refresh()[0].Key

	coldCatalog := newArchiveCatalog([]string{root})
	page, feedErr := coldCatalog.feed(key, "")
	if feedErr != nil {
		testingT.Fatalf("feed on a cold snapshot must refresh once and succeed: %v", feedErr)
	}
	if len(page.Items) != 2 {
		testingT.Fatalf("expected 2 items: %#v", page.Items)
	}
}

// numberedTranscriptLines генерирует count пользовательских сообщений "m1".. с нарастающим временем.
func numberedTranscriptLines(cwd string, count int) []string {
	lines := []string{}
	for index := 1; index <= count; index++ {
		timestamp := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(index) * time.Second).UTC().Format(time.RFC3339)
		lines = append(lines, fmt.Sprintf(`{"type":"user","timestamp":%q,"cwd":%q,"uuid":"m-%d","message":{"role":"user","content":"m%d"}}`, timestamp, cwd, index, index))
	}
	return lines
}

func collectAllPages(testingT *testing.T, catalog *archiveCatalog, key string) []feedItem {
	testingT.Helper()
	allItems := []feedItem{}
	cursor := ""
	for pageGuard := 0; pageGuard < 20; pageGuard++ {
		page, feedErr := catalog.feed(key, cursor)
		if feedErr != nil {
			testingT.Fatalf("feed page %d: %v", pageGuard, feedErr)
		}
		allItems = append(page.Items, allItems...)
		if page.Older == "" {
			return allItems
		}
		cursor = page.Older
	}
	testingT.Fatalf("paging did not converge: %#v", cursor)
	return nil
}

func TestArchiveFeedPagingContinuityBeyond250(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", numberedTranscriptLines("/home/dev/proj", 600))

	catalog := newArchiveCatalog([]string{root})
	key := catalog.refresh()[0].Key

	firstPage, feedErr := catalog.feed(key, "")
	if feedErr != nil {
		testingT.Fatalf("feed: %v", feedErr)
	}
	if firstPage.Older == "" {
		testingT.Fatalf("600 messages must page beyond the first window")
	}
	if len(firstPage.Items) > maxFeedItems {
		testingT.Fatalf("page must be bounded by %d items, got %d", maxFeedItems, len(firstPage.Items))
	}
	allItems := collectAllPages(testingT, catalog, key)

	if len(allItems) != 600 {
		testingT.Fatalf("pages must cover exactly 600 messages, got %d", len(allItems))
	}
	seenIDs := map[string]bool{}
	for index, item := range allItems {
		expectedText := "m" + strconv.Itoa(index+1)
		if item.Kind != "message" || item.Text != expectedText {
			testingT.Fatalf("item %d must be %q, got %#v", index, expectedText, item)
		}
		if seenIDs[item.ID] {
			testingT.Fatalf("duplicate item id across pages: %q", item.ID)
		}
		seenIDs[item.ID] = true
	}
}

func TestArchiveFeedRejectsInvalidCursors(testingT *testing.T) {
	root := testingT.TempDir()
	transcriptPath := writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))

	catalog := newArchiveCatalog([]string{root})
	key := catalog.refresh()[0].Key

	for _, badCursor := range []string{"abc", "-5", "0", "999999999"} {
		if _, feedErr := catalog.feed(key, badCursor); feedErr == nil {
			testingT.Fatalf("cursor %q must be rejected", badCursor)
		}
	}
	// Курсор в середину строки: байт перед ним не перевод строки.
	info, statErr := os.Stat(transcriptPath)
	if statErr != nil {
		testingT.Fatalf("stat: %v", statErr)
	}
	midLine := info.Size() - 3
	if _, feedErr := catalog.feed(key, strconv.FormatInt(midLine, 10)); feedErr != errInvalidFeedCursor {
		testingT.Fatalf("mid-line cursor must be rejected, got %v", feedErr)
	}
}

func TestHandleFeedKeyRoutingAndCursorErrors(testingT *testing.T) {
	root := testingT.TempDir()
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", archiveDialogueLines("/home/dev/proj"))
	catalog := newArchiveCatalog([]string{root})
	key := catalog.refresh()[0].Key

	savedCatalog := feedArchiveCatalog
	feedArchiveCatalog = func() *archiveCatalog { return catalog }
	defer func() { feedArchiveCatalog = savedCatalog }()

	recorder := httptest.NewRecorder()
	handleFeed(recorder, httptest.NewRequest(http.MethodGet, "/api/feed?key="+key, nil))
	if recorder.Code != http.StatusOK {
		testingT.Fatalf("feed by key must be 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var page feedPage
	if json.Unmarshal(recorder.Body.Bytes(), &page) != nil || !page.ReadOnly || len(page.Items) != 2 {
		testingT.Fatalf("unexpected feed body: %s", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handleFeed(recorder, httptest.NewRequest(http.MethodGet, "/api/feed?key="+key+"&before=zzz", nil))
	if recorder.Code != http.StatusBadRequest {
		testingT.Fatalf("bad cursor must be 400, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handleFeed(recorder, httptest.NewRequest(http.MethodGet, "/api/feed?key=arch-not-a-key", nil))
	if recorder.Code != http.StatusBadRequest {
		testingT.Fatalf("malformed key must be 400, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handleFeed(recorder, httptest.NewRequest(http.MethodGet, "/api/feed?key=arch-0000000000000000000000000000000000000000000000000000000000000000", nil))
	if recorder.Code != http.StatusNotFound {
		testingT.Fatalf("unknown key must be 404, got %d", recorder.Code)
	}
}

func TestLiveMergeOlderCursorKeepsExactContinuity(testingT *testing.T) {
	root := testingT.TempDir()
	transcriptPath := writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", numberedTranscriptLines("/home/dev/proj", 300))

	transcriptItems, readErr := readTranscriptMessages(transcriptPath)
	if readErr != nil {
		testingT.Fatalf("readTranscriptMessages: %v", readErr)
	}
	page := feedPage{Items: []feedItem{}, Pending: []feedItem{}}
	for index := 1; index <= 100; index++ {
		item := feedItem{ID: fmt.Sprintf("event-%d", index), Kind: "message", Role: "assistant", Text: fmt.Sprintf("e%d", index), At: 200000 + int64(index)}
		if index == 50 {
			// Дубль tee: последнее сообщение транскрипта уже показано живой лентой.
			item.Role = "user"
			item.Text = "m300"
		}
		page.Items = append(page.Items, item)
	}
	page = appendTranscriptItems(page, transcriptItems)
	if len(page.Items) != maxFeedItems {
		testingT.Fatalf("union must truncate to %d items, got %d", maxFeedItems, len(page.Items))
	}

	cursor := transcriptOlderCursor(page)
	if cursor == "" {
		testingT.Fatalf("300 transcript + 100 tee items must leave an older cursor")
	}

	olderItems, startOffset, windowErr := readTranscriptWindow(transcriptPath, mustParseCursor(testingT, cursor), maxFeedItems)
	if windowErr != nil {
		testingT.Fatalf("window: %v", windowErr)
	}
	if startOffset != 0 {
		testingT.Fatalf("150 remaining messages fit one older page, startOffset = %d", startOffset)
	}

	coveredTexts := map[string]bool{}
	transcriptInPage := 0
	for _, item := range page.Items {
		if item.fromTranscript {
			transcriptInPage++
			coveredTexts[item.Text] = true
		}
	}
	for _, item := range olderItems {
		if coveredTexts[item.Text] {
			testingT.Fatalf("older page duplicates the live page: %q", item.Text)
		}
		coveredTexts[item.Text] = true
	}
	if !page.hasTranscriptDup {
		testingT.Fatalf("the tee twin of m300 must be tracked as a duplicate")
	}
	coveredTexts["m300"] = true
	if len(coveredTexts) != 300 {
		testingT.Fatalf("live page + older page must cover all 300 messages exactly, got %d", len(coveredTexts))
	}
	if transcriptInPage+len(olderItems) != 299 {
		testingT.Fatalf("300 messages minus the duplicate must split 149+150, got %d+%d", transcriptInPage, len(olderItems))
	}
}

func mustParseCursor(testingT *testing.T, cursor string) int64 {
	testingT.Helper()
	value, parseErr := strconv.ParseInt(cursor, 10, 64)
	if parseErr != nil {
		testingT.Fatalf("cursor %q: %v", cursor, parseErr)
	}
	return value
}

func TestArchiveFeedRendersImagesAndTaskCards(testingT *testing.T) {
	root := testingT.TempDir()
	imageBase64 := fixturePNGBase64(testingT, 3, 2)
	lines := []string{
		`{"type":"user","uuid":"record-a","timestamp":"2026-10-19T07:43:09.175Z","cwd":"/home/dev/proj","message":{"role":"user","content":[` +
			`{"type":"text","text":"смотри картинку"},` +
			`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + imageBase64 + `"}}]}}`,
	}
	notificationLine, marshalErr := json.Marshal(map[string]any{
		"type": "user", "uuid": "notification-1", "timestamp": "2026-10-19T08:00:00Z", "cwd": "/home/dev/proj",
		"message": map[string]any{"role": "user", "content": taskNotificationEnvelope},
	})
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	lines = append(lines, string(notificationLine))
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", lines)

	catalog := newArchiveCatalog([]string{root})
	key := catalog.refresh()[0].Key

	savedCatalog := feedArchiveCatalog
	feedArchiveCatalog = func() *archiveCatalog { return catalog }
	defer func() { feedArchiveCatalog = savedCatalog }()

	resetImageRegistry()
	recorder := httptest.NewRecorder()
	handleFeed(recorder, httptest.NewRequest(http.MethodGet, "/api/feed?key="+key, nil))
	if recorder.Code != http.StatusOK {
		testingT.Fatalf("feed: %d %s", recorder.Code, recorder.Body.String())
	}
	var page feedPage
	if json.Unmarshal(recorder.Body.Bytes(), &page) != nil {
		testingT.Fatalf("decode: %s", recorder.Body.String())
	}
	var imageItem *feedItem
	var taskItem *feedItem
	for index := range page.Items {
		if page.Items[index].Kind == "image" {
			imageItem = &page.Items[index]
		}
		if page.Items[index].Kind == "task_result" {
			taskItem = &page.Items[index]
		}
	}
	if imageItem == nil || imageItem.ImageID == "" || imageItem.ImageWidth != 3 || imageItem.ImageHeight != 2 {
		testingT.Fatalf("archived image must carry id and dimensions: %#v", imageItem)
	}
	if strings.Contains(recorder.Body.String(), imageBase64) {
		testingT.Fatalf("base64 bytes must not leak into the polling JSON")
	}
	if taskItem == nil || taskItem.TaskID == "" || !strings.Contains(taskItem.HTML, "<strong>") {
		testingT.Fatalf("task card must render in archived history: %#v", taskItem)
	}

	// Изображение доступно по ключу каталога и недоступно под чужой областью.
	imageRecorder := httptest.NewRecorder()
	handleImage(imageRecorder, httptest.NewRequest(http.MethodGet, "/api/image?key="+key+"&id="+imageItem.ImageID, nil))
	if imageRecorder.Code != http.StatusOK || imageRecorder.Header().Get("Content-Type") != "image/png" {
		testingT.Fatalf("image by archive key must be served: %d", imageRecorder.Code)
	}
	imageRecorder = httptest.NewRecorder()
	handleImage(imageRecorder, httptest.NewRequest(http.MethodGet, "/api/image?pid=4242&id="+imageItem.ImageID, nil))
	if imageRecorder.Code != http.StatusNotFound {
		testingT.Fatalf("archive image must not leak into another scope: %d", imageRecorder.Code)
	}
	imageRecorder = httptest.NewRecorder()
	handleImage(imageRecorder, httptest.NewRequest(http.MethodGet, "/api/image?key=../../etc&id="+imageItem.ImageID, nil))
	if imageRecorder.Code != http.StatusBadRequest {
		testingT.Fatalf("forged image key must be 400, got %d", imageRecorder.Code)
	}
}

func TestArchiveFeedSanitizesMessageHTML(testingT *testing.T) {
	root := testingT.TempDir()
	lines := []string{
		`{"type":"user","timestamp":"2026-10-01T10:00:00Z","cwd":"/home/dev/proj","uuid":"u1","message":{"role":"user","content":"<script>alert(1)</script> и <img src=x onerror=alert(2)>"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:05:00Z","cwd":"/home/dev/proj","uuid":"a1","message":{"role":"assistant","content":[{"type":"text","text":"принято"}]}}`,
	}
	writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", lines)

	catalog := newArchiveCatalog([]string{root})
	key := catalog.refresh()[0].Key
	page, feedErr := catalog.feed(key, "")
	if feedErr != nil {
		testingT.Fatalf("feed: %v", feedErr)
	}
	renderFeedHTML(&page)
	if page.Items[0].HTML == "" {
		testingT.Fatalf("message html must be rendered: %#v", page.Items[0])
	}
	if strings.Contains(page.Items[0].HTML, "<script") || strings.Contains(page.Items[0].HTML, "onerror") {
		testingT.Fatalf("archived html must be sanitized: %q", page.Items[0].HTML)
	}
}

// writeRawTranscript — один файл транскрипта без структуры каталога.
func writeRawTranscript(testingT *testing.T, lines []string, trailingNewline bool) string {
	testingT.Helper()
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	content := strings.Join(lines, "\n")
	if trailingNewline {
		content += "\n"
	}
	if writeErr := os.WriteFile(transcriptPath, []byte(content), 0o644); writeErr != nil {
		testingT.Fatalf("write: %v", writeErr)
	}
	return transcriptPath
}

func TestTranscriptWindowBoundsPageAtRecordBoundary(testingT *testing.T) {
	transcriptPath := writeRawTranscript(testingT, numberedTranscriptLines("/home/dev/proj", 600), true)

	items, startOffset, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	if len(items) != maxFeedItems {
		testingT.Fatalf("window of 600 short lines must stop at %d items, got %d", maxFeedItems, len(items))
	}
	if startOffset <= 0 {
		testingT.Fatalf("window must leave older bytes behind, startOffset = %d", startOffset)
	}
	if items[0].Text != "m351" || items[len(items)-1].Text != "m600" {
		testingT.Fatalf("first page must be m351..m600, got %q..%q", items[0].Text, items[len(items)-1].Text)
	}

	// Дочитываем до начала файла: ровно две полные страницы и остаток.
	secondItems, secondOffset, readErr := readTranscriptWindow(transcriptPath, startOffset, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window 2: %v", readErr)
	}
	thirdItems, thirdOffset, readErr := readTranscriptWindow(transcriptPath, secondOffset, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window 3: %v", readErr)
	}
	if len(secondItems) != maxFeedItems || len(thirdItems) != 100 || thirdOffset != 0 {
		testingT.Fatalf("pages must be 250+250+100 to the file start, got %d+%d (offset %d)", len(secondItems), len(thirdItems), thirdOffset)
	}
	if thirdItems[0].Text != "m1" || thirdItems[len(thirdItems)-1].Text != "m100" {
		testingT.Fatalf("the first line must be processed normally: %q..%q", thirdItems[0].Text, thirdItems[len(thirdItems)-1].Text)
	}
}

func TestTranscriptWindowKeepsMultiItemRecordWhole(testingT *testing.T) {
	imageBase64 := fixturePNGBase64(testingT, 2, 2)
	multiLine := `{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","cwd":"/home/dev/proj","uuid":"multi","message":{"role":"assistant","content":[` +
		`{"type":"text","text":"первый блок"},` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + imageBase64 + `"}},` +
		`{"type":"text","text":"второй блок"}]}}`
	lines := append([]string{multiLine}, numberedTranscriptLines("/home/dev/proj", 300)...)
	transcriptPath := writeRawTranscript(testingT, lines, true)

	// Первая страница от конца: 250 сообщений m51..m300; много-блочная запись
	// уходит на более раннюю страницу и должна попасть туда целиком.
	firstItems, startOffset, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	if len(firstItems) != maxFeedItems || firstItems[0].Text != "m51" {
		testingT.Fatalf("first page must be m51..m300, got %d from %q", len(firstItems), firstItems[0].Text)
	}
	olderItems, _, readErr := readTranscriptWindow(transcriptPath, startOffset, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("older window: %v", readErr)
	}
	texts := []string{}
	imageCount := 0
	for _, item := range olderItems {
		if item.Kind == "image" {
			imageCount++
		}
		if item.Kind == "message" {
			texts = append(texts, item.Text)
		}
	}
	if imageCount != 1 {
		testingT.Fatalf("the multi-block record must keep its image on the same page, images = %d", imageCount)
	}
	joined := strings.Join(texts, "|")
	if !strings.Contains(joined, "первый блок") || !strings.Contains(joined, "второй блок") {
		testingT.Fatalf("both text blocks of one record must stay together: %q", joined)
	}
}

func TestTranscriptWindowLongImageLine(testingT *testing.T) {
	// Строка с вложением длиннее лимита bufio.Scanner (8 МиБ): раньше она ломала
	// весь merge живой ленты. base64 ~9,6 МиБ — изображение около 7 МиБ.
	imageBase64 := strings.Repeat("QUJD", 2400000)
	longLine := `{"type":"user","timestamp":"2026-10-01T10:00:02Z","cwd":"/home/dev/proj","uuid":"big","message":{"role":"user","content":[` +
		`{"type":"text","text":"большое вложение"},` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + imageBase64 + `"}}]}}`
	lines := append(numberedTranscriptLines("/home/dev/proj", 10), longLine)
	transcriptPath := writeRawTranscript(testingT, lines, true)

	items, _, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window must survive a >8MiB line: %v", readErr)
	}
	foundText := false
	for _, item := range items {
		if item.Text == "большое вложение" {
			foundText = true
		}
	}
	if !foundText || len(items) != 12 {
		testingT.Fatalf("all messages must be parsed around the long line: %d items, text=%v", len(items), foundText)
	}
}

func TestTranscriptWindowBudgetReportsProgress(testingT *testing.T) {
	savedBudget := maxWindowScanBytes
	maxWindowScanBytes = 4096
	defer func() { maxWindowScanBytes = savedBudget }()

	lines := numberedTranscriptLines("/home/dev/proj", 20)
	// Служебный хвост: ни одной диалоговой строки дальше бюджета.
	for index := 0; index < 400; index++ {
		lines = append(lines, fmt.Sprintf(`{"type":"system","subtype":"status","timestamp":"2026-10-01T11:%02d:00Z","cwd":"/home/dev/proj"}`, index%60))
	}
	transcriptPath := writeRawTranscript(testingT, lines, true)

	firstItems, startOffset, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	if len(firstItems) != 0 {
		testingT.Fatalf("service-only tail must yield no messages, got %d", len(firstItems))
	}
	if startOffset <= 0 {
		testingT.Fatalf("budget exhaustion must report a progress cursor, not end of history (startOffset = %d)", startOffset)
	}
	// Догрузка по курсору доходит до сообщений: потери нет.
	seen := map[string]bool{}
	cursor := startOffset
	for guard := 0; guard < 200 && cursor > 0; guard++ {
		pageItems, nextOffset, readErr := readTranscriptWindow(transcriptPath, cursor, maxFeedItems)
		if readErr != nil {
			testingT.Fatalf("window: %v", readErr)
		}
		for _, item := range pageItems {
			seen[item.Text] = true
		}
		cursor = nextOffset
	}
	for index := 1; index <= 20; index++ {
		if !seen["m"+strconv.Itoa(index)] {
			testingT.Fatalf("message m%d lost behind the service tail", index)
		}
	}
}

func TestTranscriptWindowCursorStableAcrossAppend(testingT *testing.T) {
	transcriptPath := writeRawTranscript(testingT, numberedTranscriptLines("/home/dev/proj", 260), true)
	firstItems, startOffset, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	olderBefore, _, readErr := readTranscriptWindow(transcriptPath, startOffset, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("older: %v", readErr)
	}

	// Дозапись в конец не сдвигает старые смещения: курсор отдает ту же страницу.
	file, openErr := os.OpenFile(transcriptPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if openErr != nil {
		testingT.Fatalf("open: %v", openErr)
	}
	if _, writeErr := file.WriteString(`{"type":"user","timestamp":"2026-10-01T12:00:00Z","cwd":"/home/dev/proj","uuid":"m-261","message":{"role":"user","content":"m261"}}` + "\n"); writeErr != nil {
		testingT.Fatalf("append: %v", writeErr)
	}
	file.Close()

	olderAfter, _, readErr := readTranscriptWindow(transcriptPath, startOffset, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("older after append: %v", readErr)
	}
	if len(olderBefore) != len(olderAfter) {
		testingT.Fatalf("append must not change the older page: %d vs %d", len(olderBefore), len(olderAfter))
	}
	for index := range olderBefore {
		if olderBefore[index].ID != olderAfter[index].ID || olderBefore[index].Text != olderAfter[index].Text {
			testingT.Fatalf("append changed the older page at %d", index)
		}
	}
	if len(firstItems) != maxFeedItems {
		testingT.Fatalf("first page = %d", len(firstItems))
	}
}

func TestTranscriptWindowHandlesPartialEOF(testingT *testing.T) {
	lines := numberedTranscriptLines("/home/dev/proj", 5)
	// Последняя строка без перевода строки: она все равно должна попасть в окно.
	transcriptPath := writeRawTranscript(testingT, lines, false)
	items, startOffset, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	if startOffset != 0 || len(items) != 5 || items[4].Text != "m5" {
		testingT.Fatalf("partial EOF line must be read: %d items, offset %d", len(items), startOffset)
	}
}

func TestTranscriptOlderCursorCoversDuplicates(testingT *testing.T) {
	root := testingT.TempDir()

	teeDupItem := func(text string) feedItem {
		// tee-реплики свежее строк транскрипта, как в живой ленте.
		return feedItem{ID: "event-dup-" + text, Kind: "message", Role: "user", Text: text, At: 9999999999999}
	}

	// Всего < 250: дубль старее всех видимых строк транскрипта. Курсор обязан
	// включить смещение дубля, иначе более ранняя страница вернет m1 повторно.
	transcriptPath := writeArchiveTranscript(testingT, root, "proj", archiveTestSessionID+".jsonl", numberedTranscriptLines("/home/dev/proj", 100))
	transcriptItems, _, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	page := appendTranscriptItems(feedPage{Items: []feedItem{teeDupItem("m1")}, Pending: []feedItem{}}, transcriptItems)
	cursor := transcriptOlderCursor(page)
	if cursor != "" {
		testingT.Fatalf("m1 is covered by its tee twin and starts the file: no older page expected, got %q", cursor)
	}

	// > 250, дубль позже вытесненных: вытесненные m1..m51 догружаются, дубль
	// m280 не возвращается.
	transcriptPath300 := writeArchiveTranscript(testingT, root, "proj300", archiveTestSessionOther+".jsonl", numberedTranscriptLines("/home/dev/proj", 300))
	transcriptItems300, _, readErr := readTranscriptWindow(transcriptPath300, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window 300: %v", readErr)
	}
	page = appendTranscriptItems(feedPage{Items: []feedItem{teeDupItem("m280")}, Pending: []feedItem{}}, transcriptItems300)
	cursor = transcriptOlderCursor(page)
	if cursor == "" {
		testingT.Fatalf("truncated m1..m51 must stay reachable")
	}
	olderItems, _, readErr := readTranscriptWindow(transcriptPath300, mustParseCursor(testingT, cursor), maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("older 300: %v", readErr)
	}
	if len(olderItems) == 0 || olderItems[0].Text != "m1" {
		testingT.Fatalf("older page must start from m1, got %d items", len(olderItems))
	}
	for _, item := range olderItems {
		if item.Text == "m280" {
			testingT.Fatalf("the tee twin of m280 must not be re-served")
		}
	}

	// > 250, дубль старее вытесненных: потеря недопустима — вытесненные
	// m2..m51 должны догрузиться, даже если m1 покажется повторно.
	page = appendTranscriptItems(feedPage{Items: []feedItem{teeDupItem("m1")}, Pending: []feedItem{}}, transcriptItems300)
	cursor = transcriptOlderCursor(page)
	if cursor == "" {
		testingT.Fatalf("truncated messages must stay reachable")
	}
	olderItems, _, readErr = readTranscriptWindow(transcriptPath300, mustParseCursor(testingT, cursor), maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("older 300 dup-first: %v", readErr)
	}
	seen := map[string]bool{}
	for _, item := range olderItems {
		seen[item.Text] = true
	}
	if !seen["m2"] || !seen["m51"] {
		testingT.Fatalf("truncated m2..m51 must not be skipped, got %d items", len(olderItems))
	}
}

// multiBlockTranscriptLines — записи assistant по три текстовых блока в строке.
func multiBlockTranscriptLines(cwd string, records int) []string {
	lines := []string{}
	for index := 1; index <= records; index++ {
		timestamp := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC).Add(time.Duration(index) * time.Second).UTC().Format(time.RFC3339)
		lines = append(lines, fmt.Sprintf(`{"type":"assistant","timestamp":%q,"cwd":%q,"uuid":"r-%d","message":{"role":"assistant","content":[`+
			`{"type":"text","text":"r%d-a"},{"type":"text","text":"r%d-b"},{"type":"text","text":"r%d-c"}]}}`,
			timestamp, cwd, index, index, index, index))
	}
	return lines
}

func TestLiveMergeCutKeepsRecordBoundary(testingT *testing.T) {
	transcriptPath := writeRawTranscript(testingT, multiBlockTranscriptLines("/home/dev/proj", 100), true)
	transcriptItems, _, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	if len(transcriptItems) != 300 {
		testingT.Fatalf("100 records * 3 blocks = 300 items, got %d", len(transcriptItems))
	}

	page := appendTranscriptItems(feedPage{Items: []feedItem{}, Pending: []feedItem{}}, transcriptItems)
	// Усечение идет по границе записи: 50-е отрезанное попало бы в середину
	// r17, поэтому отрезано 48 и первая видимая запись целая.
	if len(page.Items) != 252 {
		testingT.Fatalf("page must include the boundary record whole: %d items", len(page.Items))
	}
	if page.Items[0].Text != "r17-a" || page.Items[1].Text != "r17-b" || page.Items[2].Text != "r17-c" {
		testingT.Fatalf("the first surviving record must be whole: %q %q %q", page.Items[0].Text, page.Items[1].Text, page.Items[2].Text)
	}

	cursor := transcriptOlderCursor(page)
	if cursor == "" {
		testingT.Fatalf("older records must stay reachable")
	}
	olderItems, startOffset, readErr := readTranscriptWindow(transcriptPath, mustParseCursor(testingT, cursor), maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("older: %v", readErr)
	}
	if startOffset != 0 || len(olderItems) != 48 {
		testingT.Fatalf("older page must be r1..r16 (48 items), got %d (offset %d)", len(olderItems), startOffset)
	}
	seen := map[string]bool{}
	for _, item := range page.Items {
		seen[item.Text] = true
	}
	for _, item := range olderItems {
		if seen[item.Text] {
			testingT.Fatalf("overlap between live page and older page: %q", item.Text)
		}
		seen[item.Text] = true
	}
	if len(seen) != 300 {
		testingT.Fatalf("live page + older page must cover all 300 blocks exactly, got %d", len(seen))
	}
}

func TestTranscriptWindowSingleHugeRecordIsLimitError(testingT *testing.T) {
	savedBudget := maxWindowScanBytes
	maxWindowScanBytes = 4096
	defer func() { maxWindowScanBytes = savedBudget }()

	// Одна запись длиннее бюджета сканирования: явная ошибка, а не ложный
	// конец истории.
	hugeLine := `{"type":"user","timestamp":"2026-10-01T10:00:00Z","cwd":"/home/dev/proj","uuid":"huge","message":{"role":"user","content":"` +
		strings.Repeat("д", 1200000) + `"}}`
	transcriptPath := writeRawTranscript(testingT, []string{hugeLine}, true)
	if _, _, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems); readErr != errTranscriptWindowLimit {
		testingT.Fatalf("expected errTranscriptWindowLimit, got %v", readErr)
	}
}

func TestMergeTranscriptPropagatesScanProgress(testingT *testing.T) {
	savedBudget := maxWindowScanBytes
	maxWindowScanBytes = 4096
	defer func() { maxWindowScanBytes = savedBudget }()
	savedLocate := transcriptPathForSession
	defer func() { transcriptPathForSession = savedLocate }()

	lines := numberedTranscriptLines("/home/dev/proj", 20)
	for index := 0; index < 400; index++ {
		lines = append(lines, fmt.Sprintf(`{"type":"system","subtype":"status","timestamp":"2026-10-01T11:%02d:00Z","cwd":"/home/dev/proj"}`, index%60))
	}
	transcriptPath := writeRawTranscript(testingT, lines, true)
	transcriptPathForSession = func(sessionID string) string { return transcriptPath }

	// Служебный хвост за бюджетом: элементов нет, но курсор прогресса обязан
	// попасть в живую ленту, иначе история выглядит закончившейся.
	page := mergeTranscript(feedPage{Items: []feedItem{}, Pending: []feedItem{}}, "smoke-session")
	if len(page.Items) != 0 {
		testingT.Fatalf("service-only window must add no items, got %d", len(page.Items))
	}
	cursor := transcriptOlderCursor(page)
	if cursor == "" {
		testingT.Fatalf("scan progress must become the older cursor")
	}

	// Догрузка по курсору доходит до сообщений без потерь и дублей.
	seen := map[string]bool{}
	cursorValue := mustParseCursor(testingT, cursor)
	for guard := 0; guard < 200 && cursorValue > 0; guard++ {
		pageItems, nextOffset, readErr := readTranscriptWindow(transcriptPath, cursorValue, maxFeedItems)
		if readErr != nil {
			testingT.Fatalf("window: %v", readErr)
		}
		for _, item := range pageItems {
			if seen[item.Text] {
				testingT.Fatalf("duplicate while paging through the service tail: %q", item.Text)
			}
			seen[item.Text] = true
		}
		cursorValue = nextOffset
	}
	for index := 1; index <= 20; index++ {
		if !seen["m"+strconv.Itoa(index)] {
			testingT.Fatalf("message m%d lost behind the service tail", index)
		}
	}
}

func TestTranscriptItemIDsStableAcrossWindowShift(testingT *testing.T) {
	transcriptPath := writeRawTranscript(testingT, numberedTranscriptLines("/home/dev/proj", 300), true)

	windowBefore, _, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window: %v", readErr)
	}
	idBefore := ""
	for _, item := range windowBefore {
		if item.Text == "m200" {
			idBefore = item.ID
		}
	}
	if idBefore == "" {
		testingT.Fatalf("m200 must be in the first window")
	}

	// Append сдвигает окно: ID выжившей записи не должен зависеть от того,
	// сколько элементов было до нее в окне, иначе dedup ленты плодит дубли.
	file, openErr := os.OpenFile(transcriptPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if openErr != nil {
		testingT.Fatalf("open: %v", openErr)
	}
	for _, line := range numberedTranscriptLines("/home/dev/proj", 100) {
		if _, writeErr := file.WriteString(line + "\n"); writeErr != nil {
			testingT.Fatalf("append: %v", writeErr)
		}
	}
	file.Close()

	windowAfter, _, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		testingT.Fatalf("window after append: %v", readErr)
	}
	idAfter := ""
	seenIDs := map[string]bool{}
	for _, item := range windowAfter {
		if seenIDs[item.ID] {
			testingT.Fatalf("duplicate id within one window: %q", item.ID)
		}
		seenIDs[item.ID] = true
		if item.Text == "m200" {
			idAfter = item.ID
		}
	}
	if idAfter == "" {
		testingT.Fatalf("m200 must survive in the shifted window")
	}
	if idBefore != idAfter {
		testingT.Fatalf("id of the same record must be stable across windows: %q vs %q", idBefore, idAfter)
	}
}
