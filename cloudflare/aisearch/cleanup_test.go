package aisearch

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

const samplePage = "---\ntitle: Control Mapping | Openlane\n---\n\n" +
	"[](https://docs.example/cdn-cgi/content?id=abc) \n\n" +
	"[Skip to main content](#__docusaurus_skipToContent_fallback)\n\n" +
	"On this page\n\n" +
	"Control mapping links a control to its [evidence](/docs/platform/glossary).\n\n" +
	"## How to Map Controls[\u200b](#how-to-map-controls \"Direct link\")\n\n" +
	"1. Go to the Controls page.\n\n" +
	"```json\n{\"@context\":\"https://schema.org\",\"@type\":\"Organization\"}\n```"

var testCleanup = Cleanup{
	SkipPaths:        []string{"/docs/tags/"},
	TitleSuffix:      " | Openlane",
	DropLinePrefixes: []string{"On this page", "[Skip to main content]"},
}

func TestCleanText(t *testing.T) {
	t.Parallel()

	got := testCleanup.cleanText(samplePage, "https://docs.example")

	assert.Check(t, is.Equal(got, "Control mapping links a control to its [evidence](https://docs.example/docs/platform/glossary).\n\n"+
		"## How to Map Controls\n\n1. Go to the Controls page."))
}

func TestCleanTextMaxRunes(t *testing.T) {
	t.Parallel()

	got := Cleanup{MaxRunes: 15}.cleanText("first line\nsecond line", "")

	assert.Check(t, is.Equal(got, "first line\n…"))
}

func TestCleanupApply(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		passage       llmx.Passage
		expectedTitle string
		expectedKeep  bool
	}{
		{name: "keeps a content page", passage: llmx.Passage{SourceURI: "https://docs.example/docs/controls/mapping", SourceName: "Control &amp; Mapping | Openlane", Text: "Map controls."}, expectedTitle: "Control & Mapping", expectedKeep: true},
		{name: "drops a skipped path", passage: llmx.Passage{SourceURI: "https://docs.example/docs/tags/mapping", SourceName: "Tagged | Openlane", Text: "tag page"}},
		{name: "drops a page left empty", passage: llmx.Passage{SourceURI: "https://docs.example/docs/empty", SourceName: "Empty | Openlane", Text: "On this page\n"}, expectedTitle: "Empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, keep := testCleanup.apply(tt.passage)
			assert.Check(t, is.Equal(keep, tt.expectedKeep))

			if keep {
				assert.Check(t, is.Equal(got.SourceName, tt.expectedTitle))
			}
		})
	}
}
