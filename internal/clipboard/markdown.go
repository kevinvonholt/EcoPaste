package clipboard

import "github.com/ayangweb/EcoPaste/internal/database"

// ItemMarkdown returns the Markdown document for a complete text record, or ""
// when the record holds no text. RTF records export their plain-text fallback.
func ItemMarkdown(item *database.Item) string {
	if item == nil || item.Kind != database.KindText {
		return ""
	}
	if item.SubKind == nil || (*item.SubKind != database.SubHTML && *item.SubKind != database.SubRTF) {
		return item.Content
	}
	plain := ""
	if item.SearchText != nil {
		plain = *item.SearchText
	}
	if *item.SubKind == database.SubHTML {
		return markdownDocument(item.Content, plain)
	}
	return plain
}

// PayloadMarkdown returns the Markdown document for one pasteboard snapshot,
// or "" when the snapshot holds no text.
func PayloadMarkdown(payload Payload) string {
	return markdownDocument(payload.HTML, payload.Text)
}

func markdownDocument(source, plain string) string {
	if converted := htmlToMarkdown(source, plain); converted != "" {
		return converted
	}
	return plain
}
