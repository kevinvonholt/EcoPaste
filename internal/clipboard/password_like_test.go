package clipboard

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestLooksLikePassword(t *testing.T) {
	for _, value := range []string{
		"xK9mQ2vL7pRt4w", "  xK9mQ2vL7pRt4w\r\n", "aB3$dE6&gH", "Tr0ub4dor&3xY", "P@ssw0rdX1",
		"Sample2024!", "a1B2-c3D4-e5F6", "xK9/mQ2+vL7=pR", strings.Repeat("aB3", 42),
	} {
		if !LooksLikePassword(value) {
			t.Errorf("%q was treated as ordinary text", value)
		}
	}
	for _, value := range []string{
		"", "aB3$dE6", strings.Repeat("aB3", 43),
		"ordinary words with Capitals and 123", "xK9mQ2v L7pRt4w", "xK9mQ2vL\n7pRt4wZz",
		"lowercase123456", "UPPERCASE123456", "NoDigitsInThisOne", "密码xK9mQ2vL7pRt4w",
		"iPhone15Pro", "iPhone17ProMax", "Int32Array", "HTML5Parser", "MacBookPro16", "GeForceRTX4090",
		"Windows11", "Fallout76", "#Fallout76", "Go1.27.5", "EcoPaste-v2.1.0", "React@18.2.0",
		"Screenshot_2026-12-23.png", "Report_Final-V2.pdf", `C:\Users\Sample\Report2.pdf`, "src/components/Button2.tsx",
		"git@github.com:Sample/Project2.git", "Hello%20World", "README.md#Section2",
		"https://example.com/xK9mQ2vL7pRt4w", "youtu.be/xK9mQ2vL7pR", "Sample.User2@Example.com", "#aB12cD34",
		"3f2504e0-4f89-11d3-9a0c-0305e82c3301",
	} {
		if LooksLikePassword(value) {
			t.Errorf("%q was treated as a password", value)
		}
	}
}

// The threshold is a tradeoff, so keep the share of generated passwords it
// misses from growing unnoticed.
func TestLooksLikePasswordCatchesGeneratedPasswords(t *testing.T) {
	const letters = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	random := rand.New(rand.NewPCG(1, 2))
	for _, test := range []struct {
		name     string
		alphabet string
		length   int
		most     float64
	}{
		{"letters and digits, 14", letters, 14, 0.08},
		{"letters and digits, 20", letters, 20, 0.05},
		{"with symbols, 14", letters + "!@#$%^&*", 14, 0.02},
	} {
		const samples = 20_000
		missed := 0
		for range samples {
			if !LooksLikePassword(generatedPassword(random, test.alphabet, test.length)) {
				missed++
			}
		}
		share := float64(missed) / samples
		t.Logf("%s: missed %.2f%%", test.name, 100*share)
		if share > test.most {
			t.Errorf("%s: missed %.2f%%, want at most %.0f%%", test.name, 100*share, 100*test.most)
		}
	}
}

// generatedPassword follows password managers, which guarantee one character
// of each kind.
func generatedPassword(random *rand.Rand, alphabet string, length int) string {
	for {
		value := make([]byte, length)
		for i := range value {
			value[i] = alphabet[random.IntN(len(alphabet))]
		}
		text := string(value)
		if strings.ContainsAny(text, "abcdefghijkmnopqrstuvwxyz") &&
			strings.ContainsAny(text, "ABCDEFGHJKLMNPQRSTUVWXYZ") && strings.ContainsAny(text, "23456789") {
			return text
		}
	}
}

func TestBuildItemSkipsPasswordsOnlyForChosenApps(t *testing.T) {
	const password = "xK9mQ2vL7pRt4w"
	chosen, other := SourceApp{ID: "browser.exe"}, SourceApp{ID: "editor.exe"}
	resources := t.TempDir()
	service := &Service{Images: storage.NewImageStore(resources), SourceApps: sourceapp.NewPolicy()}
	service.SourceApps.Apply(sourceapp.Permission{
		AppID: chosen.ID, Mode: sourceapp.ModeSkipPasswords | sourceapp.ModePastePlain, Origin: sourceapp.OriginUser,
	})
	service.SourceApps.Apply(sourceapp.Permission{AppID: other.ID, Mode: sourceapp.ModeSkipSensitive, Origin: sourceapp.OriginUser})
	cfg := settings.Default().Clipboard
	picture := ingestFixturePNG(t)
	for name, payload := range map[string]Payload{
		"plain": {Text: password},
		"html":  {Text: password, HTML: "<b>" + password + "</b>"},
		"rtf":   {Text: password, RTF: "{\\rtf1 " + password + "}"},
		"image": {Text: password, PNG: picture},
	} {
		if item, err := service.buildItem(payload, chosen, cfg); err != nil || item != nil {
			t.Errorf("%s: password from the chosen app was kept, err=%v", name, err)
		}
	}
	if entries, err := os.ReadDir(resources); err != nil || len(entries) != 0 {
		t.Fatalf("skipped passwords wrote image resources: entries=%d err=%v", len(entries), err)
	}
	for name, test := range map[string]struct {
		payload Payload
		source  SourceApp
	}{
		"password from another app":    {Payload{Text: password}, other},
		"password from an unknown app": {Payload{Text: password}, SourceApp{}},
		"ordinary text":                {Payload{Text: "ordinary text"}, chosen},
		"files with a random name":     {Payload{Text: password, Files: []string{t.TempDir()}}, chosen},
	} {
		if item, err := service.buildItem(test.payload, test.source, cfg); err != nil || item == nil {
			t.Errorf("%s was not kept, err=%v", name, err)
		}
	}
}
