package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestImageReferenceWithDisplayMetadata(testingT *testing.T) {
	var items []feedItem
	sequence := 0
	imageIndexes := map[string][]int{}
	source := json.RawMessage(`[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + fixturePNGBase64(testingT, 6, 4) + `"}}]`)
	appendWalked(&items, map[string]int{}, imageIndexes, &sequence, "test-", "user", 1, source, "parent", "")
	metadata := json.RawMessage(`[{"type":"text","text":"[Image: source: C:\\Users\\test\\images\\45.png, original 2388x615, displayed at 2000x515. Multiply coordinates by 1.19 to map to original image.]"}]`)
	appendWalked(&items, map[string]int{}, imageIndexes, &sequence, "test-", "user", 1, metadata, "child", "parent")
	if len(items) != 1 || items[0].ImageName != "45.png" {
		testingT.Fatalf("unexpected image metadata: %#v", items)
	}
}

func TestImageMergePreservesTranscriptName(testingT *testing.T) {
	original := feedItem{Kind: "image", ImageID: "image-id", sourceUUID: "message-id", imageOrdinal: 1}
	named := original
	named.ImageName = "45.png"
	page := appendTranscriptItems(feedPage{Items: []feedItem{original}}, []feedItem{named})
	if len(page.Items) != 1 || page.Items[0].ImageName != "45.png" {
		testingT.Fatal("transcript image name lost during merge")
	}
}

func TestImageRejectsExcessiveDimensions(testingT *testing.T) {
	imageBytes, decodeErr := base64.StdEncoding.DecodeString(fixturePNGBase64(testingT, 16385, 1))
	if decodeErr != nil {
		testingT.Fatal(decodeErr)
	}
	if _, _, _, registerErr := registerImage(32120, imageBytes, "image/png"); registerErr == nil {
		testingT.Fatal("oversized dimensions accepted")
	}
}

func TestMetaImageReferenceWithoutParentBecomesUnavailable(testingT *testing.T) {
	transcriptPath := filepath.Join(testingT.TempDir(), "session.jsonl")
	record := `{"type":"user","uuid":"reference","parentUuid":"compacted-parent","isMeta":true,"message":{"role":"user","content":[{"type":"text","text":"[Image: source: C:\\images\\44.png, original 2838x1157, displayed at 2000x815. Multiply coordinates by 1.42 to map to original image.]"}]}}`
	if writeErr := os.WriteFile(transcriptPath, []byte(record+"\n"), 0600); writeErr != nil {
		testingT.Fatal(writeErr)
	}
	items, readErr := readTranscriptMessages(transcriptPath)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	if len(items) != 1 || items[0].Kind != "image" || items[0].ImageName != "44.png" || items[0].ImageID != "" || items[0].Text != "" {
		testingT.Fatal("orphan system metadata must become an unavailable image")
	}
}

func TestImageMalformedSourceRemainsVisible(testingT *testing.T) {
	pieces := walkContent(json.RawMessage(`[{"type":"image","source":42}]`))
	if len(pieces) != 1 || pieces[0].Kind != "image" || pieces[0].ImageID != "" {
		testingT.Fatal("malformed image disappeared")
	}
}
