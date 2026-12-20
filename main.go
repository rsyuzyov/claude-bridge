// claude-bridge-wrapper — прозрачная обертка над claude.exe для точки
// claudeCode.claudeProcessWrapper расширения VS Code.
//
// Конвенция вызова (из extension.js): wrapper <путь к claude.exe> <аргументы>.
// Режимы:
//   - служебный вызов (--version, auth status и т.п.) — чистый passthrough;
//   - сессия (в аргументах есть "--input-format stream-json") — passthrough,
//     tee обоих направлений в jsonl-журнал и инжект-канал: TCP на 127.0.0.1,
//     порт записан в map\<pid>.json. Каталоги — в paths_windows.go / paths_other.go.
//     Каждая строка, пришедшая по TCP, уходит в stdin сессии как кадр
//     stream-json (user-сообщение) и дублируется в tee с lane="inject".
//
// Диагностика — только в журнал: stdout/stderr wrapper'а являются
// протокольными потоками расширения, мусорить в них нельзя.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Каталоги по ОС: paths_windows.go / paths_other.go.

var sessionIDPattern = regexp.MustCompile(`"session_id"\s*:\s*"([0-9a-f-]{36})"`)

// sessionMap — карта живой сессии для внешних клиентов (демон, тесты).
type sessionMap struct {
	Pid       int      `json:"pid"`
	Port      int      `json:"port"`
	Binary    string   `json:"binary"`
	Args      []string `json:"args"`
	SessionID string   `json:"sessionId,omitempty"`
	Name      string   `json:"name,omitempty"`
	Cwd       string   `json:"cwd,omitempty"`
	StartedAt int64    `json:"startedAt"`
}

func main() {
	if len(os.Args) < 2 {
		// usage в stderr допустим: без аргументов расширение нас не вызывает
		fmt.Fprintln(os.Stderr, "usage: claude-bridge-wrapper <claude-exe> [args...]")
		os.Exit(2)
	}
	realBinary := os.Args[1]
	childArgs := os.Args[2:]

	sessionMode := false
	for _, argument := range childArgs {
		if argument == "stream-json" {
			sessionMode = true
		}
	}

	var teeFile *os.File
	if sessionMode {
		if err := os.MkdirAll(logDir, 0o755); err == nil {
			logName := fmt.Sprintf("session-%d-%d.jsonl", os.Getpid(), time.Now().Unix())
			teeFile, _ = os.Create(filepath.Join(logDir, logName))
		}
		if teeFile != nil {
			fmt.Fprintf(teeFile, `{"wrapper":"start","pid":%d,"binary":%q,"args":%q}`+"\n",
				os.Getpid(), realBinary, childArgs)
		}
	}

	child := exec.Command(realBinary, childArgs...)
	childStdin, err := child.StdinPipe()
	if err != nil {
		os.Exit(3)
	}
	childStdout, err := child.StdoutPipe()
	if err != nil {
		os.Exit(3)
	}
	childStderr, err := child.StderrPipe()
	if err != nil {
		os.Exit(3)
	}
	if err := child.Start(); err != nil {
		// расширение ждет spawn-ошибку на stderr
		fmt.Fprintf(os.Stderr, "wrapper: cannot start %s: %v\n", realBinary, err)
		os.Exit(3)
	}

	// stdin ребенка теперь пишут два источника (панель и инжект) — под мьютексом
	var stdinMutex sync.Mutex
	writeToChild := func(data []byte) {
		stdinMutex.Lock()
		defer stdinMutex.Unlock()
		written := 0
		for written < len(data) {
			writeCount, writeErr := childStdin.Write(data[written:])
			if writeErr != nil {
				return
			}
			written += writeCount
		}
	}

	workingDir, _ := os.Getwd()
	currentMap := &sessionMap{
		Pid:       os.Getpid(),
		Binary:    realBinary,
		Args:      childArgs,
		Cwd:       workingDir,
		StartedAt: time.Now().Unix(),
	}
	var mapMutex sync.Mutex
	var mapPath string
	if sessionMode {
		os.MkdirAll(mapDir, 0o755)
		mapPath = filepath.Join(mapDir, fmt.Sprintf("%d.json", os.Getpid()))
		writeMap := func() {
			mapMutex.Lock()
			defer mapMutex.Unlock()
			encoded, _ := json.Marshal(currentMap)
			os.WriteFile(mapPath, encoded, 0o644)
		}
		writeMap()
		defer os.Remove(mapPath)

		listener, listenErr := net.Listen("tcp", "127.0.0.1:0")
		if listenErr == nil {
			currentMap.Port = listener.Addr().(*net.TCPAddr).Port
			writeMap()
			go func() {
				for {
					conn, acceptErr := listener.Accept()
					if acceptErr != nil {
						return
					}
					go func(openConn net.Conn) {
						defer openConn.Close()
						scanner := bufio.NewScanner(openConn)
						scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
						for scanner.Scan() {
							line := scanner.Bytes()
							if len(line) == 0 || line[0] != '{' {
								continue
							}
							frame := append(append([]byte{}, line...), '\n')
							writeToChild(frame)
							if teeFile != nil {
								fmt.Fprintf(teeFile, `{"lane":"inject","ts":%d,"data":%q}`+"\n",
									time.Now().UnixMilli(), string(line))
							}
						}
					}(conn)
				}
			}()
			defer listener.Close()
		}

		// как только в stdout мелькнул session_id — дописываем его в карту
		go func() {
			for seen := range sessionIDSeen {
				mapMutex.Lock()
				if currentMap.SessionID == "" {
					currentMap.SessionID = seen
				}
				encoded, _ := json.Marshal(currentMap)
				mapMutex.Unlock()
				os.WriteFile(mapPath, encoded, 0o644)
			}
		}()
		// имя сессии реестр пишет не сразу и потом переименовывает — освежаем, пока живы
		go refreshSessionName(currentMap, &mapMutex, mapPath)
	}

	var copyGroup sync.WaitGroup
	copyGroup.Add(3)
	go func() {
		defer copyGroup.Done()
		bufferedReader := bufio.NewReader(os.Stdin)
		for {
			chunk, readErr := bufferedReader.ReadBytes('\n')
			if len(chunk) > 0 {
				writeToChild(chunk)
				if teeFile != nil {
					fmt.Fprintf(teeFile, `{"lane":"in","ts":%d,"data":%q}`+"\n",
						time.Now().UnixMilli(), string(chunk))
				}
			}
			if readErr != nil {
				break
			}
		}
		stdinMutex.Lock()
		childStdin.Close()
		stdinMutex.Unlock()
	}()
	go func() {
		defer copyGroup.Done()
		copyWithTee(os.Stdout, childStdout, teeFile, "out")
	}()
	go func() {
		defer copyGroup.Done()
		io.Copy(os.Stderr, childStderr)
	}()

	waitErr := child.Wait()
	copyGroup.Wait()

	if teeFile != nil {
		exitCode := 0
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		fmt.Fprintf(teeFile, `{"wrapper":"exit","exitCode":%d}`+"\n", exitCode)
		teeFile.Close()
	}
	if waitErr != nil {
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		os.Exit(1)
	}
}

// sessionIDSeen — канал найденных в stdout session_id (первый нужен для карты)
var sessionIDSeen = make(chan string, 8)

// refreshSessionName подтягивает имя из ~/.claude/sessions по sessionId.
// Реестр знает pid самого claude.exe, а не wrapper, поэтому стыкуемся по id.
func refreshSessionName(current *sessionMap, mapMutex *sync.Mutex, mapPath string) {
	for {
		time.Sleep(2 * time.Second)
		mapMutex.Lock()
		sessionID := current.SessionID
		knownName := current.Name
		mapMutex.Unlock()
		if _, statErr := os.Stat(mapPath); os.IsNotExist(statErr) {
			mapMutex.Lock()
			encoded, _ := json.Marshal(current)
			mapMutex.Unlock()
			os.WriteFile(mapPath, encoded, 0o644)
		}
		if sessionID == "" {
			continue
		}
		name, found := lookupSessionName(sessionID)
		if !found || name == knownName {
			continue
		}
		mapMutex.Lock()
		current.Name = name
		encoded, _ := json.Marshal(current)
		mapMutex.Unlock()
		os.WriteFile(mapPath, encoded, 0o644)
	}
}

func lookupSessionName(sessionID string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	derivedName := ""
	matches, _ := filepath.Glob(filepath.Join(home, ".claude", "sessions", "*.json"))
	for _, registryPath := range matches {
		raw, readErr := os.ReadFile(registryPath)
		if readErr != nil {
			continue
		}
		var record struct {
			SessionID string `json:"sessionId"`
			Name      string `json:"name"`
		}
		if json.Unmarshal(raw, &record) != nil || record.SessionID != sessionID {
			continue
		}
		derivedName = record.Name
		break
	}
	if title, found := readLatestSessionTitle(home, sessionID); found {
		return title, true
	}
	return derivedName, derivedName != ""
}

// readLatestSessionTitle берет тот же ai-title из транскрипта, который показывает
// панель VS Code. Транскрипт ищем по sessionId, не вычисляя slug рабочего каталога.
func readLatestSessionTitle(home string, sessionID string) (string, bool) {
	matches, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", sessionID+".jsonl"))
	for _, transcriptPath := range matches {
		if title, found := readLatestTitle(transcriptPath); found {
			return title, true
		}
	}
	return "", false
}

const titleSearchBytes = 256 * 1024

// readLatestTitle читает хвост, где ai-title появляется после очередного хода.
// Для старого транскрипта без свежей записи дополнительно проверяем начало файла.
func readLatestTitle(transcriptPath string) (string, bool) {
	file, openErr := os.Open(transcriptPath)
	if openErr != nil {
		return "", false
	}
	defer file.Close()
	info, statErr := file.Stat()
	if statErr != nil {
		return "", false
	}
	startOffset := info.Size() - titleSearchBytes
	if startOffset < 0 {
		startOffset = 0
	}
	if _, seekErr := file.Seek(startOffset, io.SeekStart); seekErr != nil {
		return "", false
	}
	tail, readErr := io.ReadAll(io.LimitReader(file, titleSearchBytes))
	if readErr != nil {
		return "", false
	}
	content := tail
	if startOffset > 0 {
		if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
			return "", false
		}
		head, readErr := io.ReadAll(io.LimitReader(file, titleSearchBytes))
		if readErr != nil {
			return "", false
		}
		content = append(head, tail...)
	}
	return preferredTitle(content)
}

func preferredTitle(content []byte) (string, bool) {
	lines := strings.Split(string(content), "\n")
	latestAI := ""
	for lineIndex := len(lines) - 1; lineIndex >= 0; lineIndex-- {
		var record struct {
			Type        string `json:"type"`
			AITitle     string `json:"aiTitle"`
			CustomTitle string `json:"customTitle"`
		}
		if json.Unmarshal([]byte(lines[lineIndex]), &record) != nil {
			continue
		}
		switch record.Type {
		case "custom-title":
			if title := strings.TrimSpace(record.CustomTitle); title != "" {
				return title, true
			}
		case "ai-title":
			if latestAI == "" {
				latestAI = strings.TrimSpace(record.AITitle)
			}
		}
	}
	return latestAI, latestAI != ""
}

// copyWithTee копирует src → dst чанками; при живом tee-файле каждый чанк
// дублируется строкой {"lane":..., "ts":..., "data":...}.
// Трафик stream-json построчный, поэтому чанк пишем как JSON-строку в поле data.
// В полосе "out" попутно ищем session_id для карты сессии.
func copyWithTee(dst io.Writer, src io.Reader, teeFile *os.File, lane string) {
	buffer := make([]byte, 64*1024)
	for {
		readCount, readErr := src.Read(buffer)
		if readCount > 0 {
			chunk := buffer[:readCount]
			written := 0
			for written < len(chunk) {
				writeCount, writeErr := dst.Write(chunk[written:])
				if writeErr != nil {
					return
				}
				written += writeCount
			}
			if lane == "out" {
				if match := sessionIDPattern.FindSubmatch(chunk); match != nil {
					select {
					case sessionIDSeen <- string(match[1]):
					default:
					}
				}
			}
			if teeFile != nil {
				fmt.Fprintf(teeFile, `{"lane":%q,"ts":%d,"data":%q}`+"\n",
					lane, time.Now().UnixMilli(), string(chunk))
			}
		}
		if readErr != nil {
			return
		}
	}
}
