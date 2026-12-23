package docsindex

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"myaaw"
)

func TestDefaultEmbedsOnlyMarkdownDocs(t *testing.T) {
	forbiddenExts := map[string]bool{
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
		".webp": true, ".svg": true, ".ico": true,
		".go": true, ".yaml": true, ".yml": true, ".json": true,
	}

	embeddedCount := 0
	err := fs.WalkDir(myaaw.DocsFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		base := d.Name()
		if p != "." && strings.HasPrefix(base, ".") {
			t.Errorf("hidden file/dir should not be embedded in DocsFS: %s", p)
		}
		if d.IsDir() {
			if strings.Contains(p, "swagger") || strings.Contains(p, "controlplane") || strings.Contains(p, "mascot/image") || strings.Contains(p, "docs/images") {
				t.Errorf("forbidden directory embedded in DocsFS: %s", p)
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(base))
		if forbiddenExts[ext] {
			t.Errorf("forbidden file extension embedded in DocsFS: %s", p)
		}
		if ext != ".md" {
			t.Errorf("unexpected non-markdown file embedded in DocsFS: %s", p)
		}
		embeddedCount++
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(DocsFS): %v", err)
	}
	if embeddedCount < 50 {
		t.Fatalf("expected at least 50 embedded markdown docs, got %d", embeddedCount)
	}

	idx := Default()
	if len(idx.Docs()) != embeddedCount {
		t.Fatalf("Default().Docs() count = %d, want %d", len(idx.Docs()), embeddedCount)
	}

	wantCategories := []string{"agents", "api", "channels", "cli", "mascot", "provider", "root", "ui"}
	gotCats := idx.Categories()
	if strings.Join(gotCats, ",") != strings.Join(wantCategories, ",") {
		t.Fatalf("categories = %v, want %v", gotCats, wantCategories)
	}

	for _, mustExist := range []string{
		"README.md",
		"docs/README.md",
		"webui/README.md",
		"mascot/image.md",
		"mascot/mascot-brief.md",
		"mascot/history.md",
		"mascot/brand-policy.md",
		"agents/team-management.md",
		"agents/extra-messages.md",
		"cli/webhook.md",
	} {
		if _, err := idx.Read(mustExist, 1, 5); err != nil {
			t.Errorf("expected embedded doc %q to be readable: %v", mustExist, err)
		}
	}

	// Verify root README.md and docs/README.md stay distinct (no path collision),
	// and docs/cli/webhook.md still normalizes to cli/webhook.md.
	rootReadme, err := idx.Read("README.md", 1, 5)
	if err != nil {
		t.Fatalf("Read(README.md): %v", err)
	}
	docsReadme, err := idx.Read("docs/README.md", 1, 5)
	if err != nil {
		t.Fatalf("Read(docs/README.md): %v", err)
	}
	if rootReadme.Path != "README.md" || docsReadme.Path != "docs/README.md" {
		t.Fatalf("README paths collided: root=%q docs=%q", rootReadme.Path, docsReadme.Path)
	}
	if rootReadme.Content == docsReadme.Content {
		t.Fatalf("root README.md and docs/README.md unexpectedly returned identical content")
	}

	webuiReadme, err := idx.Read("webui/README.md", 1, 10)
	if err != nil {
		t.Fatalf("Read(webui/README.md): %v", err)
	}
	if webuiReadme.Path != "webui/README.md" || !strings.Contains(webuiReadme.Content, "SvelteKit") {
		t.Fatalf("unexpected webui/README.md result: %+v", webuiReadme)
	}

	webhookFromDocsPrefix, err := idx.Read("docs/cli/webhook.md", 1, 5)
	if err != nil {
		t.Fatalf("Read(docs/cli/webhook.md): %v", err)
	}
	if webhookFromDocsPrefix.Path != "cli/webhook.md" {
		t.Fatalf("docs/cli/webhook.md normalized path = %q, want cli/webhook.md", webhookFromDocsPrefix.Path)
	}
}

func TestMascotImageCatalogAntiDrift(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
	imageRoot := filepath.Join(repoRoot, "docs", "mascot", "image")

	res, err := Default().Read("mascot/image.md", 1, 1000)
	if err != nil {
		t.Fatalf("Read(mascot/image.md): %v", err)
	}
	if res.HasMore {
		t.Fatalf("expected full mascot/image.md within 1000 lines")
	}

	const rawBase = "https://raw.githubusercontent.com/Shiyinq/myaaw/main/docs/mascot/image/"

	pngCount := 0
	err = filepath.WalkDir(imageRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".png") {
			return nil
		}
		rel, relErr := filepath.Rel(imageRoot, p)
		if relErr != nil {
			return relErr
		}
		relSlash := filepath.ToSlash(rel)
		wantURL := rawBase + relSlash
		if !strings.Contains(res.Content, wantURL) {
			t.Errorf("docs/mascot/image.md is missing URL %q for %s", wantURL, relSlash)
		}
		pngCount++
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(%s): %v", imageRoot, err)
	}
	if pngCount == 0 {
		t.Fatalf("no PNG files found under %s", imageRoot)
	}
}

func TestList(t *testing.T) {
	idx := Default()

	all := idx.List("")
	if all.Count == 0 || all.Count != len(all.Docs) {
		t.Fatalf("unexpected List all: count=%d len=%d", all.Count, len(all.Docs))
	}

	rootList := idx.List("root")
	if rootList.Count != 2 {
		t.Fatalf("root docs count = %d, want 2 (README.md and docs/README.md): %+v", rootList.Count, rootList.Docs)
	}

	uiList := idx.List("ui")
	hasWebUIReadme := false
	for _, d := range uiList.Docs {
		if d.Path == "webui/README.md" && d.Category == "ui" {
			hasWebUIReadme = true
			break
		}
	}
	if !hasWebUIReadme {
		t.Fatalf("ui category missing webui/README.md: %+v", uiList.Docs)
	}

	mascot := idx.List("mascot")
	if mascot.Count != 4 {
		t.Fatalf("mascot docs count = %d, want 4 (%+v)", mascot.Count, mascot.Docs)
	}
	for _, d := range mascot.Docs {
		if d.Category != "mascot" || d.Lines <= 0 || d.Title == "" {
			t.Errorf("unexpected mascot doc summary: %+v", d)
		}
	}

	invalid := idx.List("nonexistent")
	if invalid.Count != 0 || len(invalid.Docs) != 0 {
		t.Fatalf("invalid category should return 0 docs, got %+v", invalid)
	}
	if len(invalid.Categories) == 0 || !strings.Contains(invalid.Note, "unknown category") {
		t.Fatalf("invalid category should return available categories and note: %+v", invalid)
	}
}

func TestSearchRealQueries(t *testing.T) {
	idx := Default()

	cases := []struct {
		query     string
		wantPaths []string // at least one of these paths must appear in top 3
	}{
		{"telegram webhook", []string{"cli/webhook.md", "channels/telegram.md"}},
		{"can_manage_team", []string{"agents/team-management.md"}},
		{"extra_messages", []string{"agents/extra-messages.md"}},
		{"backup restore", []string{"cli/backup.md"}},
		{"codex mcp-bridge", []string{"agents/external-agents.md"}},
		{"ulvio mascot image", []string{"mascot/image.md"}},
		{"SvelteKit adapter-static webui", []string{"webui/README.md"}},
		{"My AI Agent Well", []string{"README.md"}},
	}

	for _, tc := range cases {
		res := idx.Search(tc.query, "", 5)
		if len(res.Hits) == 0 {
			t.Errorf("Search(%q) returned 0 hits", tc.query)
			continue
		}
		found := false
		topN := 3
		if len(res.Hits) < topN {
			topN = len(res.Hits)
		}
		for i := 0; i < topN; i++ {
			hit := res.Hits[i]
			for _, wp := range tc.wantPaths {
				if hit.Path == wp {
					found = true
					break
				}
			}
			if hit.Snippet == "" || hit.StartLine <= 0 || hit.EndLine < hit.StartLine || hit.MatchLine < hit.StartLine || hit.MatchLine > hit.EndLine {
				t.Errorf("Search(%q) hit[%d] invalid metadata: %+v", tc.query, i, hit)
			}
		}
		if !found {
			paths := make([]string, len(res.Hits))
			for i, h := range res.Hits {
				paths[i] = h.Path
			}
			t.Errorf("Search(%q) top 3 missing any of %v; got %v", tc.query, tc.wantPaths, paths)
		}
	}
}

func TestSearchMechanics(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/agents/extra.md": &fstest.MapFile{
			Data: []byte(`# Extra Messages Guide

Send rich media blocks using extra_messages.

## Webhook Setup

Configure a telegram webhook endpoint for incoming updates.

## Section One
alpha beta token

## Section Two
alpha beta token

## Section Three
alpha beta token

## Section Four
alpha beta token
`),
		},
		"docs/cli/scattered.md": &fstest.MapFile{
			Data: []byte(`# CLI Misc

Telegram is a chat platform. Later in this document we mention a webhook separately.
`),
		},
		"docs/cli/exact.md": &fstest.MapFile{
			Data: []byte(`# Telegram Webhook

Run the telegram webhook command to register your endpoint.
`),
		},
	}

	idx, err := NewFromFS(fsys, "docs")
	if err != nil {
		t.Fatalf("NewFromFS: %v", err)
	}

	// Exact phrase + title/heading boost ranks cli/exact.md above scattered.md.
	res := idx.Search("telegram webhook", "", 5)
	if len(res.Hits) < 2 || res.Hits[0].Path != "cli/exact.md" {
		t.Fatalf("expected cli/exact.md first for exact phrase query, got %+v", res.Hits)
	}

	// Compound identifier matches both compound and space-separated queries.
	resCompound := idx.Search("extra_messages", "", 5)
	resSplit := idx.Search("extra messages", "", 5)
	if len(resCompound.Hits) == 0 || resCompound.Hits[0].Path != "agents/extra.md" {
		t.Fatalf("compound query failed: %+v", resCompound.Hits)
	}
	if len(resSplit.Hits) == 0 || resSplit.Hits[0].Path != "agents/extra.md" {
		t.Fatalf("split query failed: %+v", resSplit.Hits)
	}

	// Light plural normalization: "webhooks" matches "webhook".
	resPlural := idx.Search("webhooks", "", 5)
	if len(resPlural.Hits) == 0 {
		t.Fatalf("plural query 'webhooks' returned 0 hits")
	}

	// Stop-word filtering keeps meaningful words intact.
	resStop := idx.Search("how to configure the webhooks", "", 5)
	if len(resStop.Hits) == 0 {
		t.Fatalf("stop-word query returned 0 hits")
	}

	// Deduplication: at most 2 sections per document even when 4 sections match.
	resDedupe := idx.Search("alpha beta token", "", 10)
	if len(resDedupe.Hits) != 2 {
		t.Fatalf("expected dedupe max 2 sections per doc, got %d (%+v)", len(resDedupe.Hits), resDedupe.Hits)
	}

	// Category filter restricts results.
	resCat := idx.Search("webhook", "agents", 5)
	for _, h := range resCat.Hits {
		if h.Category != "agents" {
			t.Errorf("category filter leaked %+v", h)
		}
	}
}

func TestFenceAwareMarkdownParser(t *testing.T) {
	md := `# Real Title

Intro text.

## Code Examples

` + "```bash" + `
# Fake Bash Comment Heading
## Another Fake Heading
echo "hello"
` + "```" + `

~~~markdown
# Fake Tilde Heading
~~~

## Real Second Section

Actual body content here.
`
	fsys := fstest.MapFS{
		"docs/cli/fence.md": &fstest.MapFile{Data: []byte(md)},
	}

	idx, err := NewFromFS(fsys, "docs")
	if err != nil {
		t.Fatalf("NewFromFS: %v", err)
	}
	docs := idx.Docs()
	if len(docs) != 1 {
		t.Fatalf("docs len = %d", len(docs))
	}
	doc := docs[0]
	if doc.Title != "Real Title" {
		t.Fatalf("title = %q, want Real Title", doc.Title)
	}
	if len(doc.Sections) != 3 {
		t.Fatalf("expected 3 real sections (ignoring fenced comments), got %d: %+v", len(doc.Sections), doc.Sections)
	}
	wantPaths := []string{
		"Real Title",
		"Real Title > Code Examples",
		"Real Title > Real Second Section",
	}
	for i, want := range wantPaths {
		if doc.Sections[i].HeadingPath != want {
			t.Errorf("section[%d].HeadingPath = %q, want %q", i, doc.Sections[i].HeadingPath, want)
		}
	}
}

func TestReadPaginationCapAndValidation(t *testing.T) {
	// Build a synthetic document exceeding 24 KB across 300 lines.
	var sb strings.Builder
	sb.WriteString("# Large Doc\n")
	payload := strings.Repeat("x", 200)
	for i := 2; i <= 300; i++ {
		sb.WriteString("line ")
		sb.WriteString(payload)
		sb.WriteByte('\n')
	}

	fsys := fstest.MapFS{
		"docs/agents/large.md": &fstest.MapFile{Data: []byte(sb.String())},
	}
	idx, err := NewFromFS(fsys, "docs")
	if err != nil {
		t.Fatalf("NewFromFS: %v", err)
	}

	// Path normalization accepts bare, docs/, and leading slash forms.
	for _, variant := range []string{
		"agents/large.md",
		"docs/agents/large.md",
		"/agents/large.md",
		"/docs/agents/large.md",
		"./agents/large.md",
	} {
		r, err := idx.Read(variant, 1, 5)
		if err != nil {
			t.Fatalf("Read(%q): %v", variant, err)
		}
		if r.Path != "agents/large.md" || r.StartLine != 1 || r.EndLine != 5 || r.TotalLines != 300 || !r.HasMore || r.NextStartLine != 6 {
			t.Fatalf("Read(%q) unexpected result: %+v", variant, r)
		}
	}

	// 24 KB byte cap stops cleanly on a line boundary and advances NextStartLine.
	capped, err := idx.Read("agents/large.md", 1, 300)
	if err != nil {
		t.Fatalf("Read capped: %v", err)
	}
	if len(capped.Content) > maxReadBytes {
		t.Fatalf("content exceeded maxReadBytes: %d > %d", len(capped.Content), maxReadBytes)
	}
	if !capped.Truncated || !capped.HasMore || capped.NextStartLine != capped.EndLine+1 {
		t.Fatalf("expected truncated pagination metadata: %+v", capped)
	}
	if strings.HasSuffix(capped.Content, "\n") {
		t.Fatalf("content should not end with dangling newline")
	}

	// Follow-up read picks up exactly at NextStartLine.
	next, err := idx.Read("agents/large.md", capped.NextStartLine, capped.NextStartLine+10)
	if err != nil {
		t.Fatalf("Read next page: %v", err)
	}
	if next.StartLine != capped.NextStartLine || next.EndLine != capped.NextStartLine+10 {
		t.Fatalf("unexpected next page: %+v", next)
	}

	// Rejection cases: traversal, non-md, missing, out-of-range lines.
	badPaths := []string{
		"",
		"../assets.go",
		"agents/../../.env",
		"docs/mascot/image/myaaw.png",
		"agents/does-not-exist.md",
	}
	for _, bp := range badPaths {
		if _, err := idx.Read(bp, 1, 10); err == nil {
			t.Errorf("Read(%q) should fail", bp)
		}
	}
	if _, err := idx.Read("agents/large.md", 500, 510); err == nil {
		t.Errorf("Read past EOF should fail")
	}
	if _, err := idx.Read("agents/large.md", 20, 10); err == nil {
		t.Errorf("Read with end_line < start_line should fail")
	}
}
