package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var sessionIDPattern = regexp.MustCompile(`^[0-9a-fA-F-]{8,80}$`)

// mergeTranscript добавляет переписку из основного jsonl Claude. После --resume
// tee текущего процесса часто не содержит старых реплик: они остаются в
// ~/.claude/projects/<проект>/<sessionId>.jsonl. Читается ограниченное окно
// хвоста (как и постраничная история): длинная строка с вложением не ломает
// весь merge, а более ранние сообщения догружаются курсором Older.
var transcriptPathForSession = findTranscriptPath

func mergeTranscript(page feedPage, sessionID string) feedPage {
	transcriptPath := transcriptPathForSession(sessionID)
	if transcriptPath == "" {
		return page
	}
	transcriptItems, startOffset, readErr := readTranscriptWindow(transcriptPath, 0, maxFeedItems)
	if readErr != nil {
		return page
	}
	// Даже без элементов прогресс сканирования сохраняется: служебный хвост
	// за бюджетом не должен выглядеть как конец истории.
	page.transcriptScanMin = startOffset
	if len(transcriptItems) == 0 {
		return page
	}
	return appendTranscriptItems(page, transcriptItems)
}

func appendTranscriptItems(page feedPage, transcriptItems []feedItem) feedPage {
	seenKeys := map[string]bool{}
	imageIndexes := map[string]int{}
	seenMessages := map[string]bool{}
	toolIndexes := map[string]int{}
	for index := range page.Items {
		item := page.Items[index]
		seenKeys[feedItemKey(item)] = true
		if item.Kind == "image" {
			imageIndexes[feedItemKey(item)] = index
		}
		if item.Kind == "message" && item.Text != "" {
			seenMessages[messageKey(item.Role, item.Text)] = true
		}
		if item.Kind == "tool" && item.ToolUseID != "" {
			toolIndexes[item.ToolUseID] = index
		}
	}
	for _, item := range transcriptItems {
		if item.Kind == "tool" && item.ToolUseID != "" {
			if existingIndex, found := toolIndexes[item.ToolUseID]; found {
				mergeToolDetails(&page.Items[existingIndex], item)
				page.noteTranscriptDuplicate(item)
				continue
			}
		}
		key := feedItemKey(item)
		if seenKeys[key] {
			if imageIndex, found := imageIndexes[key]; found && item.ImageName != "" {
				page.Items[imageIndex].ImageName = item.ImageName
			}
			page.noteTranscriptDuplicate(item)
			continue
		}
		if item.Kind == "message" && seenMessages[messageKey(item.Role, item.Text)] {
			page.noteTranscriptDuplicate(item)
			continue
		}
		page.Items = append(page.Items, item)
		itemIndex := len(page.Items) - 1
		seenKeys[key] = true
		if item.Kind == "message" {
			seenMessages[messageKey(item.Role, item.Text)] = true
		}
		if item.Kind == "tool" && item.ToolUseID != "" {
			toolIndexes[item.ToolUseID] = itemIndex
		}
	}
	sort.SliceStable(page.Items, func(left int, right int) bool {
		if page.Items[left].At == page.Items[right].At {
			return page.Items[left].ID < page.Items[right].ID
		}
		return page.Items[left].At < page.Items[right].At
	})
	if len(page.Items) > maxFeedItems {
		removedCount := len(page.Items) - maxFeedItems
		// Запись транскрипта (строка с несколькими блоками) не разрезается:
		// первая видимая запись включается целиком, страница может стать
		// чуть больше maxFeedItems — иначе отрезанные блоки записи окажутся
		// недоступны ни на этой, ни на более ранней странице.
		for removedCount > 0 {
			survivor := page.Items[removedCount]
			previous := page.Items[removedCount-1]
			if !survivor.fromTranscript || !previous.fromTranscript || previous.lineOffset != survivor.lineOffset {
				break
			}
			removedCount--
		}
		for _, removed := range page.Items[:removedCount] {
			if removed.fromTranscript && removed.lineOffset > page.transcriptCutMax {
				page.transcriptCutMax = removed.lineOffset
			}
		}
		page.Items = page.Items[removedCount:]
	}
	page.DialogAt = lastDialogAt(page)
	if page.DialogAt > page.LastActivity {
		page.LastActivity = page.DialogAt
	}
	return page
}

func feedItemKey(item feedItem) string {
	if item.Kind == "tool" && item.ToolUseID != "" {
		return "tool\x00" + item.ToolUseID
	}
	if item.Kind == "question" && item.RequestID != "" {
		return "question\x00" + item.RequestID
	}
	if item.Kind == "image" {
		if item.sourceUUID != "" {
			return strings.Join([]string{"image", item.sourceUUID, item.ImageID, strconv.Itoa(item.imageOrdinal)}, "\x00")
		}
		return strings.Join([]string{"image", item.ImageID, strconv.Itoa(item.imageOrdinal), strconv.FormatInt(item.At, 10)}, "\x00")
	}
	if item.sourceUUID != "" {
		return strings.Join([]string{item.Kind, item.sourceUUID, item.Role, item.Title, item.Text, item.Command}, "\x00")
	}
	if item.Kind == "message" {
		return "message\x00" + messageKey(item.Role, item.Text)
	}
	return strings.Join([]string{item.Kind, item.Role, item.Title, item.Text, item.Command, item.ToolUseID}, "\x00")
}

func mergeToolDetails(existing *feedItem, incoming feedItem) {
	if existing.Text == "" {
		existing.Text = incoming.Text
	}
	if existing.Title == "" {
		existing.Title = incoming.Title
	}
	if existing.Command == "" {
		existing.Command = incoming.Command
	}
	if existing.sourceUUID == "" {
		existing.sourceUUID = incoming.sourceUUID
	}
}

func messageKey(role string, text string) string {
	if role == "phone" {
		role = "user"
	}
	return role + "\n" + text
}

func findTranscriptPath(sessionID string) string {
	if !sessionIDPattern.MatchString(sessionID) {
		return ""
	}
	fileName := sessionID + ".jsonl"
	for _, pattern := range transcriptProjectsGlobs {
		roots, globErr := filepath.Glob(pattern)
		if globErr != nil {
			continue
		}
		for _, root := range roots {
			matches, matchErr := filepath.Glob(filepath.Join(root, "*", fileName))
			if matchErr != nil || len(matches) == 0 {
				continue
			}
			return matches[0]
		}
	}
	return ""
}

type transcriptLine struct {
	Type             string `json:"type"`
	UUID             string `json:"uuid"`
	ParentUUID       string `json:"parentUuid"`
	Timestamp        string `json:"timestamp"`
	IsCompactSummary bool   `json:"isCompactSummary"`
	IsMeta           bool   `json:"isMeta"`
	Message          struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// transcriptParser раскладывает строки транскрипта в элементы ленты. Каждый
// элемент получает стабильный ID на основе смещения строки в файле, поэтому
// страницы истории и повторные поллинги не плодят дублей.
type transcriptParser struct {
	items              []feedItem
	toolRowIndexes     map[string]int
	imageIndexesByUUID map[string][]int
}

func newTranscriptParser() *transcriptParser {
	return &transcriptParser{
		toolRowIndexes:     map[string]int{},
		imageIndexesByUUID: map[string][]int{},
	}
}

func (parser *transcriptParser) applyLine(line transcriptLine, offset int64) {
	if line.Type != "user" && line.Type != "assistant" {
		return
	}
	at := parseTranscriptTime(line.Timestamp)
	idPrefix := "tr-" + strconv.FormatInt(offset, 10) + "-"
	// Нумерация — внутри строки: смещение уже уникально, а общий счетчик
	// делал ID записи зависимым от границ окна (дубли в живой ленте при
	// сдвиге окна после append).
	lineSequence := 0
	if line.IsCompactSummary {
		appendCompact(&parser.items, &lineSequence, idPrefix, at, line.Message.Content, line.UUID)
		parser.markTranscriptLine(len(parser.items)-1, offset)
		return
	}
	role := line.Message.Role
	if role == "" {
		role = line.Type
	}
	previousCount := len(parser.items)
	appendWalked(&parser.items, parser.toolRowIndexes, parser.imageIndexesByUUID, &lineSequence, idPrefix, role, at, line.Message.Content, line.UUID, line.ParentUUID)
	for itemIndex := previousCount; itemIndex < len(parser.items); itemIndex++ {
		parser.markTranscriptLine(itemIndex, offset)
	}
	// Служебное уведомление о завершении фонового задания приходит записью
	// user: показываем его карточкой результата вместо сырого конверта.
	// Чужой или неполный текст, а также цитаты в ответах assistant не трогаем.
	for itemIndex := previousCount; itemIndex < len(parser.items); itemIndex++ {
		item := &parser.items[itemIndex]
		if item.Kind != "message" || item.Role != "user" {
			continue
		}
		card, isTaskResult := parseTaskNotificationText(item.Text)
		if !isTaskResult {
			continue
		}
		item.Kind = "task_result"
		item.Title = card.Title
		item.Text = card.Result
		item.TaskID = card.TaskID
		item.Usage = card.Usage
	}
	if line.IsMeta {
		for itemIndex := previousCount; itemIndex < len(parser.items); itemIndex++ {
			item := &parser.items[itemIndex]
			if item.Kind != "message" {
				continue
			}
			if reference := imageSourceRefPattern.FindStringSubmatch(item.Text); reference != nil {
				item.Kind = "image"
				item.ImageName = filepath.Base(strings.ReplaceAll(strings.TrimSpace(reference[1]), `\`, "/"))
				item.Text = ""
				item.imageOrdinal = itemIndex - previousCount + 1
			}
		}
	}
}

func (parser *transcriptParser) markTranscriptLine(itemIndex int, offset int64) {
	if itemIndex < 0 || itemIndex >= len(parser.items) {
		return
	}
	parser.items[itemIndex].fromTranscript = true
	parser.items[itemIndex].lineOffset = offset
}

// readTranscriptMessages читает хвост транскрипта (до maxHistoryBytes) целиком.
func readTranscriptMessages(transcriptPath string) ([]feedItem, error) {
	file, openErr := openHistoryReader(transcriptPath)
	if openErr != nil {
		return nil, openErr
	}
	defer file.Close()
	baseOffset, seekErr := file.Seek(0, io.SeekCurrent)
	if seekErr != nil {
		return nil, seekErr
	}
	parser := newTranscriptParser()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 8*1024*1024)
	consumed := int64(0)
	for scanner.Scan() {
		lineBytes := scanner.Bytes()
		lineOffset := baseOffset + consumed
		consumed += int64(len(lineBytes)) + 1
		var line transcriptLine
		if json.Unmarshal(lineBytes, &line) != nil {
			continue
		}
		parser.applyLine(line, lineOffset)
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return nil, scanErr
	}
	return parser.items, nil
}

const windowChunkBytes = 1 << 20

// maxWindowScanBytes — бюджет чтения одной страницы. Переменная, чтобы тесты
// могли прогнать исчерпание бюджета на маленьких файлах.
var maxWindowScanBytes = int64(64 << 20)

type transcriptLineChunk struct {
	offset int64
	data   []byte
}

// readTranscriptWindow возвращает до limit элементов ленты, собранных из строк
// транскрипта перед endOffset (endOffset <= 0 или больше размера — от конца
// файла). startOffset — смещение самой старой прочитанной строки: если оно
// больше 0, раньше в файле могут быть более старые сообщения. Сбор останавливается
// сразу по достижении limit строк диалога, поэтому страница ограничена
// логическими записями: много-блочная запись попадает в страницу целиком.
// Строки читаются блоками с конца, без сканера: строка с вложением может быть
// длиннее лимита bufio.Scanner. Чтение ограничено maxWindowScanBytes; при
// исчерпании бюджета возвращается прогресс-курсор, а не конец истории.
func readTranscriptWindow(transcriptPath string, endOffset int64, limit int) ([]feedItem, int64, error) {
	file, openErr := os.Open(transcriptPath)
	if openErr != nil {
		return nil, 0, openErr
	}
	defer file.Close()
	info, statErr := file.Stat()
	if statErr != nil {
		return nil, 0, statErr
	}
	size := info.Size()
	if endOffset <= 0 || endOffset > size {
		endOffset = size
	}

	lines := []transcriptLineChunk{} // собираются от новых к старым
	messageLines := 0
	position := endOffset
	carry := []byte{}
scanLoop:
	for {
		chunkStart := position - windowChunkBytes
		if chunkStart < 0 {
			chunkStart = 0
		}
		chunk := make([]byte, position-chunkStart)
		if _, readErr := file.ReadAt(chunk, chunkStart); readErr != nil {
			return nil, 0, readErr
		}
		buffer := append(chunk, carry...)
		cut := len(buffer)
		for {
			newlineIndex := bytes.LastIndexByte(buffer[:cut], '\n')
			if newlineIndex < 0 {
				break
			}
			line := buffer[newlineIndex+1 : cut]
			lineOffset := chunkStart + int64(newlineIndex) + 1
			cut = newlineIndex
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			lines = append(lines, transcriptLineChunk{offset: lineOffset, data: append([]byte(nil), line...)})
			if endOffset-lineOffset >= maxWindowScanBytes {
				break scanLoop
			}
			if bytes.Contains(line, []byte(`"type":"user"`)) || bytes.Contains(line, []byte(`"type":"assistant"`)) {
				messageLines++
				if messageLines >= limit {
					break scanLoop
				}
			}
		}
		position = chunkStart
		if endOffset-position >= maxWindowScanBytes {
			break
		}
		if position == 0 {
			firstLine := buffer[:cut]
			if len(bytes.TrimSpace(firstLine)) > 0 {
				lines = append(lines, transcriptLineChunk{offset: 0, data: append([]byte(nil), firstLine...)})
			}
			break
		}
		carry = buffer[:cut]
	}

	for left, right := 0, len(lines)-1; left < right; left, right = left+1, right-1 {
		lines[left], lines[right] = lines[right], lines[left]
	}
	if len(lines) == 0 {
		if position > 0 {
			// Ни одной целой строки в пределах бюджета (например, одна запись
			// длиннее maxWindowScanBytes): это явный предел, а не конец истории.
			return nil, 0, errTranscriptWindowLimit
		}
		return []feedItem{}, 0, nil
	}
	parser := newTranscriptParser()
	for _, chunk := range lines {
		var line transcriptLine
		if json.Unmarshal(chunk.data, &line) != nil {
			continue
		}
		parser.applyLine(line, chunk.offset)
	}
	return parser.items, lines[0].offset, nil
}

var errInvalidFeedCursor = fmt.Errorf("invalid before cursor")
var errTranscriptWindowLimit = fmt.Errorf("transcript window exceeds scan budget without a complete line")

// parseFeedCursor проверяет курсор постраничного чтения: смещение должно
// указывать на начало строки в пределах текущего размера файла.
func parseFeedCursor(rawCursor string, transcriptPath string) (int64, error) {
	if strings.TrimSpace(rawCursor) == "" {
		return 0, nil
	}
	cursor, parseErr := strconv.ParseInt(strings.TrimSpace(rawCursor), 10, 64)
	if parseErr != nil || cursor < 1 {
		return 0, errInvalidFeedCursor
	}
	info, statErr := os.Stat(transcriptPath)
	if statErr != nil {
		return 0, statErr
	}
	if cursor > info.Size() {
		return 0, errInvalidFeedCursor
	}
	if cursor < info.Size() {
		probe := make([]byte, 1)
		if _, readErr := func() (int, error) {
			file, openErr := os.Open(transcriptPath)
			if openErr != nil {
				return 0, openErr
			}
			defer file.Close()
			return file.ReadAt(probe, cursor-1)
		}(); readErr != nil {
			return 0, readErr
		}
		if probe[0] != '\n' {
			return 0, errInvalidFeedCursor
		}
	}
	return cursor, nil
}

// readTranscriptPage — одна страница истории транскрипта с курсором Older
// для перехода к более ранним сообщениям.
func readTranscriptPage(transcriptPath string, cursor int64) (feedPage, error) {
	items, startOffset, readErr := readTranscriptWindow(transcriptPath, cursor, maxFeedItems)
	if readErr != nil {
		return feedPage{}, readErr
	}
	page := feedPage{Items: items, Pending: []feedItem{}}
	if startOffset > 0 {
		page.Older = strconv.FormatInt(startOffset, 10)
	}
	page.DialogAt = lastDialogAt(page)
	page.LastActivity = page.DialogAt
	return page, nil
}

// transcriptOlderCursor вычисляет курсор более ранней истории для живой
// ленты: смещение самой старой строки транскрипта, покрытой лентой (попала
// в нее или пропущена как дубль tee). Все, что раньше, отдается постранично.
// Строки, отсеченные ограничением ленты (transcriptCutMax), покрытием не
// считаются: курсор обязан оставить их доступными для догрузки, даже ценой
// повторного показа дубля, — потеря сообщений хуже дубля.
func transcriptOlderCursor(page feedPage) string {
	coveredMin := int64(-1)
	consider := func(offset int64) {
		if page.transcriptCutMax > 0 && offset <= page.transcriptCutMax {
			return
		}
		if coveredMin < 0 || offset < coveredMin {
			coveredMin = offset
		}
	}
	for index := range page.Items {
		item := &page.Items[index]
		if item.fromTranscript {
			consider(item.lineOffset)
		}
	}
	if page.hasTranscriptDup {
		consider(page.transcriptDupMin)
	}
	// Прогресс сканирования: хвост, прочитанный без элементов (служебные
	// строки), уже учтен — курсор может продолжить историю за ним.
	if page.transcriptScanMin > 0 {
		consider(page.transcriptScanMin)
	}
	if coveredMin > 0 {
		return strconv.FormatInt(coveredMin, 10)
	}
	return ""
}

func parseTranscriptTime(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		parsed, parseErr := time.Parse(layout, raw)
		if parseErr == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}
