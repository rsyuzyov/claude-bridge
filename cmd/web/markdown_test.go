package main

import (
	"strings"
	"testing"
)

func TestRenderMarkdownHTMLSupportsGFMAndSanitizesHTML(testingT *testing.T) {
	rendered := renderMarkdownHTML("**Важно**\n\n| Команда | Статус |\n| --- | --- |\n| go test | PASS |\n\n<script>alert(1)</script>\n\n[ссылка](javascript:alert(1))")
	for _, expected := range []string{"<strong>Важно</strong>", "<table>", "<td>go test</td>"} {
		if !strings.Contains(rendered, expected) {
			testingT.Fatalf("markdown was not rendered, missing %q in %s", expected, rendered)
		}
	}
	for _, forbidden := range []string{"<script", "javascript:"} {
		if strings.Contains(strings.ToLower(rendered), forbidden) {
			testingT.Fatalf("unsafe markup survived sanitization: %s", rendered)
		}
	}
}

func TestParagraphAfterListIsNotSwallowed(testingT *testing.T) {
	rendered := renderMarkdownHTML("Еще одно пожелание:\n- настройка режима диалога\nЧто берем следующее?")
	listEnd := strings.Index(rendered, "</ul>")
	questionAt := strings.Index(rendered, "Что берем следующее?")
	if listEnd < 0 || questionAt < 0 || questionAt < listEnd {
		testingT.Fatalf("question must follow the list, got %s", rendered)
	}
	if strings.Contains(rendered[strings.Index(rendered, "<li>"):listEnd], "Что берем следующее?") {
		testingT.Fatalf("question was swallowed by the list item: %s", rendered)
	}
}
