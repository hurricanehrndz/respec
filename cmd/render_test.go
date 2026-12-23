package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// setupStore configures a temp HOME with a store containing one artifact that
// has inline HTML and a GFM table, and returns the output dir to render into.
func setupStore(t *testing.T) (home, store, out string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	// UserCacheDir honors XDG_CACHE_HOME / falls back to HOME on macOS; pin it
	// under the temp HOME so the build dir is isolated.
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))

	store = filepath.Join(home, "respec-store")
	changeDir := filepath.Join(store, "demo-space", "2026-06-25-demo")
	if err := os.MkdirAll(changeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	artifact := "---\ntitle: Demo Spec\n---\n# Demo\n\nInline <span class=\"flag\">HTML</span> here.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```mermaid\ngraph TD\n  A[spec] --> B[plan]\n```\n"
	if err := os.WriteFile(filepath.Join(changeDir, "spec.md"), []byte(artifact), 0o644); err != nil {
		t.Fatal(err)
	}
	return home, store, filepath.Join(home, "out")
}

func TestRenderPreservesInlineHTMLAndTables(t *testing.T) {
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not on PATH; skipping render integration test")
	}
	_, _, out := setupStore(t)

	runRespec(t, "render", "--out", out)

	// Find the rendered spec page.
	var html string
	err := filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), "Inline") {
			html = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if html == "" {
		t.Fatal("no rendered page containing the artifact found")
	}
	if !strings.Contains(html, "<span class=\"flag\">HTML</span>") {
		t.Errorf("inline HTML not preserved in output:\n%s", html)
	}
	if !strings.Contains(html, "<table>") {
		t.Errorf("GFM table not rendered as <table>:\n%s", html)
	}
}

func TestRenderMermaidDiagrams(t *testing.T) {
	// Artifacts are written for a human co-engineer; Mermaid diagrams in them
	// must actually display when the store is browsed, not fall back to a
	// plain code block.
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not on PATH; skipping render integration test")
	}
	_, _, out := setupStore(t)

	runRespec(t, "render", "--out", out)

	var html string
	err := filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), "graph TD") {
			html = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if html == "" {
		t.Fatal("no rendered page containing the mermaid diagram found")
	}
	if !strings.Contains(html, `<pre class="mermaid">`) {
		t.Errorf("mermaid fence not rendered via the codeblock hook:\n%s", html)
	}
	if !strings.Contains(html, "mermaid.esm.min.mjs") {
		t.Errorf("mermaid.js include missing from page with a diagram:\n%s", html)
	}
	for _, control := range []string{
		`class="mermaid-viewer-control-panel"`,
		`data-action="zoom-in"`,
		`data-action="zoom-out"`,
		`data-action="reset"`,
	} {
		if !strings.Contains(html, control) {
			t.Errorf("mermaid viewer control %q missing from page:\n%s", control, html)
		}
	}
}

func TestRenderFailsLoudWithoutHugo(t *testing.T) {
	setupStore(t)
	// Force an empty PATH so hugo cannot be found.
	t.Setenv("PATH", t.TempDir())

	rootCmd.SetArgs([]string{"render", "--out", filepath.Join(t.TempDir(), "o")})
	var sink strings.Builder
	rootCmd.SetOut(&sink)
	rootCmd.SetErr(&sink)
	err := rootCmd.Execute()
	if err == nil {
		t.Fatal("expected error when hugo is not on PATH")
	}
	if !strings.Contains(err.Error(), "hugo") {
		t.Errorf("error should mention hugo, got: %v", err)
	}
}

// setupOrderingStore configures a temp HOME with a store holding one repo of
// efforts whose artifact dates exercise the repo page's ordering rules, and
// returns the output dir to render into.
func setupOrderingStore(t *testing.T) (out string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))

	repo := filepath.Join(home, "respec-store", "acme-widgets")
	// An empty date means the file is written without a date field.
	files := []struct{ slug, kind, date string }{
		{"alpha-recent-activity", "research", "2026-12-01T09:00:00-05:00"},
		{"alpha-recent-activity", "spec", "2026-12-20T10:00:00-05:00"},
		{"alpha-recent-activity", "plan", ""},
		{"zulu-origin-newest", "research", "2026-12-10T09:00:00-05:00"},
		{"mike-dst-later", "spec", "2026-10-15T09:30:00-05:00"},
		{"november-dst-earlier", "spec", "2026-10-15T10:00:00-04:00"},
		{"bravo-tie", "spec", "2026-09-01T12:00:00-04:00"},
		{"charlie-tie", "spec", "2026-09-01T12:00:00-04:00"},
		{"echo-undated", "spec", ""},
	}
	for _, f := range files {
		dir := filepath.Join(repo, f.slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		fm := "---\ntitle: " + f.slug + " " + f.kind + "\nstatus: draft\n"
		if f.date != "" {
			fm += "date: \"" + f.date + "\"\n"
		}
		body := fm + "---\n" + f.slug + " " + f.kind + " body.\n"
		if err := os.WriteFile(filepath.Join(dir, f.kind+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(home, "out")
}

func TestRenderRepoPageOrdersEffortsByLatestActivity(t *testing.T) {
	// The repo page promises efforts newest first by latest activity: the
	// latest dated artifact in each effort. Directory order and the research
	// origin date are both wrong answers, and the fixture is built so either
	// one fails, as do string date comparison, reversed ties, and undated
	// efforts sorting first.
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not on PATH; skipping render integration test")
	}
	out := setupOrderingStore(t)

	runRespec(t, "render", "--out", out)

	b, err := os.ReadFile(filepath.Join(out, "acme-widgets", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	cards := strings.Split(string(b), `<div class="effort">`)[1:]

	span := func(card, class string) (string, bool) {
		open := `<span class="` + class + `">`
		_, rest, ok := strings.Cut(card, open)
		if !ok {
			return "", false
		}
		val, _, ok := strings.Cut(rest, "</span>")
		return val, ok
	}

	var gotSlugs, gotDates []string
	for _, card := range cards {
		slug, _ := span(card, "slug")
		gotSlugs = append(gotSlugs, slug)
		date, ok := span(card, "date")
		if !ok {
			date = "<none>"
		}
		gotDates = append(gotDates, date)
	}

	wantSlugs := []string{
		"alpha-recent-activity",
		"zulu-origin-newest",
		"mike-dst-later",
		"november-dst-earlier",
		"bravo-tie",
		"charlie-tie",
		"echo-undated",
	}
	wantDates := []string{
		"Dec 20, 2026",
		"Dec 10, 2026",
		"Oct 15, 2026",
		"Oct 15, 2026",
		"Sep 1, 2026",
		"Sep 1, 2026",
		"<none>",
	}
	if !slices.Equal(gotSlugs, wantSlugs) {
		t.Errorf("effort order mismatch:\n got: %q\nwant: %q", gotSlugs, wantSlugs)
	}
	if !slices.Equal(gotDates, wantDates) {
		t.Errorf("card dates mismatch (slugs %q):\n got: %q\nwant: %q", gotSlugs, gotDates, wantDates)
	}
}
