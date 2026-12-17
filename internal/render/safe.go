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
	return strings.TrimSpace(Quiet(unescape(markdown))), nil
}

var escapes = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\t`, "\t", `\"`, `"`)

// unescape repairs a text that a worker escaped twice, so that it has \n instead
// of line breaks. In a text with real line breaks, code can mean it.
func unescape(markdown string) string {
	if !strings.Contains(code.ReplaceAllString(markdown, ""), `\n`) {
		return markdown
	}
	if !strings.Contains(markdown, "\n") {
		return escapes.Replace(markdown)
	}
	return outsideCode(markdown, escapes.Replace)
}

// outsideCode changes a text except for its code.
func outsideCode(markdown string, change func(string) string) string {
	var b strings.Builder
	end := 0
	for _, span := range code.FindAllStringIndex(markdown, -1) {
		b.WriteString(change(markdown[end:span[0]]))
		b.WriteString(markdown[span[0]:span[1]])
		end = span[1]
	}
	b.WriteString(change(markdown[end:]))
	return b.String()
}

// Quote shows the start of what a person wrote, without any effect.
func Quote(text string) string {
	first, rest, _ := strings.Cut(strings.TrimSpace(text), "\n")
	runes := []rune(strings.TrimSpace(first))
	more := strings.TrimSpace(rest) != ""
	if len(runes) > longestQuote {
		runes, more = runes[:longestQuote], true
	}
	quote := "> " + Quiet(string(runes))
	if more {
		quote += " ..."
	}
	return quote
}

const longestQuote = 200

// Quiet takes the effect from commands, mentions, references to other projects and
// hidden comments. Doing it twice changes nothing.
func Quiet(markdown string) string {
	markdown = strings.ReplaceAll(markdown, "<!--", "&lt;!--")
	// A comment with this command starts tests, also if it's in a code block.
	markdown = strings.ReplaceAll(markdown, "/test-examples", "/\u200btest-examples")
	return outsideCode(markdown, unlink)
}

// unlink keeps GitHub from making a mention or a cross-reference. Links through
// redirect.github.com lead to the same page.
func unlink(text string) string {
	text = mention.ReplaceAllString(text, "$1@\u200b$2")
	text = address.ReplaceAllString(text, "https://redirect.github.com/$1")
	return short.ReplaceAllString(text, "$1[$2 $3](https://redirect.github.com/$2/issues/$3)")
}
