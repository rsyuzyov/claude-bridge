package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Каталог сохраненных транскриптов Claude.
// Живые сессии и сохраненные диалоги сливаются в единый список в
// mergeArchiveIntoSessions; история читается постранично через catalog.feed.
//
// key = sha256(канонический корень + относительный путь транскрипта + sessionId);
// абсолютный путь и владелец в JSON не отдаются. Продолжение диалога из
// истории в этом шаге не заявляется: статус честно "history".

const archiveMetaHeadBytes = 256 * 1024
const archiveMetaTailBytes = 256 * 1024
const archiveTitleRunes = 120

var archiveKeyPattern = regexp.MustCompile(`^arch-[0-9a-f]{64}$`)

type archiveSession struct {
	Key       string `json:"key"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Project   string `json:"project,omitempty"`
	DialogAt  int64  `json:"dialogAt"`
}

// archiveEntry — внутренняя запись: корень конфигурации и абсолютный путь
// к транскрипту остаются внутри процесса и не сериализуются.
type archiveEntry struct {
	session archiveSession
	path    string
}

type archiveMeta struct {
	cwd          string
	customTitle  string
	aiTitle      string
	summaryTitle string
	firstMessage string
	createdAt    int64
	updatedAt    int64
	hasDialogue  bool
	modTime      time.Time
	size         int64
}

type archiveCatalog struct {
	roots []string

	mu        sync.Mutex
	entries   map[string]archiveEntry
	metaCache map[string]archiveMeta
}

func newArchiveCatalog(roots []string) *archiveCatalog {
	canonicalRoots := []string{}
	seenRoots := map[string]bool{}
	for _, root := range roots {
		canonical := canonicalArchivePath(root)
		if canonical == "" || seenRoots[canonical] {
			continue
		}
		seenRoots[canonical] = true
		canonicalRoots = append(canonicalRoots, canonical)
	}
	sort.Strings(canonicalRoots)
	return &archiveCatalog{
		roots:     canonicalRoots,
		entries:   map[string]archiveEntry{},
		metaCache: map[string]archiveMeta{},
	}
}

// canonicalArchivePath приводит путь к абсолютному каноническому виду;
// на Windows регистр не значим, поэтому приводим к нижнему.
func canonicalArchivePath(path string) string {
	cleaned := strings.TrimSpace(path)
	if cleaned == "" {
		return ""
	}
	absolute, absErr := filepath.Abs(cleaned)
	if absErr != nil {
		absolute = cleaned
	}
	canonical := filepath.ToSlash(filepath.Clean(absolute))
	if runtime.GOOS == "windows" {
		canonical = strings.ToLower(canonical)
	}
	return canonical
}

func archiveSessionKey(canonicalRoot string, relativeTranscriptPath string, sessionID string) string {
	digest := sha256.Sum256([]byte(canonicalRoot + "\x00" + relativeTranscriptPath + "\x00" + sessionID))
	return "arch-" + hex.EncodeToString(digest[:])
}

// defaultArchiveRoots разворачивает transcriptProjectsGlobs в существующие корни конфигурации.
func defaultArchiveRoots() []string {
	roots := []string{}
	for _, pattern := range transcriptProjectsGlobs {
		matches, globErr := filepath.Glob(pattern)
		if globErr != nil {
			continue
		}
		roots = append(roots, matches...)
	}
	return roots
}

var defaultArchiveCatalogOnce sync.Once
var defaultArchiveCatalogInstance *archiveCatalog

func defaultArchiveCatalog() *archiveCatalog {
	defaultArchiveCatalogOnce.Do(func() {
		defaultArchiveCatalogInstance = newArchiveCatalog(defaultArchiveRoots())
	})
	return defaultArchiveCatalogInstance
}

// refresh перечисляет транскрипты во всех корнях и обновляет снимок каталога.
func (catalog *archiveCatalog) refresh() []archiveSession {
	entries := map[string]archiveEntry{}
	for _, root := range catalog.roots {
		projectDirs, readErr := os.ReadDir(root)
		if readErr != nil {
			continue
		}
		for _, projectDir := range projectDirs {
			if !projectDir.IsDir() {
				continue
			}
			catalog.scanProjectDir(root, filepath.Join(root, projectDir.Name()), entries)
		}
	}
	sessions := []archiveSession{}
	for key := range entries {
		sessions = append(sessions, entries[key].session)
	}
	sort.SliceStable(sessions, func(left int, right int) bool {
		return sessions[left].DialogAt > sessions[right].DialogAt
	})
	catalog.mu.Lock()
	catalog.entries = entries
	catalog.pruneMetaCacheLocked(entries)
	catalog.mu.Unlock()
	return sessions
}

// pruneMetaCacheLocked выбрасывает из кэша метаданные файлов, исчезнувших из снимка.
func (catalog *archiveCatalog) pruneMetaCacheLocked(entries map[string]archiveEntry) {
	activePaths := map[string]bool{}
	for key := range entries {
		activePaths[entries[key].path] = true
	}
	for cachedPath := range catalog.metaCache {
		if !activePaths[cachedPath] {
			delete(catalog.metaCache, cachedPath)
		}
	}
}

func (catalog *archiveCatalog) scanProjectDir(root string, projectDirPath string, entries map[string]archiveEntry) {
	files, readErr := os.ReadDir(projectDirPath)
	if readErr != nil {
		return
	}
	for _, file := range files {
		// Только регулярные файлы: симлинки за пределы корня не читаем.
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".jsonl") {
			continue
		}
		sessionID := strings.TrimSuffix(file.Name(), ".jsonl")
		if !sessionIDPattern.MatchString(sessionID) {
			continue
		}
		transcriptPath := filepath.Join(projectDirPath, file.Name())
		meta, metaErr := catalog.metadata(transcriptPath)
		if metaErr != nil || !meta.hasDialogue {
			continue
		}
		relativePath := filepath.ToSlash(filepath.Join(projectDirPath[len(root):], file.Name()))
		relativePath = strings.TrimPrefix(relativePath, "/")
		key := archiveSessionKey(root, relativePath, sessionID)
		dialogAt := meta.updatedAt
		if dialogAt == 0 {
			dialogAt = meta.modTime.UnixMilli()
		}
		entries[key] = archiveEntry{
			session: archiveSession{
				Key:       key,
				SessionID: sessionID,
				Name:      archiveTitle(meta),
				Cwd:       meta.cwd,
				Project:   projectLabel(meta.cwd),
				DialogAt:  dialogAt,
			},
			path: transcriptPath,
		}
	}
}

func archiveTitle(meta archiveMeta) string {
	for _, candidate := range []string{meta.customTitle, meta.aiTitle, meta.summaryTitle, meta.firstMessage} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return truncateRunes(trimmed, archiveTitleRunes)
		}
	}
	return ""
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// metadata читает метаданные транскрипта с кэшем по mtime/size: при поллинге
// неизмененный файл не перечитывается.
func (catalog *archiveCatalog) metadata(transcriptPath string) (archiveMeta, error) {
	info, statErr := os.Stat(transcriptPath)
	if statErr != nil {
		return archiveMeta{}, statErr
	}
	if !info.Mode().IsRegular() {
		return archiveMeta{}, fmt.Errorf("not a regular file: %s", transcriptPath)
	}
	catalog.mu.Lock()
	cached, found := catalog.metaCache[transcriptPath]
	catalog.mu.Unlock()
	if found && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached, nil
	}
	meta, readErr := readArchiveMeta(transcriptPath, info)
	if readErr != nil {
		return archiveMeta{}, readErr
	}
	catalog.mu.Lock()
	catalog.metaCache[transcriptPath] = meta
	catalog.mu.Unlock()
	return meta, nil
}

type archiveMetaLine struct {
	Type       string `json:"type"`
	Timestamp  string `json:"timestamp"`
	Cwd        string `json:"cwd"`
	Summary    string `json:"summary"`
	CustomName string `json:"customTitle"`
	AiName     string `json:"aiTitle"`
	Message    struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// readArchiveMeta читает только голову и хвост файла: голова дает cwd и начало
// диалога, хвост — время последней реплики и поздние custom-title/ai-title.
// Ограничение: заголовок, записанный в середине файла больше head+tail, не попадет
// в окно чтения — тогда берется summary или первая реплика.
func readArchiveMeta(transcriptPath string, info os.FileInfo) (archiveMeta, error) {
	meta := archiveMeta{modTime: info.ModTime(), size: info.Size()}
	file, openErr := os.Open(transcriptPath)
	if openErr != nil {
		return archiveMeta{}, openErr
	}
	defer file.Close()

	headSize := info.Size()
	if headSize > archiveMetaHeadBytes {
		headSize = archiveMetaHeadBytes
	}
	headBuffer := make([]byte, headSize)
	headRead, headErr := io.ReadFull(file, headBuffer)
	if headErr != nil && headErr != io.EOF && headErr != io.ErrUnexpectedEOF {
		return archiveMeta{}, headErr
	}
	applyArchiveMetaChunk(&meta, headBuffer[:headRead], false)

	if info.Size() > headSize {
		tailSize := info.Size() - headSize
		if tailSize > archiveMetaTailBytes {
			tailSize = archiveMetaTailBytes
		}
		tailBuffer := make([]byte, tailSize)
		if _, seekErr := file.Seek(info.Size()-tailSize, io.SeekStart); seekErr != nil {
			return archiveMeta{}, seekErr
		}
		tailRead, tailErr := io.ReadFull(file, tailBuffer)
		if tailErr != nil && tailErr != io.EOF && tailErr != io.ErrUnexpectedEOF {
			return archiveMeta{}, tailErr
		}
		applyArchiveMetaChunk(&meta, tailBuffer[:tailRead], true)
	}
	return meta, nil
}

func applyArchiveMetaChunk(meta *archiveMeta, chunk []byte, dropFirstLine bool) {
	if dropFirstLine {
		if newlineIndex := bytes.IndexByte(chunk, '\n'); newlineIndex >= 0 {
			chunk = chunk[newlineIndex+1:]
		} else {
			return
		}
	}
	scanner := bufio.NewScanner(bytes.NewReader(chunk))
	scanner.Buffer(make([]byte, 1024*1024), 4*1024*1024)
	for scanner.Scan() {
		lineBytes := bytes.TrimSpace(scanner.Bytes())
		if len(lineBytes) == 0 || lineBytes[0] != '{' {
			continue
		}
		var line archiveMetaLine
		if json.Unmarshal(lineBytes, &line) != nil {
			continue
		}
		applyArchiveMetaLine(meta, line)
	}
}

// applyArchiveMetaLine учитывает в createdAt/updatedAt только реплики диалога:
// timestamp служебных строк (status, custom-title) не должен сдвигать dialogAt.
func applyArchiveMetaLine(meta *archiveMeta, line archiveMetaLine) {
	if meta.cwd == "" && strings.TrimSpace(line.Cwd) != "" {
		meta.cwd = strings.TrimSpace(line.Cwd)
	}
	switch line.Type {
	case "custom-title":
		if strings.TrimSpace(line.CustomName) != "" {
			meta.customTitle = strings.TrimSpace(line.CustomName)
		}
	case "ai-title":
		if strings.TrimSpace(line.AiName) != "" {
			meta.aiTitle = strings.TrimSpace(line.AiName)
		}
	case "summary":
		if meta.summaryTitle == "" && strings.TrimSpace(line.Summary) != "" {
			meta.summaryTitle = strings.TrimSpace(line.Summary)
		}
	case "user", "assistant":
		text := contentText(line.Message.Content)
		if text == "" {
			return
		}
		meta.hasDialogue = true
		if line.Type == "user" && meta.firstMessage == "" {
			meta.firstMessage = text
		}
		at := parseTranscriptTime(line.Timestamp)
		if at > 0 {
			if meta.createdAt == 0 || at < meta.createdAt {
				meta.createdAt = at
			}
			if at > meta.updatedAt {
				meta.updatedAt = at
			}
		}
	}
}

// lookup возвращает запись по непрозрачному ключу из актуального снимка.
func (catalog *archiveCatalog) lookup(key string) (archiveEntry, bool) {
	catalog.mu.Lock()
	entry, found := catalog.entries[key]
	catalog.mu.Unlock()
	return entry, found
}

// feed отдает страницу истории сохраненной сессии. beforeRaw — курсор более
// ранней страницы (смещение строки в файле), пустой — последняя страница.
// Если ключ не найден в снимке (сессия появилась после перечисления или
// процесс перезапущен), снимок обновляется один раз.
func (catalog *archiveCatalog) feed(key string, beforeRaw string) (feedPage, error) {
	entry, found := catalog.lookup(key)
	if !found {
		catalog.refresh()
		entry, found = catalog.lookup(key)
	}
	if !found {
		return feedPage{}, os.ErrNotExist
	}
	cursor, cursorErr := parseFeedCursor(beforeRaw, entry.path)
	if cursorErr != nil {
		return feedPage{}, cursorErr
	}
	page, readErr := readTranscriptPage(entry.path, cursor)
	if readErr != nil {
		return feedPage{}, readErr
	}
	page.ReadOnly = true
	if page.LastActivity == 0 {
		page.LastActivity = entry.session.DialogAt
	}
	return page, nil
}

// mergeArchiveIntoSessions дополняет живой реестр сохраненными диалогами:
// совпадение по sessionId и каноническому cwd поглощается живой строкой
// (ей передается стабильный key), остальные транскрипты — отдельные строки
// со статусом "history". Один sessionId в разных проектах/корнях дает
// разные ключи и не схлопывается. Совпадения ищутся только среди исходных
// живых строк: добавленные строки истории не участвуют, иначе второй
// транскрипт того же sessionId+cwd из другого корня затер бы ключ первого.
func mergeArchiveIntoSessions(live []sessionMap, catalog *archiveCatalog) []sessionMap {
	liveCount := len(live)
	for index := range live {
		live[index].Status = "live"
	}
	archived := catalog.refresh()
	consumedLive := map[int]bool{}
	for _, archivedSession := range archived {
		matchedIndex := -1
		if archivedSession.SessionID != "" && archivedSession.Cwd != "" {
			for index := 0; index < liveCount; index++ {
				liveSession := live[index]
				if consumedLive[index] || liveSession.SessionID != archivedSession.SessionID || liveSession.Cwd == "" {
					continue
				}
				if canonicalArchivePath(liveSession.Cwd) == canonicalArchivePath(archivedSession.Cwd) {
					matchedIndex = index
					break
				}
			}
		}
		if matchedIndex >= 0 {
			consumedLive[matchedIndex] = true
			live[matchedIndex].Key = archivedSession.Key
			continue
		}
		live = append(live, sessionMap{
			Key:       archivedSession.Key,
			SessionID: archivedSession.SessionID,
			Name:      archivedSession.Name,
			Cwd:       archivedSession.Cwd,
			Project:   archivedSession.Project,
			DialogAt:  archivedSession.DialogAt,
			Status:    "history",
		})
	}
	return live
}

// feedArchiveCatalog — точка подмены каталога в тестах обработчиков.
var feedArchiveCatalog = defaultArchiveCatalog

func handleArchiveFeed(response http.ResponseWriter, request *http.Request, key string, beforeRaw string) {
	page, feedErr := feedArchiveCatalog().feed(key, beforeRaw)
	if feedErr != nil {
		if feedErr == os.ErrNotExist {
			http.Error(response, "archived session not found", http.StatusNotFound)
			return
		}
		if feedErr == errInvalidFeedCursor {
			http.Error(response, "before", http.StatusBadRequest)
			return
		}
		http.Error(response, feedErr.Error(), http.StatusInternalServerError)
		return
	}
	registerFeedImages(&page, archiveImageScope(key))
	renderFeedHTML(&page)
	writeJSON(response, page)
}

// archiveImageScope связывает зарегистрированные изображения с непрозрачным
// ключом каталога: байты отдаются только тому, кто читал ленту этой истории.
func archiveImageScope(key string) string {
	return "k:" + key
}
