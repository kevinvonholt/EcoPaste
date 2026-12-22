package clipboard

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
)

func TestHTMLToMarkdown(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"headings and paragraphs", `<h1>Title</h1><p>First</p><h3>Part <em>two</em></h3><p>Second</p>`,
			"# Title\n\nFirst\n\n### Part *two*\n\nSecond"},
		{"link", `<p>See <a href="https://example.com/a_b?x=1&amp;y=(2)">the docs</a>.</p>`,
			"See [the docs](<https://example.com/a_b?x=1&y=(2)>)."},
		{"mail link", `<a href="mailto:a@example.com">Mail</a>`, "[Mail](<mailto:a@example.com>)"},
		{"unsafe link keeps its text", `<p><b>x</b> <a href="javascript:alert(1)">run</a> <a href="#top">top</a></p>`,
			"**x** run top"},
		{"link around blocks", `<a href="https://example.com"><h3>Card</h3><p>Body</p></a>`,
			"### Card\n\nBody\n\n<https://example.com>"},
		{"nested lists", `<ul><li>One<ol><li>First</li><li>Second</li></ol></li><li>Two</li></ul>`,
			"- One\n  1. First\n  2. Second\n- Two"},
		{"list nested beside its item", `<ul><li>One</li><ul><li>Child</li></ul><li>Two</li></ul>`,
			"- One\n  - Child\n- Two"},
		{"ordered list start", `<ol start="9"><li>Nine</li><li><p>Ten</p><p>More</p></li></ol>`,
			"9. Nine\n10. Ten\n\n    More"},
		{"code block in list", `<ul><li>Run:<pre><code class="language-sh">a

  b
</code></pre></li></ul>`,
			"- Run:\n\n  ```sh\n  a\n\n    b\n  ```"},
		{"code block keeps literal text", "<pre><code class=\"language-go\">if a &lt; b {\n\treturn \"*x*\"\n}\n</code></pre>",
			"```go\nif a < b {\n\treturn \"*x*\"\n}\n```"},
		{"code block fence outgrows content", "<pre><code>```\nx\n```</code></pre>", "````\n```\nx\n```\n````"},
		{"highlighted lines as elements", `<pre class="code"><div>a</div><div>&nbsp;&nbsp;b<br></div><div>c</div></pre>`,
			"```\na\n  b\nc\n```"},
		{"multiline code without pre", `<code style="white-space: pre-wrap">a
b</code>`, "```\na\nb\n```"},
		{"inline code", "<p>Use <code>a_b*c</code> or <code>x`y</code>\n<code>wrapped\n  text</code></p>",
			"Use `a_b*c` or `` x`y `` `wrapped text`"},
		{"emphasis whitespace moves outside", `<p>a<b> bold </b>b <i>c</i><s>d</s></p>`, "a **bold** b *c*~~d~~"},
		{"normal weight wrapper", `<b style="font-weight:normal;" id="docs-internal-guid"><p>One</p><p><i>Two</i></p></b>`,
			"One\n\n*Two*"},
		{"word bold keeps weight", `<p><b style='mso-bidi-font-weight:normal'>Bold</b></p>`, "**Bold**"},
		{"quote", `<blockquote><p>One</p><p>Two</p></blockquote>`, "> One\n>\n> Two"},
		{"line breaks", `<p><b>One</b><br>
 Two<br><br>Three</p>`, "**One**  \nTwo\n\nThree"},
		{"rule", `<p>a</p><hr><p>b</p>`, "a\n\n---\n\nb"},
		{"literal characters", `<p><b>x</b> 2*3 [a] snake_case _y_ &lt;tag&gt; &amp;amp; R&amp;D C:\dir</p>`,
			`**x** 2\*3 \[a\] snake_case \_y\_ \<tag\> \&amp; R&D C:\\dir`},
		{"literal block starts", `<h2>1. Kept</h2><p>1. one</p><p># two</p><p>- three<br>+ four</p>`,
			"## 1. Kept\n\n1\\. one\n\n\\# two\n\n\\- three  \n\\+ four"},
		{"hidden content", `<style>p{}</style><script>x()</script><p><b>Shown</b><!-- no --></p>`, "**Shown**"},
		{"table fragment without its table", `<tr><td><b>A</b></td><td></td><td><p>B</p></td></tr><tr><td>C</td><td><h4>D</h4></td></tr>`,
			"**A**\t\tB\n\nC\n\n#### D"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := htmlToMarkdown(test.source, ""); got != test.want+"\n" {
				t.Fatalf("markdown =\n%q\nwant\n%q", got, test.want+"\n")
			}
		})
	}
}

func TestHTMLToMarkdownIgnoresEmptyMarkup(t *testing.T) {
	for _, source := range []string{"", " \r\n", "<p> </p><ul><li></li></ul><pre>\n</pre><b> </b>", strings.Repeat("<div>", 600) + "deep"} {
		if got := htmlToMarkdown(source, ""); got != "" {
			t.Errorf("markdown = %q, want none", got)
		}
	}
}

func TestPayloadMarkdownPrefersPlainSource(t *testing.T) {
	const document = "# Title\r\n\r\n**bold** and [docs](https://example.com)\r\n\r\n| a | b |\r\n| - | - |\r\n\r\n```go\r\nx := 1\r\n```\r\n"
	tests := []struct {
		name   string
		source string
	}{
		{"no html", ""},
		{"styled editor lines", `<div style="white-space: pre;"><div><span style="color:#000"># Title</span></div><br><div>**bold**</div></div>`},
		{"unmarked pre", "<pre style=\"white-space: pre-wrap;\"># Title\n\n**bold**</pre>"},
		{"rendered copy of the same markdown", `<h1>Title</h1><p><strong>bold</strong> and <a href="https://example.com">docs</a></p><pre><code class="language-go">x := 1
</code></pre>`},
		{"layout table", `<tr><td>a</td><td>b</td></tr>`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := PayloadMarkdown(Payload{Text: document, HTML: test.source}); got != document {
				t.Fatalf("markdown = %q, want the plain text byte for byte", got)
			}
		})
	}
}

func TestPayloadMarkdownConvertsRenderedPage(t *testing.T) {
	got := PayloadMarkdown(Payload{
		Text: "Install\r\nRun this:\r\n# comment\r\nmake",
		HTML: "<h2>Install</h2><p>Run this:</p><pre><code># comment\nmake</code></pre>",
	})
	if want := "## Install\n\nRun this:\n\n```\n# comment\nmake\n```\n"; got != want {
		t.Fatalf("markdown = %q, want %q", got, want)
	}
	if got := PayloadMarkdown(Payload{RTF: `{\rtf1 only}`, PNG: []byte{1}, Files: []string{"a"}}); got != "" {
		t.Fatalf("snapshot without text = %q, want none", got)
	}
}

func TestItemMarkdownUsesFullRecord(t *testing.T) {
	html, rtf, url := database.SubHTML, database.SubRTF, database.SubURL
	summary, plain := "short", "full *text*"
	tests := []struct {
		name string
		item *database.Item
		want string
	}{
		{"plain", &database.Item{Kind: database.KindText, Content: "  full\r\n", Summary: &summary}, "  full\r\n"},
		{"link", &database.Item{Kind: database.KindText, SubKind: &url, Content: "https://example.com"}, "https://example.com"},
		{"html", &database.Item{Kind: database.KindText, SubKind: &html, Content: "<ul><li>a</li></ul>", SearchText: &plain, Summary: &summary}, "- a\n"},
		{"html without formatting", &database.Item{Kind: database.KindText, SubKind: &html, Content: "<p>x</p>", SearchText: &plain}, plain},
		{"rtf", &database.Item{Kind: database.KindText, SubKind: &rtf, Content: `{\rtf1 raw}`, SearchText: &plain}, plain},
		{"rtf without text", &database.Item{Kind: database.KindText, SubKind: &rtf, Content: `{\rtf1 raw}`}, ""},
		{"image", &database.Item{Kind: database.KindImage, Content: "a.png"}, ""},
		{"missing", nil, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ItemMarkdown(test.item); got != test.want {
				t.Fatalf("markdown = %q, want %q", got, test.want)
			}
		})
	}
}
