package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixturePNGBase64(testingT *testing.T, width int, height int) string {
	testingT.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for pixelY := 0; pixelY < height; pixelY++ {
		for pixelX := 0; pixelX < width; pixelX++ {
			canvas.Set(pixelX, pixelY, color.RGBA{R: 200, G: 90, B: 50, A: 255})
		}
	}
	var buffer bytes.Buffer
	if encodeErr := png.Encode(&buffer, canvas); encodeErr != nil {
		testingT.Fatal(encodeErr)
	}
	return base64.StdEncoding.EncodeToString(buffer.Bytes())
}

func TestParseHistoryEmitsImageItemsInsteadOfPlaceholder(testingT *testing.T) {
	firstImage := fixturePNGBase64(testingT, 3, 2)
	secondImage := fixturePNGBase64(testingT, 5, 4)
	userFrame := `{"type":"user","uuid":"user-with-images","message":{"role":"user","content":[` +
		`{"type":"text","text":"И еще хотелось бы картинки"},` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + firstImage + `"}},` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + secondImage + `"}}]}}`
	var logText strings.Builder
	logText.WriteString(teeLine(testingT, "in", 1000, userFrame+"\n"))

	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Items) != 3 {
		testingT.Fatalf("expected message and two image items, got %#v", page.Items)
	}
	messageItem := page.Items[0]
	if messageItem.Kind != "message" || messageItem.Text != "И еще хотелось бы картинки" {
		testingT.Fatalf("unexpected message item: %#v", messageItem)
	}
	for index, imageItem := range page.Items[1:] {
		if imageItem.Kind != "image" {
			testingT.Fatalf("item %d is not an image chip: %#v", index, imageItem)
		}
		if imageItem.ImageID == "" || imageItem.ImageMediaType != "image/png" {
			testingT.Fatalf("item %d misses image identity: %#v", index, imageItem)
		}
		if imageItem.Role != "user" {
			testingT.Fatalf("item %d lost the author role: %#v", index, imageItem)
		}
		if imageItem.Text != "" {
			testingT.Fatalf("item %d carries placeholder text: %#v", index, imageItem)
		}
	}
	firstChip := page.Items[1]
	secondChip := page.Items[2]
	if firstChip.ImageID == secondChip.ImageID {
		testingT.Fatalf("distinct images collapsed to one id: %#v vs %#v", firstChip, secondChip)
	}
	if firstChip.ImageWidth != 3 || firstChip.ImageHeight != 2 || secondChip.ImageWidth != 5 || secondChip.ImageHeight != 4 {
		testingT.Fatalf("dimensions not decoded: %#v / %#v", firstChip, secondChip)
	}
	encoded, marshalErr := json.Marshal(page.Items[1])
	if marshalErr != nil {
		testingT.Fatal(marshalErr)
	}
	if strings.Contains(string(encoded), firstImage) || strings.Contains(string(encoded), "data") && strings.Contains(string(encoded), "base64") {
		testingT.Fatalf("polling JSON leaks raw image payload: %s", encoded)
	}
}

func TestAppendTranscriptItemsKeepsDistinctImagesWithSameUUID(testingT *testing.T) {
	page := feedPage{Items: []feedItem{}, Pending: []feedItem{}}
	merged := appendTranscriptItems(page, []feedItem{
		{ID: "transcript-1", Kind: "image", ImageID: "aaa111", ImageMediaType: "image/png", At: 1000, sourceUUID: "shared-uuid"},
		{ID: "transcript-2", Kind: "image", ImageID: "bbb222", ImageMediaType: "image/png", At: 1000, sourceUUID: "shared-uuid"},
	})
	if len(merged.Items) != 2 {
		testingT.Fatalf("distinct images from one frame were deduplicated: %#v", merged.Items)
	}
	mergedAgain := appendTranscriptItems(feedPage{Items: merged.Items, Pending: []feedItem{}}, []feedItem{
		{ID: "transcript-1", Kind: "image", ImageID: "aaa111", ImageMediaType: "image/png", At: 1000, sourceUUID: "shared-uuid"},
	})
	if len(mergedAgain.Items) != 2 {
		testingT.Fatalf("the same image from tee and transcript was duplicated: %#v", mergedAgain.Items)
	}
}

func TestHandleImageServesOnlyRegisteredBytes(testingT *testing.T) {
	resetImageRegistry()
	pngBase64 := fixturePNGBase64(testingT, 2, 2)
	pngBytes, decodeErr := base64.StdEncoding.DecodeString(pngBase64)
	if decodeErr != nil {
		testingT.Fatal(decodeErr)
	}
	imageID, _, _, registerErr := registerImage(32120, pngBytes, "image/png")
	if registerErr != nil {
		testingT.Fatal(registerErr)
	}

	served := httptest.NewRecorder()
	handleImage(served, httptest.NewRequest(http.MethodGet, "/api/image?pid=32120&id="+imageID, nil))
	if served.Code != http.StatusOK {
		testingT.Fatalf("expected 200, got %d", served.Code)
	}
	if served.Header().Get("Content-Type") != "image/png" {
		testingT.Fatalf("unexpected content type: %s", served.Header().Get("Content-Type"))
	}
	if served.Header().Get("X-Content-Type-Options") != "nosniff" {
		testingT.Fatalf("missing nosniff header: %#v", served.Header())
	}
	servedBytes, readErr := io.ReadAll(served.Result().Body)
	if readErr != nil || !bytes.Equal(servedBytes, pngBytes) {
		testingT.Fatalf("served bytes differ from registered")
	}

	missing := httptest.NewRecorder()
	handleImage(missing, httptest.NewRequest(http.MethodGet, "/api/image?pid=32120&id=0000000000000000", nil))
	if missing.Code != http.StatusNotFound {
		testingT.Fatalf("unknown id must be 404, got %d", missing.Code)
	}

	otherSession := httptest.NewRecorder()
	handleImage(otherSession, httptest.NewRequest(http.MethodGet, "/api/image?pid=999&id="+imageID, nil))
	if otherSession.Code != http.StatusNotFound {
		testingT.Fatalf("image of another session must be 404, got %d", otherSession.Code)
	}

	badID := httptest.NewRecorder()
	handleImage(badID, httptest.NewRequest(http.MethodGet, "/api/image?pid=32120&id=../../etc/passwd", nil))
	if badID.Code != http.StatusBadRequest {
		testingT.Fatalf("malformed id must be 400, got %d", badID.Code)
	}

	methodCheck := httptest.NewRecorder()
	handleImage(methodCheck, httptest.NewRequest(http.MethodPost, "/api/image?pid=32120&id="+imageID, nil))
	if methodCheck.Code != http.StatusMethodNotAllowed {
		testingT.Fatalf("POST must be rejected, got %d", methodCheck.Code)
	}
}

func TestImageRegistryEvictsOldestBeyondBudget(testingT *testing.T) {
	resetImageRegistry()
	previousBudget := maxRegistryImageBytes
	maxRegistryImageBytes = 4000
	defer func() { maxRegistryImageBytes = previousBudget }()

	pngBase64 := fixturePNGBase64(testingT, 2, 2)
	pngBytes, decodeErr := base64.StdEncoding.DecodeString(pngBase64)
	if decodeErr != nil {
		testingT.Fatal(decodeErr)
	}
	paddedImage := func(padByte byte) []byte {
		return append(pngBytes, bytes.Repeat([]byte{padByte}, 1400)...)
	}
	firstID, _, _, _ := registerImage(32120, paddedImage('a'), "image/png")
	secondID, _, _, _ := registerImage(32120, paddedImage('b'), "image/png")
	thirdID, _, _, _ := registerImage(32120, paddedImage('c'), "image/png")
	if _, found := lookupRegisteredImage(32120, firstID); found {
		testingT.Fatalf("oldest image should be evicted beyond the byte budget")
	}
	if _, found := lookupRegisteredImage(32120, secondID); !found {
		testingT.Fatalf("recent image was evicted too early")
	}
	if _, found := lookupRegisteredImage(32120, thirdID); !found {
		testingT.Fatalf("freshest image was evicted too early")
	}
}

func TestRegisterImageSniffsContentAndKeepsWebp(testingT *testing.T) {
	resetImageRegistry()
	if _, _, _, registerErr := registerImage(32120, []byte("plain text, not an image at all"), "image/png"); registerErr == nil {
		testingT.Fatalf("mime mismatch must be rejected")
	}
	webpBytes := append([]byte("RIFF\x10\x00\x00\x00WEBPVP8 "), bytes.Repeat([]byte{0}, 16)...)
	webpID, width, height, registerErr := registerImage(32120, webpBytes, "image/webp")
	if registerErr != nil {
		testingT.Fatalf("webp must keep working: %v", registerErr)
	}
	if webpID == "" {
		testingT.Fatalf("webp registration returned empty id")
	}
	if width != 0 || height != 0 {
		testingT.Fatalf("webp dimensions are not decoded by stdlib, expected zeros, got %dx%d", width, height)
	}
	found, ok := lookupRegisteredImage(32120, webpID)
	if !ok || found.mediaType != "image/webp" {
		testingT.Fatalf("webp was not served as image/webp: %#v", found)
	}
}

func TestWalkContentInvalidAndOversizedImageBecomesUnavailableChip(testingT *testing.T) {
	oversizedData := strings.Repeat("QUJD", 8*1024*1024)
	rawContent := json.RawMessage(`[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"!!! not base64 !!!"}},` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + oversizedData + `"}}]`)
	pieces := walkContent(rawContent)
	if len(pieces) != 2 {
		testingT.Fatalf("invalid images must stay as unavailable chips, got %#v", pieces)
	}
	for index, piece := range pieces {
		if piece.Kind != "image" || piece.ImageID != "" || len(piece.imageContent) != 0 {
			testingT.Fatalf("piece %d should be an unavailable image chip: %#v", index, piece)
		}
	}
}

func TestParseHistoryKeepsInvalidImageAsUnavailableChip(testingT *testing.T) {
	userFrame := `{"type":"user","uuid":"user-bad-image","message":{"role":"user","content":[` +
		`{"type":"text","text":"смотри"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"!!!"}}]}}`
	var logText strings.Builder
	logText.WriteString(teeLine(testingT, "in", 1000, userFrame+"\n"))
	page, parseErr := parseHistory(strings.NewReader(logText.String()))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(page.Items) != 2 || page.Items[1].Kind != "image" || page.Items[1].ImageID != "" {
		testingT.Fatalf("broken image must render as unavailable chip, got %#v", page.Items)
	}
}

func TestAppendTranscriptItemsImageDedupVariants(testingT *testing.T) {
	imageItem := func(uuid string, ordinal int) feedItem {
		return feedItem{Kind: "image", ImageID: "samecontent", ImageMediaType: "image/png", At: 1000, sourceUUID: uuid, imageOrdinal: ordinal}
	}
	// Одинаковые по байтам картинки из разных сообщений не склеиваются.
	page := appendTranscriptItems(feedPage{Items: []feedItem{}, Pending: []feedItem{}}, []feedItem{imageItem("message-one", 1), imageItem("message-two", 1)})
	if len(page.Items) != 2 {
		testingT.Fatalf("identical images from different messages collapsed: %#v", page.Items)
	}
	// Две одинаковые картинки внутри одного сообщения различаются позицией.
	page = appendTranscriptItems(feedPage{Items: []feedItem{}, Pending: []feedItem{}}, []feedItem{imageItem("message-one", 1), imageItem("message-one", 2)})
	if len(page.Items) != 2 {
		testingT.Fatalf("identical images inside one message collapsed: %#v", page.Items)
	}
	// Копия одного сообщения из tee и транскрипта склеивается.
	page = appendTranscriptItems(feedPage{Items: []feedItem{imageItem("message-one", 1)}, Pending: []feedItem{}}, []feedItem{imageItem("message-one", 1)})
	if len(page.Items) != 1 {
		testingT.Fatalf("tee/transcript copy of the same image duplicated: %#v", page.Items)
	}
}

func TestReadTranscriptMessagesLinksPlaceholderNamesAndHidesThem(testingT *testing.T) {
	firstImage := fixturePNGBase64(testingT, 3, 2)
	secondImage := fixturePNGBase64(testingT, 5, 4)
	transcriptLines := []string{
		`{"type":"user","uuid":"record-a","timestamp":"2026-10-19T07:43:09.175Z","message":{"role":"user","content":[` +
			`{"type":"text","text":"И еще хотелось бы картинки"},` +
			`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + firstImage + `"}},` +
			`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + secondImage + `"}}]}}`,
		`{"type":"user","uuid":"record-b","parentUuid":"record-a","timestamp":"2026-10-19T07:43:09.200Z","message":{"role":"user","content":[` +
			`{"type":"text","text":"[Image: source: C:\\Users\\test\\AppData\\Local\\Temp\\claude\\proj\\sid\\images\\45.png]"},` +
			`{"type":"text","text":"[Image: source: /temp/claude/proj/sid/images/46.png]"}]}}`,
		`{"type":"user","uuid":"record-c","timestamp":"2026-10-19T07:44:00.000Z","message":{"role":"user","content":[` +
			`{"type":"text","text":"обычный текст про картинки"}]}}`,
		`{"type":"user","uuid":"record-d","parentUuid":"missing-parent","timestamp":"2026-10-19T07:45:00.000Z","message":{"role":"user","content":[` +
			`{"type":"text","text":"[Image: source: C:\\images\\orphan.png]"}]}}`,
	}
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	writeErr := os.WriteFile(transcriptPath, []byte(strings.Join(transcriptLines, "\n")+"\n"), 0o600)
	if writeErr != nil {
		testingT.Fatal(writeErr)
	}
	items, readErr := readTranscriptMessages(transcriptPath)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	if len(items) != 5 {
		testingT.Fatalf("expected 5 items, got %#v", items)
	}
	if items[0].Kind != "message" || items[0].Text != "И еще хотелось бы картинки" {
		testingT.Fatalf("user text lost: %#v", items[0])
	}
	if items[1].Kind != "image" || items[1].ImageName != "45.png" || items[2].Kind != "image" || items[2].ImageName != "46.png" {
		testingT.Fatalf("placeholder basenames were not linked to chips: %#v / %#v", items[1], items[2])
	}
	if items[3].Kind != "message" || items[3].Text != "обычный текст про картинки" {
		testingT.Fatalf("arbitrary text must stay: %#v", items[3])
	}
	for _, item := range items[:3] {
		if strings.Contains(item.Text, "[Image: source:") {
			testingT.Fatalf("linked placeholder leaked into the feed: %#v", item)
		}
	}
	// Заглушка без родителя с изображениями — не трогаем, остается текстом.
	if items[4].Kind != "message" || !strings.Contains(items[4].Text, "orphan.png") {
		testingT.Fatalf("orphan placeholder must stay visible: %#v", items[4])
	}
}

func TestBuildMuxProtectsImageEndpoint(testingT *testing.T) {
	server := httptest.NewServer(buildMux())
	defer server.Close()
	response, requestErr := http.Get(server.URL + "/api/image?pid=32120&id=0000000000000000")
	if requestErr != nil {
		testingT.Fatal(requestErr)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		testingT.Fatalf("image endpoint without access key must be 403, got %d", response.StatusCode)
	}
}
