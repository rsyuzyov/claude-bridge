package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Реестр хранит только байты изображений, уже встреченных при разборе ленты
// конкретной сессии. Отдельного эндпоинта по пути нет: отдать можно лишь то,
// что парсер увидел в tee/транскрипте этой сессии.
const maxServedImageBytes = 20 * 1024 * 1024

// Размер проверяется по закодированной строке до DecodeString.
const maxEncodedImageBytes = (maxServedImageBytes+2)/3*4 + 4

var maxRegistryImageBytes = 64 * 1024 * 1024

var imageIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

type storedImage struct {
	mediaType string
	content   []byte
}

var imageRegistry = struct {
	sync.Mutex
	entries    map[string]storedImage
	order      []string
	totalBytes int
}{entries: map[string]storedImage{}}

func resetImageRegistry() {
	imageRegistry.Lock()
	defer imageRegistry.Unlock()
	imageRegistry.entries = map[string]storedImage{}
	imageRegistry.order = nil
	imageRegistry.totalBytes = 0
}

func registryKey(scope string, imageID string) string {
	return scope + "/" + imageID
}

// liveImageScope — область реестра живой сессии. Сохраненная история
// регистрирует изображения под ключом каталога (archiveImageScope).
func liveImageScope(processID int) string {
	return "p:" + strconv.Itoa(processID)
}

func imageContentID(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:8])
}

// registerImage связывает байты с сессией и возвращает идентификатор и размеры.
// Вызывается из readFeed для каждого изображения, попавшего в ленту. Тип
// проверяется по содержимому, как во вложениях композера: заявленный тип без
// совпадения со сниффом отклоняется.
func registerImage(processID int, content []byte, mediaType string) (string, int, int, error) {
	return registerImageForScope(liveImageScope(processID), content, mediaType)
}

func registerImageForScope(scope string, content []byte, mediaType string) (string, int, int, error) {
	if len(content) == 0 {
		return "", 0, 0, fmt.Errorf("пустое изображение")
	}
	if len(content) > maxServedImageBytes {
		return "", 0, 0, fmt.Errorf("изображение больше %d МБ", maxServedImageBytes/(1024*1024))
	}
	resolvedType, mediaErr := resolveAttachmentMediaType(mediaType, content)
	if mediaErr != nil {
		return "", 0, 0, mediaErr
	}
	if !supportedImageMediaType(resolvedType) {
		return "", 0, 0, fmt.Errorf("формат изображения %s не поддерживается", resolvedType)
	}
	width, height := imageDimensions(content)
	if width > 16384 || height > 16384 || int64(width)*int64(height) > 100_000_000 {
		return "", 0, 0, fmt.Errorf("слишком большие размеры изображения")
	}
	imageID := imageContentID(content)

	imageRegistry.Lock()
	defer imageRegistry.Unlock()
	key := registryKey(scope, imageID)
	if _, exists := imageRegistry.entries[key]; !exists {
		imageRegistry.entries[key] = storedImage{mediaType: resolvedType, content: content}
		imageRegistry.order = append(imageRegistry.order, key)
		imageRegistry.totalBytes += len(content)
		for imageRegistry.totalBytes > maxRegistryImageBytes && len(imageRegistry.order) > 0 {
			oldest := imageRegistry.order[0]
			imageRegistry.order = imageRegistry.order[1:]
			imageRegistry.totalBytes -= len(imageRegistry.entries[oldest].content)
			delete(imageRegistry.entries, oldest)
		}
	}
	return imageID, width, height, nil
}

func imageDimensions(content []byte) (int, int) {
	config, _, decodeErr := image.DecodeConfig(bytes.NewReader(content))
	if decodeErr != nil {
		return 0, 0
	}
	return config.Width, config.Height
}

func lookupRegisteredImage(processID int, imageID string) (storedImage, bool) {
	return lookupImageForScope(liveImageScope(processID), imageID)
}

func lookupImageForScope(scope string, imageID string) (storedImage, bool) {
	imageRegistry.Lock()
	defer imageRegistry.Unlock()
	found, ok := imageRegistry.entries[registryKey(scope, imageID)]
	return found, ok
}

// registerFeedImages регистрирует байты изображений страницы ленты под
// указанной областью; в JSON уходят только идентификатор, тип и размеры.
func registerFeedImages(page *feedPage, scope string) {
	for index := range page.Items {
		item := &page.Items[index]
		if item.Kind != "image" || len(item.imageContent) == 0 {
			continue
		}
		imageID, width, height, registerErr := registerImageForScope(scope, item.imageContent, item.ImageMediaType)
		if registerErr != nil {
			item.ImageID = ""
			item.ImageMediaType = ""
			item.ImageWidth = 0
			item.ImageHeight = 0
			continue
		}
		item.ImageID = imageID
		item.ImageWidth = width
		item.ImageHeight = height
	}
}

// parseImagePiece разбирает блок image транскрипта. Сырой base64 в ленту не
// уходит: в элемент попадают только идентификатор, тип и размеры, а байты
// ждут регистрации по pid в readFeed. Битый или слишком большой блок не
// исчезает, а становится недоступным чипом (без ImageID).
func parseImagePiece(rawSource json.RawMessage) (contentPiece, bool) {
	var source struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
	}
	if json.Unmarshal(rawSource, &source) != nil {
		return contentPiece{Kind: "image"}, true
	}
	piece := contentPiece{Kind: "image", ImageMediaType: source.MediaType}
	if source.Type != "base64" || len(source.Data) == 0 || len(source.Data) > maxEncodedImageBytes {
		return piece, true
	}
	decoded, decodeErr := base64.StdEncoding.DecodeString(source.Data)
	if decodeErr != nil || len(decoded) == 0 {
		return piece, true
	}
	width, height := imageDimensions(decoded)
	piece.ImageID = imageContentID(decoded)
	piece.ImageWidth = width
	piece.ImageHeight = height
	piece.imageContent = decoded
	return piece, true
}

func handleImage(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	scope := ""
	if rawPid := strings.TrimSpace(request.URL.Query().Get("pid")); rawPid != "" {
		processID, parseErr := strconv.Atoi(rawPid)
		if parseErr != nil || processID <= 0 {
			http.Error(response, "pid", http.StatusBadRequest)
			return
		}
		scope = liveImageScope(processID)
	} else if key := strings.TrimSpace(request.URL.Query().Get("key")); key != "" {
		if !archiveKeyPattern.MatchString(key) {
			http.Error(response, "key", http.StatusBadRequest)
			return
		}
		scope = archiveImageScope(key)
	} else {
		http.Error(response, "pid or key", http.StatusBadRequest)
		return
	}
	imageID := request.URL.Query().Get("id")
	if !imageIDPattern.MatchString(imageID) {
		http.Error(response, "id", http.StatusBadRequest)
		return
	}
	found, ok := lookupImageForScope(scope, imageID)
	if !ok {
		http.NotFound(response, request)
		return
	}
	response.Header().Set("Content-Type", found.mediaType)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set("Cache-Control", "private, max-age=300")
	response.Write(found.content)
}
