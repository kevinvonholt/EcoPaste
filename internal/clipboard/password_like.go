package clipboard

import (
	"regexp"
	"strings"
)

const (
	passwordMinLength = 8
	passwordMaxLength = 128

	// Generated passwords switch between capitals, lowercase, digits and
	// symbols almost every character, while names and code keep words and
	// numbers together. Text averaging at least 11/4 characters per run is
	// treated as ordinary.
	ordinaryRunLength = 11
	ordinaryRunCount  = 4

	// Separators join the parts of file names, versions and paths, so they
	// neither count as characters nor end a run.
	passwordSeparators = "-_./\\:"
	// Symbols that people add to a password but that rarely sit inside a
	// single name, link or version.
	passwordSymbols = "!$^*"
)

// Links are often copied without their scheme, such as "youtu.be/ID".
var bareLinkPattern = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+/`)

type characterRun uint8

const (
	runNone characterRun = iota
	runLower
	runUpper
	runDigit
	runSymbol
)

// LooksLikePassword guesses whether text is a single password. Nothing marks
// such a copy, so this can only judge its shape: it misses passphrases and
// plain words, and also matches random IDs and keys. It backs an opt-in rule
// and must not be used as a default filter.
func LooksLikePassword(text string) bool {
	value := strings.TrimSpace(text)
	if len(value) < passwordMinLength || len(value) > passwordMaxLength {
		return false
	}
	var seen [runSymbol + 1]bool
	previous, runs, length, capitals := runNone, 0, 0, 0
	for i := range len(value) {
		c := value[i]
		if c <= ' ' || c > '~' {
			return false
		}
		if strings.IndexByte(passwordSeparators, c) >= 0 {
			continue
		}
		current := characterRunOf(c)
		seen[current] = true
		length++
		switch {
		case previous == runUpper && current == runLower:
			// The last capital starts this word; earlier ones are their own run.
			if capitals > 1 {
				runs++
			}
		case current != previous || current == runSymbol:
			runs++
		}
		if current == runUpper {
			capitals++
		} else {
			capitals = 0
		}
		previous = current
	}
	if !seen[runLower] || !seen[runUpper] || !seen[runDigit] {
		return false
	}
	if !strings.ContainsAny(value[1:], passwordSymbols) && length*ordinaryRunCount >= runs*ordinaryRunLength {
		return false
	}
	if bareLinkPattern.MatchString(value) {
		return false
	}
	_, recognized := DetectTextSubKind(value)
	return !recognized
}

func characterRunOf(c byte) characterRun {
	switch {
	case 'a' <= c && c <= 'z':
		return runLower
	case 'A' <= c && c <= 'Z':
		return runUpper
	case '0' <= c && c <= '9':
		return runDigit
	default:
		return runSymbol
	}
}
