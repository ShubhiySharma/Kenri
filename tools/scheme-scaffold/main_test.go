package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScaffoldValid(t *testing.T) {
	root := t.TempDir()
	dir, err := scaffold(root, "uk", "help-to-save")
	if err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	wantDir := filepath.Join(root, "rulepacks", "uk", "draft", "help-to-save")
	if dir != wantDir {
		t.Errorf("dir = %q, want %q", dir, wantDir)
	}
	for _, name := range []string{"OWNERS", "scheme.yaml", "0.1.0.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}
	rulepack, err := os.ReadFile(filepath.Join(dir, "0.1.0.yaml"))
	if err != nil {
		t.Fatalf("read 0.1.0.yaml: %v", err)
	}
	// The starter rulepack needs the sections rulepack-lint and
	// rulepack-test look for, tied to the scaffolded scheme.
	for _, want := range []string{
		"schema_version: 1",
		"id: uk.draft.help-to-save",
		"version: 0.1.0",
		"status: draft",
		"jurisdiction: uk",
		"inputs:",
		"parameters:",
		"criteria:",
		"tests:",
		"expect: eligible",
		"expect: ineligible",
	} {
		if !strings.Contains(string(rulepack), want) {
			t.Errorf("0.1.0.yaml missing %q", want)
		}
	}
	scheme, err := os.ReadFile(filepath.Join(dir, "scheme.yaml"))
	if err != nil {
		t.Fatalf("read scheme.yaml: %v", err)
	}
	if !strings.Contains(string(scheme), "id: uk.draft.help-to-save") {
		t.Errorf("scheme.yaml id does not match rulepack id:\n%s", scheme)
	}
}

func TestScaffoldRejectsUnsafeSlugs(t *testing.T) {
	bad := []string{
		"",
		"..",
		"../etc",
		"a/b",
		`a\b`,
		"a.b",
		"Upper",
		"under_score",
		"has space",
		"-leading-hyphen",
		"trailing-hyphen-",
		"-",
	}
	for _, value := range bad {
		for _, tc := range []struct{ jur, slug string }{
			{value, "valid-slug"},
			{"uk", value},
		} {
			root := t.TempDir()
			if _, err := scaffold(root, tc.jur, tc.slug); err == nil {
				t.Errorf("scaffold(%q, %q) succeeded, want error", tc.jur, tc.slug)
			}
			// A rejected scaffold must not create anything.
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatalf("read root: %v", err)
			}
			if len(entries) != 0 {
				t.Errorf("scaffold(%q, %q) created %v despite the error", tc.jur, tc.slug, entries)
			}
		}
	}
}

func TestScaffoldDoesNotOverwrite(t *testing.T) {
	root := t.TempDir()
	dir, err := scaffold(root, "uk", "help-to-save")
	if err != nil {
		t.Fatalf("first scaffold: %v", err)
	}
	owners := filepath.Join(dir, "OWNERS")
	if err := os.WriteFile(owners, []byte("@someone\n"), 0o644); err != nil {
		t.Fatalf("edit OWNERS: %v", err)
	}
	if _, err := scaffold(root, "uk", "help-to-save"); err == nil {
		t.Fatal("second scaffold succeeded, want error")
	}
	got, err := os.ReadFile(owners)
	if err != nil {
		t.Fatalf("read OWNERS: %v", err)
	}
	if string(got) != "@someone\n" {
		t.Errorf("OWNERS was overwritten: %q", got)
	}
}
