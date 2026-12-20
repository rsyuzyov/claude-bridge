package main

import (
	"bytes"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var markdownRenderer = goldmark.New(goldmark.WithExtensions(extension.GFM))
var markdownPolicy = bluemonday.UGCPolicy()

func renderMarkdownHTML(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	var rendered bytes.Buffer
	if convertErr := markdownRenderer.Convert([]byte(separateParagraphAfterList(text)), &rendered); convertErr != nil {
		return ""
	}
	return markdownPolicy.Sanitize(rendered.String())
}

func separateParagraphAfterList(text string) string {
	lines := strings.Split(text, "\n")
	separated := make([]string, 0, len(lines)+1)
	insideList := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			insideList = false
			separated = append(separated, line)
			continue
		}
		if isMarkdownListItem(line) {
			insideList = true
			separated = append(separated, line)
			continue
		}
		if insideList && !isIndentedMarkdownLine(line) {
			separated = append(separated, "")
			insideList = false
		}
		separated = append(separated, line)
	}
	return strings.Join(separated, "\n")
}

func isMarkdownListItem(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
		return true
	}
	markerEnd := 0
	for markerEnd < len(trimmed) && trimmed[markerEnd] >= '0' && trimmed[markerEnd] <= '9' {
		markerEnd++
	}
	if markerEnd == 0 || markerEnd >= len(trimmed) {
		return false
	}
	return (trimmed[markerEnd] == '.' || trimmed[markerEnd] == ')') && markerEnd+1 < len(trimmed) && trimmed[markerEnd+1] == ' '
}

func isIndentedMarkdownLine(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}
