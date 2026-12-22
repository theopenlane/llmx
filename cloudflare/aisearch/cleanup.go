package aisearch

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/theopenlane/llmx"
)

var (
	// anchorLink matches an empty link to a heading, e.g. the [​](#section) permalinks static site generators render
	anchorLink = regexp.MustCompile(`\[\x{200b}?\]\(#[^)]*\)`)
	// relativeLink matches a markdown link to a site-relative path, leaving protocol-relative //host links alone
	relativeLink = regexp.MustCompile(`\]\((/[^/)\s][^)\s]*)\)`)
	// cdnLink matches a line that is only a link to a Cloudflare-injected /cdn-cgi/ path
	cdnLink = regexp.MustCompile(`^\[[^\]]*\]\([^)\s]*/cdn-cgi/[^)\s]*\)$`)
	// schemaBlock matches a fenced block of schema.org JSON-LD
	schemaBlock = regexp.MustCompile("(?s)```json\\s*\\{\"@context\":\"https://schema\\.org\".*?```")
	// blankLines matches three or more line breaks
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// Cleanup tidies passages from a website instance, on top of always stripping frontmatter, JSON-LD, Cloudflare link lines and heading permalinks
type Cleanup struct {
	// TitleSuffix is trimmed from every source name, such as the site name appended to each page title
	TitleSuffix string
	// MaxRunes caps each passage's text, 0 keeps it whole
	MaxRunes int
}

// WithCleanup tidies every passage as a crawled web page, dropping those left empty
func WithCleanup(cleanup Cleanup) Option {
	return func(c *Client) {
		c.cleanup = &cleanup
	}
}

// apply cleans one passage, reporting false when it should be dropped
func (c Cleanup) apply(p llmx.Passage) (llmx.Passage, bool) {
	p.SourceName = strings.TrimSuffix(p.SourceName, c.TitleSuffix)
	p.Text = c.cleanText(p.Text, siteOrigin(p.SourceURI))

	return p, p.Text != ""
}

// cleanText strips frontmatter, JSON-LD, permalinks and Cloudflare link lines, makes links absolute, and caps the length
func (c Cleanup) cleanText(text, origin string) string {
	text = stripFrontmatter(text)
	text = schemaBlock.ReplaceAllString(text, "")
	text = anchorLink.ReplaceAllString(text, "")

	if origin != "" {
		text = relativeLink.ReplaceAllString(text, "]("+origin+"$1)")
	}

	var lines []string

	for line := range strings.SplitSeq(text, "\n") {
		if cdnLink.MatchString(strings.TrimSpace(line)) {
			continue
		}

		lines = append(lines, line)
	}

	text = strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))

	if c.MaxRunes > 0 {
		text = llmx.Truncate(text, c.MaxRunes)
	}

	return text
}

// stripFrontmatter removes a leading YAML frontmatter block
func stripFrontmatter(text string) string {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return text
	}

	if _, after, found := strings.Cut(rest, "\n---\n"); found {
		return after
	}

	return text
}

// siteOrigin is the scheme and host of a page URL, empty when it isn't absolute
func siteOrigin(page string) string {
	u, err := url.Parse(page)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}

	return u.Scheme + "://" + u.Host
}
