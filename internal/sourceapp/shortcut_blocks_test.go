package sourceapp

import "testing"

func TestPolicyBlocksShortcutsIndependently(t *testing.T) {
	policy := NewPolicy()
	if policy.HasShortcutBlocks() || policy.BlocksShortcuts("app") {
		t.Fatal("shortcuts are blocked by default")
	}
	policy.Replace([]Permission{
		{AppID: "capture", Mode: ModeBlockCapture, Origin: OriginUser},
		{AppID: "wake", Mode: ModeBlockWake, Origin: OriginUser},
	})
	if policy.HasShortcutBlocks() || policy.BlocksShortcuts("capture") || policy.BlocksShortcuts("wake") {
		t.Fatal("another rule blocks every shortcut")
	}

	policy.Apply(Permission{AppID: "game", Mode: ModeBlockShortcuts, Origin: OriginUser})
	if !policy.HasShortcutBlocks() || !policy.BlocksShortcuts("game") || policy.BlocksShortcuts("gameLauncher") || policy.BlocksShortcuts("") {
		t.Fatal("the shortcut rule does not match exactly the chosen app")
	}
	if policy.BlocksCapture("game") || policy.BlocksWake("game") || policy.CopyPlain("game") || policy.PastePlain("game") {
		t.Fatal("the shortcut rule changed another permission")
	}

	policy.Apply(Permission{AppID: "game", Mode: ModeAllowed, Origin: OriginUser})
	if policy.HasShortcutBlocks() || policy.BlocksShortcuts("game") {
		t.Fatal("clearing the rule did not restore the shortcuts")
	}
	policy.Apply(Permission{AppID: "game", Mode: ModeBlockShortcuts, Origin: OriginUser})
	policy.Replace(nil)
	if policy.HasShortcutBlocks() {
		t.Fatal("replacing the policy kept an old rule")
	}
	var none *Policy
	if none.HasShortcutBlocks() || none.BlocksShortcuts("game") {
		t.Fatal("a missing policy blocks shortcuts")
	}
}

func TestPolicyMatchesShortcutBlocksByWholePathWithoutCase(t *testing.T) {
	policy := NewPolicy()
	policy.Apply(Permission{AppID: `C:\Games\Game.exe`, Mode: ModeBlockShortcuts, Origin: OriginUser})
	if !policy.BlocksShortcuts(`c:\games\GAME.EXE`) {
		t.Error("the same executable with another case is not blocked")
	}
	if policy.BlocksShortcuts(`D:\Games\Game.exe`) || policy.BlocksShortcuts(`C:\Games\Game.exe.bak`) {
		t.Error("another path is blocked")
	}
}

func TestBlockShortcutsStoredNames(t *testing.T) {
	for mode, want := range map[Mode]string{
		ModeBlockShortcuts:                           "blockShortcuts",
		ModeBlockWake | ModeBlockShortcuts:           "blockWake+blockShortcuts",
		ModeBlockCaptureAndWake | ModeBlockShortcuts: "blockCapture+blockWake+blockShortcuts",
	} {
		if got := mode.String(); got != want {
			t.Errorf("mode %06b = %q, want %q", mode, got, want)
		}
		if parsed, ok := ParseMode(want); !ok || parsed != mode {
			t.Errorf("ParseMode(%q) = %06b, %v", want, parsed, ok)
		}
	}
	if got := ModeBlockShortcuts.WithRule(ModeBlockCapture, true); got != ModeBlockShortcuts|ModeBlockCapture {
		t.Errorf("blocking capture changed the shortcut rule: %v", got)
	}
}
