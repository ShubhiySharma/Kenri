package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// slugPattern is the only shape allowed for a jurisdiction or scheme slug:
// lowercase letters, digits and hyphens. Anything else (path separators,
// "..", dots, underscores, uppercase, spaces) is rejected before it can
// reach a filesystem path.
var slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

func validateSlug(name, value string) error {
	if !slugPattern.MatchString(value) {
		return fmt.Errorf("%s %q is not a valid slug: use lowercase letters, digits and hyphens only", name, value)
	}
	if value[0] == '-' || value[len(value)-1] == '-' {
		return fmt.Errorf("%s %q is not a valid slug: it must not start or end with a hyphen", name, value)
	}
	return nil
}

// scaffold creates rulepacks/<jur>/draft/<slug> under root with OWNERS,
// scheme.yaml and a starter 0.1.0.yaml rulepack that rulepack-lint and
// rulepack-test can validate straight away. It refuses to overwrite any
// file that already exists.
func scaffold(root, jur, slug string) (string, error) {
	if err := validateSlug("jurisdiction", jur); err != nil {
		return "", err
	}
	if err := validateSlug("slug", slug); err != nil {
		return "", err
	}
	dir := filepath.Join(root, "rulepacks", jur, "draft", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir: %w", err)
	}
	files := []struct {
		name    string
		content string
	}{
		{"OWNERS", "# Named jurisdiction reviewers\n@SynthReaper\n"},
		{"scheme.yaml", schemeYAML(jur, slug)},
		{"0.1.0.yaml", starterRulepackYAML(jur, slug)},
	}
	for _, f := range files {
		if err := writeNewFile(filepath.Join(dir, f.name), f.content); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// writeNewFile writes content only if path does not exist yet, so
// re-running the scaffold never clobbers work already in the directory.
func writeNewFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}

func schemeYAML(jur, slug string) string {
	return fmt.Sprintf("id: %s.draft.%s\njurisdiction: %s\nauthority: TODO\nnames:\n  en: %s\ncategories:\n  - general\nofficial_url: https://example.org\nlanguages:\n  - en\n", jur, slug, jur, slug)
}

// starterRulepackYAML is a minimal draft rulepack with starter inputs, a
// parameter, criteria and boundary tests. The age/enrolled rules are
// placeholders: replace them, the authority and the source with the real
// scheme before publishing. It passes rulepack-lint and rulepack-test
// (including --mutate) as scaffolded.
func starterRulepackYAML(jur, slug string) string {
	return fmt.Sprintf(`schema_version: 1
id: %s.draft.%s
version: 0.1.0
status: draft
jurisdiction: %s
authority: TODO
effective:
  from: 2026-01-01
  to: null
review_due: 2027-01-01
sources:
  - id: todo
    title: "TODO: official guidelines"
    url: "https://example.org"
    retrieved: 2026-01-01
inputs:
  - id: age
    type: int
    mutable: true
    ask: q.age
  - id: enrolled
    type: bool
    mutable: true
    ask: q.enrolled
parameters:
  - id: minimum_age
    type: int
    values:
      - from: 2026-01-01
        value: 18
    source: todo
    clause: "TODO"
criteria:
  - id: minimum-age
    kind: require
    when: "age >= minimum_age"
    source: todo
    clause: "TODO"
    reason_key: r.below_minimum_age
  - id: enrolled
    kind: require
    when: "enrolled"
    source: todo
    clause: "TODO"
    reason_key: r.not_enrolled
tests:
  - name: meets the minimum age and is enrolled
    as_of: 2026-06-01
    given:
      age: 18
      enrolled: true
    expect: eligible
  - name: one year below the minimum age
    as_of: 2026-06-01
    given:
      age: 17
      enrolled: true
    expect: ineligible
  - name: not enrolled
    as_of: 2026-06-01
    given:
      age: 18
      enrolled: false
    expect: ineligible
`, jur, slug, jur)
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: scheme-scaffold <jurisdiction> <slug>")
		os.Exit(2)
	}
	dir, err := scaffold(".", os.Args[1], os.Args[2])
	if err != nil {
		fmt.Fprintf(os.Stderr, "scheme-scaffold: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Scaffolded %s\n", dir)
}
