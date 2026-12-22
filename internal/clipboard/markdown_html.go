package clipboard

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// markdownSourceChecks bounds how many constructs are looked up in the plain
// text, keeping large documents linear.
const markdownSourceChecks = 32

var (
	markdownLinkTarget   = regexp.MustCompile(`(?i)^(?:https?://|mailto:)[^\s<>\\]+$`)
	markdownOrderedStart = regexp.MustCompile(`(?m)^(\d{1,9})([.)])([ \t]|$)`)
	markdownBlockStart   = regexp.MustCompile(`(?m)^(#{1,6}|[-+=]+)([ \t]|$)`)

	// markdownSkippedTags carry no exportable text.
	markdownSkippedTags = tagSet("audio canvas embed head iframe img input link math meta noscript object script style svg template textarea title video")
	markdownBlockTags   = tagSet("address article aside caption center dd details div dl dt fieldset figcaption figure footer form header hgroup main nav p section summary table tbody tfoot thead tr")
)

func tagSet(names string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(names) {
		set[name] = true
	}
	return set
}

// htmlToMarkdown converts clipboard HTML to Markdown. It returns "" when plain
// is the better document: the HTML only styles or lays out text, as code
// editors publish it, or plain already spells the same formatting in Markdown.
func htmlToMarkdown(source, plain string) string {
	if strings.TrimSpace(source) == "" {
		return ""
	}
	// A template context keeps table rows and list items whose parents were
	// left outside the copied fragment.
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{
		Type: html.ElementNode, Data: "template", DataAtom: atom.Template,
	})
	if err != nil {
		return ""
	}
	var writer markdownWriter
	if plain != "" {
		writer.plain = "\n" + strings.ReplaceAll(plain, "\r\n", "\n")
	}
	var body markdownBody
	for _, node := range nodes {
		writer.walk(&body, node)
	}
	if plain != "" && (!writer.structured || writer.plainIsMarkdown) {
		return ""
	}
	document := body.text("\n\n")
	if document == "" {
		return ""
	}
	return document + "\n"
}

// markdownBody collects finished blocks and the inline run being written.
type markdownBody struct {
	blocks []string
	line   strings.Builder
	// structural reports blocks other than plain paragraphs.
	structural bool
}

func (b *markdownBody) endsInSpace() bool {
	line := b.line.String()
	return line != "" && strings.ContainsRune(" \t\n", rune(line[len(line)-1]))
}

// write appends generated inline Markdown, collapsing whitespace at the seam.
func (b *markdownBody) write(inline string) {
	if b.endsInSpace() {
		inline = strings.TrimLeft(inline, " ")
	}
	b.line.WriteString(inline)
}

func (b *markdownBody) writeText(value string) {
	b.write(escapeMarkdown(collapseSpace(value)))
}

func (b *markdownBody) lineBreak() {
	if strings.HasSuffix(b.line.String(), "\n") {
		b.flush()
		return
	}
	b.line.WriteString("  \n")
}

func (b *markdownBody) flush() {
	line := strings.TrimSpace(b.line.String())
	b.line.Reset()
	if line == "" {
		return
	}
	line = markdownOrderedStart.ReplaceAllString(line, `$1\$2$3`)
	line = markdownBlockStart.ReplaceAllString(line, `\$1$2`)
	b.blocks = append(b.blocks, line)
}

func (b *markdownBody) add(blocks ...string) {
	b.flush()
	b.blocks = append(b.blocks, blocks...)
	b.structural = true
}

func (b *markdownBody) text(separator string) string {
	b.flush()
	return strings.Join(b.blocks, separator)
}

// singleLine returns the content on one line, for headings.
func (b *markdownBody) singleLine() string {
	if len(b.blocks) == 0 {
		return strings.Join(strings.Fields(b.line.String()), " ")
	}
	return strings.Join(strings.Fields(b.text(" ")), " ")
}

// itemText joins an item's blocks, keeping a nested list tight against the
// text it belongs to where Markdown still recognizes it as a list.
func (b *markdownBody) itemText() string {
	b.flush()
	var out strings.Builder
	for index, block := range b.blocks {
		if index > 0 {
			out.WriteByte('\n')
			if !strings.HasPrefix(block, "- ") && !strings.HasPrefix(block, "1. ") {
				out.WriteByte('\n')
			}
		}
		out.WriteString(block)
	}
	return out.String()
}

type markdownWriter struct {
	// plain starts with a line break so whole-line constructs can be matched.
	plain           string
	structured      bool
	plainIsMarkdown bool
	checks          int
}

// found records formatting worth converting and whether the plain text already
// writes it as Markdown, as chat and note apps do when copying.
func (w *markdownWriter) found(markdown string) {
	w.structured = true
	if w.plain == "" || w.plainIsMarkdown || w.checks >= markdownSourceChecks {
		return
	}
	w.checks++
	w.plainIsMarkdown = strings.Contains(w.plain, markdown)
}

func (w *markdownWriter) render(node *html.Node) *markdownBody {
	body := &markdownBody{}
	w.walkChildren(body, node)
	return body
}

func (w *markdownWriter) walkChildren(body *markdownBody, node *html.Node) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		w.walk(body, child)
	}
}

func (w *markdownWriter) walk(body *markdownBody, node *html.Node) {
	if node.Type == html.TextNode {
		body.writeText(node.Data)
		return
	}
	if node.Type != html.ElementNode || markdownSkippedTags[node.Data] {
		return
	}
	switch tag := node.Data; tag {
	case "br":
		body.lineBreak()
	case "hr":
		w.structured = true
		body.add("---")
	case "h1", "h2", "h3", "h4", "h5", "h6":
		if text := w.render(node).singleLine(); text != "" {
			heading := strings.Repeat("#", int(tag[1]-'0')) + " " + text
			w.found("\n" + heading)
			body.add(heading)
		}
	case "b", "strong":
		// Google Docs wraps whole documents in a normal-weight <b>.
		if weight := nodeStyle(node, "font-weight"); weight == "normal" || weight == "400" {
			w.walkChildren(body, node)
			return
		}
		w.wrap(body, w.render(node), "**", "**")
	case "i", "em":
		w.wrap(body, w.render(node), "*", "*")
	case "del", "s", "strike":
		w.wrap(body, w.render(node), "~~", "~~")
	case "a":
		w.link(body, node)
	case "code":
		w.code(body, node)
	case "pre":
		w.codeBlock(body, node)
	case "blockquote":
		if text := w.render(node).text("\n\n"); text != "" {
			w.structured = true
			body.add("> " + strings.ReplaceAll(strings.ReplaceAll(text, "\n", "\n> "), "\n> \n", "\n>\n"))
		}
	case "ul", "ol":
		w.list(body, node)
	case "li":
		if text := w.render(node).itemText(); text != "" {
			w.structured = true
			body.add(listItem("- ", text))
		}
	case "td", "th":
		w.cell(body, node)
	default:
		if !markdownBlockTags[tag] {
			w.walkChildren(body, node)
			return
		}
		body.flush()
		w.walkChildren(body, node)
		body.flush()
	}
}

// wrap surrounds inline content with markers, leaving its outer whitespace
// outside where Markdown requires it. Blocks cannot be nested in inline
// markup, so they are kept without it; the result says which one happened.
func (w *markdownWriter) wrap(body, inner *markdownBody, before, after string) bool {
	if len(inner.blocks) > 0 {
		inner.flush()
		body.add(inner.blocks...)
		return false
	}
	line := inner.line.String()
	text := strings.TrimSpace(line)
	if text == "" {
		body.write(line)
		return true
	}
	start := strings.Index(line, text)
	marked := before + text + after
	w.found(marked)
	body.write(line[:start])
	body.write(marked)
	body.line.WriteString(line[start+len(text):])
	return true
}

func (w *markdownWriter) link(body *markdownBody, node *html.Node) {
	target := strings.TrimSpace(nodeAttribute(node, "href"))
	if !markdownLinkTarget.MatchString(target) {
		w.walkChildren(body, node)
		return
	}
	inner := w.render(node)
	if len(inner.blocks) == 0 && strings.TrimSpace(inner.line.String()) == "" {
		body.write(inner.line.String())
		return
	}
	w.found("](" + target)
	if !w.wrap(body, inner, "[", "](<"+target+">)") {
		body.add("<" + target + ">")
	}
}

func (w *markdownWriter) code(body *markdownBody, node *html.Node) {
	text, lines := codeText(node)
	lines = lines || strings.HasPrefix(nodeStyle(node, "white-space"), "pre")
	if lines && strings.Contains(strings.Trim(text, "\n"), "\n") {
		w.codeBlock(body, node)
		return
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return
	}
	mark, pad := codeFence(text, 1), ""
	if strings.Contains(text, "`") {
		pad = " "
	}
	code := mark + pad + text + pad + mark
	w.found(code)
	body.write(code)
}

func (w *markdownWriter) codeBlock(body *markdownBody, node *html.Node) {
	text, _ := codeText(node)
	text = strings.Trim(text, "\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	mark := codeFence(text, 3)
	block := mark + codeLanguage(node) + "\n" + text + "\n" + mark
	// Editors and raw text pages publish whole documents as an unmarked <pre>;
	// on its own that is layout rather than a code sample.
	if marksCode(node) {
		w.found("\n" + block)
	}
	body.add(block)
}

func (w *markdownWriter) list(body *markdownBody, node *html.Node) {
	number := 1
	if start, err := strconv.Atoi(nodeAttribute(node, "start")); err == nil && start >= 0 {
		number = start
	}
	var items []string
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "li" {
			text := w.render(child).itemText()
			if text == "" {
				continue
			}
			marker := "- "
			if node.Data == "ol" {
				marker = fmt.Sprintf("%d. ", number)
				number++
			}
			items = append(items, listItem(marker, text))
			continue
		}
		// Some editors nest a list directly inside its parent list.
		var nested markdownBody
		w.walk(&nested, child)
		text := nested.text("\n\n")
		if text == "" {
			continue
		}
		if len(items) == 0 {
			items = append(items, text)
			continue
		}
		indent := "  "
		if node.Data == "ol" {
			indent = strings.Repeat(" ", len(fmt.Sprintf("%d. ", number-1)))
		}
		items[len(items)-1] += "\n" + indent + indentLines(text, indent)
	}
	if len(items) > 0 {
		w.structured = true
		body.add(strings.Join(items, "\n"))
	}
}

// cell separates simple table cells with tabs, as plain-text table copies do.
func (w *markdownWriter) cell(body *markdownBody, node *html.Node) {
	inner := w.render(node)
	if len(inner.blocks) == 0 {
		body.write(strings.TrimSpace(inner.line.String()))
		body.line.WriteByte('\t')
		return
	}
	inner.flush()
	if len(inner.blocks) == 1 && !inner.structural && !strings.Contains(inner.blocks[0], "\n") {
		body.write(inner.blocks[0])
		body.line.WriteByte('\t')
		return
	}
	body.add(inner.blocks...)
}

func listItem(marker, text string) string {
	return marker + indentLines(text, strings.Repeat(" ", len(marker)))
}

// indentLines indents every non-empty line after the first.
func indentLines(text, indent string) string {
	lines := strings.Split(text, "\n")
	for index := 1; index < len(lines); index++ {
		if lines[index] != "" {
			lines[index] = indent + lines[index]
		}
	}
	return strings.Join(lines, "\n")
}
