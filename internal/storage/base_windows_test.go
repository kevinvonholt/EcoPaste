//go:build windows

package storage

import (
	"path/filepath"
	"testing"
)

func TestDefaultBaseUsesLocalAppDataOnWindows(t *testing.T) {
	local := `C:\Users\tester\AppData\Local`
	t.Setenv("ECOPASTE_HOME", "")
	t.Setenv("LOCALAPPDATA", local)

	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(local, ReleaseBundleID)
	if base != want {
		t.Fatalf("DefaultBase() = %q, want %q", base, want)
	}
}

func TestDefaultBaseHomeOverridesPlatformLocation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ECOPASTE_HOME", home)
	t.Setenv("LOCALAPPDATA", `C:\Users\tester\AppData\Local`)

	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(home)
	if err != nil {
		t.Fatal(err)
	}
	if base != want {
		t.Fatalf("DefaultBase() = %q, want %q", base, want)
	}
}

func TestWindowsDailyBuildHasIndependentManifest(t *testing.T) {
	local := t.TempDir()
	releaseBase := windowsDataBase(local, ReleaseBundleID)
	custom := t.TempDir()
	if err := SetRoot(releaseBase, Prod, custom); err != nil {
		t.Fatal(err)
	}
	daily, err := Resolve(windowsDataBase(local, DailyBundleID), Prod)
	if err != nil {
		t.Fatal(err)
	}
	if daily.Root != filepath.Join(local, DailyBundleID, Prod) || daily.Base == releaseBase {
		t.Fatalf("unexpected daily storage root %q", daily.Root)
	}
	official, err := Resolve(releaseBase, Prod)
	if err != nil || official.Root != custom {
		t.Fatalf("official storage changed: %+v, %v", official, err)
	}
	if windowsDataBase(local, DevelopmentBundleID) != releaseBase {
		t.Fatal("development mode should keep its existing dev directory")
	}
	if other := windowsDataBase(local, "com.example.ecopaste"); other == releaseBase || other == daily.Base {
		t.Fatalf("custom application resolves to an existing profile: %s", other)
	}
}
