package clipboard

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

var (
	markdownCodeLanguage = regexp.MustCompile(`(?:^|\s)lang(?:uage)?-([\w+#.-]+)`)
	markdownEntity       = regexp.MustCompile(`^&(?:#\w+|\w+);`)
	markdownBacktickRuns = regexp.MustCompile("`+")
)

// codeText returns preformatted text, restoring the line breaks highlighters
// express as elements and the ordinary spaces they publish as non-breaking.
// lines reports whether elements, rather than source wrapping, break the text.
func codeText(node *html.Node) (text string, lines bool) {
	var out strings.Builder
	breakLine := func() {
		if text := out.String(); text != "" && !strings.HasSuffix(text, "\n") {
			out.WriteByte('\n')
		}
	}
	var visit func(*html.Node)
	visit = func(parent *html.Node) {
		for child := parent.FirstChild; child != nil; child = child.NextSibling {
			switch {
			case child.Type == html.TextNode:
				out.WriteString(strings.ReplaceAll(child.Data, "\u00a0", " "))
			case child.Type != html.ElementNode || markdownSkippedTags[child.Data]:
			case child.Data == "br":
				lines = true
				out.WriteByte('\n')
			case markdownBlockTags[child.Data] || child.Data == "li" || child.Data == "pre":
				lines = true
				breakLine()
				visit(child)
				breakLine()
			default:
				visit(child)
			}
		}
	}
	visit(node)
	return out.String(), lines
}

// marksCode reports whether node or a descendant says it is a code sample.
func marksCode(node *html.Node) bool {
	if node.Type == html.ElementNode && (node.Data == "code" || nodeAttribute(node, "class") != "") {
		return true
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if marksCode(child) {
			return true
		}
	}
	return false
}

func codeLanguage(node *html.Node) string {
	if match := markdownCodeLanguage.FindStringSubmatch(nodeAttribute(node, "class")); match != nil {
		return match[1]
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "code" {
			return codeLanguage(child)
		}
	}
	return ""
}

// codeFence returns a run of backticks longer than any inside text.
func codeFence(text string, minimum int) string {
	length := minimum
	for _, run := range markdownBacktickRuns.FindAllString(text, -1) {
		length = max(length, len(run)+1)
	}
	return strings.Repeat("`", length)
}

func nodeAttribute(node *html.Node, key string) string {
	for _, attribute := range node.Attr {
		if attribute.Namespace == "" && attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

// nodeStyle returns the last inline value of a CSS property in lower case.
func nodeStyle(node *html.Node, property string) string {
	result := ""
	for _, declaration := range strings.Split(nodeAttribute(node, "style"), ";") {
		name, value, _ := strings.Cut(declaration, ":")
		if strings.EqualFold(strings.TrimSpace(name), property) {
			result = strings.ToLower(strings.TrimSpace(value))
		}
	}
	return result
}

// collapseSpace folds HTML whitespace runs into one space. Non-breaking spaces
// are content and stay.
func collapseSpace(value string) string {
	var out strings.Builder
	out.Grow(len(value))
	space := false
	for index := 0; index < len(value); index++ {
		switch character := value[index]; character {
		case ' ', '\t', '\r', '\n', '\f':
			if !space {
				out.WriteByte(' ')
			}
			space = true
		default:
			out.WriteByte(character)
			space = false
		}
	}
	return out.String()
}

// escapeMarkdown keeps literal characters from being read as inline Markdown.
// Underscores inside words are left alone because they never start emphasis.
func escapeMarkdown(text string) string {
	if !strings.ContainsAny(text, "\\`*_[]<>~&") {
		return text
	}
	var out strings.Builder
	out.Grow(len(text) + 8)
	previous := ' '
	for index, character := range text {
		switch character {
		case '\\', '`', '*', '[', ']', '<', '>', '~':
			out.WriteByte('\\')
		case '_':
			next, _ := utf8.DecodeRuneInString(text[index+1:])
			if !isWordRune(previous) || !isWordRune(next) {
				out.WriteByte('\\')
			}
		case '&':
			if markdownEntity.MatchString(text[index:]) {
				out.WriteByte('\\')
			}
		}
		out.WriteRune(character)
		previous = character
	}
	return out.String()
}

func isWordRune(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character)
}
