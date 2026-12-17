package render

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxText is the most that a worker can write in one place.
const MaxText = 12000

var (
	code    = regexp.MustCompile("(?s)```.*?```|`[^`\n]+`")
	mention = regexp.MustCompile(`(^|[^\w/])@(\w)`)
	address = regexp.MustCompile(`https?://(?:www\.)?github\.com/([\w.-]+/[\w.-]+/(?:issues|pull|discussions)/\d+)`)
	short   = regexp.MustCompile(`(^|[\s(\[])([\w.-]+/[\w.-]+)#(\d+)\b`)
)

// Safe prepares Markdown that a worker wrote for publishing. A worker reads text
// of strangers, so its answer can't notify people, show up in the issues of other
// projects, start a test or pass for a marker of the factory.
func Safe(markdown string) (string, error) {
	switch {
	case len(markdown) > MaxText:
		return "", fmt.Errorf("the text has %d characters, more than %d", len(markdown), MaxText)
	case strings.Contains(markdown, "<!--"):
		return "", errors.New("the text has a hidden comment")
	}
	// A comment with this command starts tests, also if it's in a code block.
	markdown = strings.ReplaceAll(markdown, "/test-examples", "/\u200btest-examples")
	var b strings.Builder
	end := 0
	for _, span := range code.FindAllStringIndex(markdown, -1) {
		b.WriteString(quiet(markdown[end:span[0]]))
		b.WriteString(markdown[span[0]:span[1]])
		end = span[1]
	}
	b.WriteString(quiet(markdown[end:]))
	return strings.TrimSpace(b.String()), nil
}

// quiet keeps GitHub from making a mention or a cross-reference. Links through
// redirect.github.com lead to the same page.
func quiet(text string) string {
	text = mention.ReplaceAllString(text, "$1@\u200b$2")
	text = address.ReplaceAllString(text, "https://redirect.github.com/$1")
	return short.ReplaceAllString(text, "$1[$2 $3](https://redirect.github.com/$2/issues/$3)")
}
