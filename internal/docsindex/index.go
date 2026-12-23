package docsindex

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"myaaw"
)

const (
	defaultSearchLimit   = 8
	maxSearchLimit       = 20
	maxSectionsPerDoc    = 2
	defaultReadWindow    = 200
	maxReadBytes         = 24 * 1024
	maxSnippetRunes      = 240
	bm25K1               = 1.2
	bm25B                = 0.5
	weightPath           = 6.0
	weightTitle          = 5.0
	weightHeading        = 3.5
	weightBody           = 1.0
	phraseBonusHeading   = 4.0
	phraseBonusBody      = 2.5
	coverageBonusFactor  = 1.35
)

var stopWords = map[string]struct{}{
	"a": {}, "an": {}, "and": {}, "are": {}, "at": {}, "be": {}, "by": {},
	"for": {}, "from": {}, "how": {}, "in": {}, "is": {}, "it": {}, "of": {},
	"on": {}, "or": {}, "that": {}, "the": {}, "this": {}, "to": {}, "what": {},
	"with": {},
	// Common Indonesian stop-words
	"apa": {}, "bagaimana": {}, "cara": {}, "dan": {}, "dari": {}, "dengan": {},
	"di": {}, "ke": {}, "pada": {}, "untuk": {}, "yang": {},
}

// Doc represents a single parsed Markdown documentation file.
type Doc struct {
	Path      string
	Category  string
	Title     string
	LineCount int
	Lines     []string
	Sections  []Section
}

// Section represents a heading-delimited section within a Doc.
type Section struct {
	DocPath     string
	Category    string
	Title       string
	Heading     string
	HeadingPath string
	StartLine   int
	EndLine     int
	Body        string

	pathTokens    map[string]int
	titleTokens   map[string]int
	headingTokens map[string]int
	bodyTokens    map[string]int
	bodyLen       int
	lowerTitle    string
	lowerHeading  string
	lowerBody     string
	lines         []string
}

// DocSummary is a compact metadata entry returned by List.
type DocSummary struct {
	Path     string `json:"path"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Lines    int    `json:"lines"`
}

// ListResult is the structured output of Index.List.
type ListResult struct {
	Category   string       `json:"category,omitempty"`
	Count      int          `json:"count"`
	Docs       []DocSummary `json:"docs"`
	Categories []string     `json:"categories"`
	Note       string       `json:"note,omitempty"`
}

// SearchHit is one ranked section match returned by Search.
type SearchHit struct {
	Path      string  `json:"path"`
	Category  string  `json:"category"`
	Title     string  `json:"title"`
	Heading   string  `json:"heading"`
	StartLine int     `json:"start_line"`
	EndLine   int     `json:"end_line"`
	MatchLine int     `json:"match_line"`
	Score     float64 `json:"score"`
	Snippet   string  `json:"snippet"`
}

// SearchResult is the structured output of Index.Search.
type SearchResult struct {
	Query      string      `json:"query"`
	Category   string      `json:"category,omitempty"`
	Count      int         `json:"count"`
	Hits       []SearchHit `json:"hits"`
	Categories []string    `json:"categories,omitempty"`
	Note       string      `json:"note,omitempty"`
}

// ReadResult is the structured output of Index.Read.
type ReadResult struct {
	Path          string `json:"path"`
	Title         string `json:"title"`
	StartLine     int    `json:"start_line"`
	EndLine       int    `json:"end_line"`
	TotalLines    int    `json:"total_lines"`
	HasMore       bool   `json:"has_more"`
	NextStartLine int    `json:"next_start_line,omitempty"`
	Truncated     bool   `json:"truncated,omitempty"`
	Content       string `json:"content"`
}

// Index holds parsed documentation and precomputed BM25-lite search statistics.
type Index struct {
	docs        []*Doc
	byPath      map[string]*Doc
	categories  []string
	categorySet map[string]struct{}
	sections    []*Section
	df          map[string]int
	avgBodyLen  float64
}

var (
	defaultOnce sync.Once
	defaultIdx  *Index
)

// Default returns the lazily initialized global index backed by myaaw.DocsFS.
func Default() *Index {
	defaultOnce.Do(func() {
		idx, err := NewFromFS(myaaw.DocsFS, ".")
		if err != nil {
			defaultIdx = &Index{
				byPath:      make(map[string]*Doc),
				categorySet: make(map[string]struct{}),
				df:          make(map[string]int),
			}
			return
		}
		defaultIdx = idx
	})
	return defaultIdx
}

// NewFromFS walks Markdown files under root inside fsys and builds a searchable Index.
func NewFromFS(fsys fs.FS, root string) (*Index, error) {
	if fsys == nil {
		return nil, fmt.Errorf("docsindex: nil filesystem")
	}

	walkRoot := strings.Trim(strings.ReplaceAll(root, "\\", "/"), "/")
	if walkRoot == "" {
		walkRoot = "."
	}

	idx := &Index{
		byPath:      make(map[string]*Doc),
		categorySet: make(map[string]struct{}),
		df:          make(map[string]int),
	}

	err := fs.WalkDir(fsys, walkRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := d.Name()
		if p != walkRoot && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(name), ".md") {
			return nil
		}

		data, readErr := fs.ReadFile(fsys, p)
		if readErr != nil {
			return readErr
		}

		rel := p
		if walkRoot != "." {
			rel = strings.TrimPrefix(p, walkRoot+"/")
		}
		rel = path.Clean(strings.TrimPrefix(rel, "/"))
		if walkRoot == "." && strings.HasPrefix(rel, "docs/") && rel != "docs/README.md" {
			rel = strings.TrimPrefix(rel, "docs/")
		}

		doc := parseDoc(rel, string(data))
		idx.docs = append(idx.docs, doc)
		idx.byPath[doc.Path] = doc
		idx.categorySet[doc.Category] = struct{}{}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(idx.docs, func(i, j int) bool {
		return idx.docs[i].Path < idx.docs[j].Path
	})

	idx.categories = make([]string, 0, len(idx.categorySet))
	for cat := range idx.categorySet {
		idx.categories = append(idx.categories, cat)
	}
	sort.Strings(idx.categories)

	totalBodyLen := 0
	for _, doc := range idx.docs {
		for i := range doc.Sections {
			sec := &doc.Sections[i]
			idx.sections = append(idx.sections, sec)
			totalBodyLen += sec.bodyLen

			seen := make(map[string]struct{}, len(sec.pathTokens)+len(sec.titleTokens)+len(sec.headingTokens)+len(sec.bodyTokens))
			for tok := range sec.pathTokens {
				seen[tok] = struct{}{}
			}
			for tok := range sec.titleTokens {
				seen[tok] = struct{}{}
			}
			for tok := range sec.headingTokens {
				seen[tok] = struct{}{}
			}
			for tok := range sec.bodyTokens {
				seen[tok] = struct{}{}
			}
			for tok := range seen {
				idx.df[tok]++
			}
		}
	}

	if len(idx.sections) > 0 && totalBodyLen > 0 {
		idx.avgBodyLen = float64(totalBodyLen) / float64(len(idx.sections))
	} else {
		idx.avgBodyLen = 1.0
	}

	return idx, nil
}

// Docs returns the sorted slice of indexed documents.
func (idx *Index) Docs() []*Doc {
	return idx.docs
}

// Categories returns the sorted list of available document categories.
func (idx *Index) Categories() []string {
	out := make([]string, len(idx.categories))
	copy(out, idx.categories)
	return out
}

// List returns document metadata, optionally filtered by category.
func (idx *Index) List(category string) ListResult {
	cat := strings.ToLower(strings.TrimSpace(category))
	res := ListResult{
		Category:   cat,
		Docs:       []DocSummary{},
		Categories: idx.Categories(),
	}

	if cat != "" {
		if _, ok := idx.categorySet[cat]; !ok {
			res.Note = fmt.Sprintf("unknown category %q; available categories: %s", cat, strings.Join(idx.categories, ", "))
			return res
		}
	}

	for _, doc := range idx.docs {
		if cat != "" && doc.Category != cat {
			continue
		}
		res.Docs = append(res.Docs, DocSummary{
			Path:     doc.Path,
			Category: doc.Category,
			Title:    doc.Title,
			Lines:    doc.LineCount,
		})
	}
	res.Count = len(res.Docs)
	return res
}

// Search ranks matching documentation sections using weighted BM25-lite scoring.
func (idx *Index) Search(query, category string, limit int) SearchResult {
	q := strings.TrimSpace(query)
	cat := strings.ToLower(strings.TrimSpace(category))
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}

	res := SearchResult{
		Query:    q,
		Category: cat,
		Hits:     []SearchHit{},
	}

	if cat != "" {
		if _, ok := idx.categorySet[cat]; !ok {
			res.Categories = idx.Categories()
			res.Note = fmt.Sprintf("unknown category %q; available categories: %s", cat, strings.Join(idx.categories, ", "))
			return res
		}
	}

	queryTokens := tokenizeQuery(q)
	if len(queryTokens) == 0 {
		return res
	}

	phrase := normalizePhrase(q)
	hasMultiWordPhrase := strings.Contains(phrase, " ")

	numSections := float64(len(idx.sections))
	type scoredSection struct {
		sec   *Section
		score float64
	}

	var matches []scoredSection
	for _, sec := range idx.sections {
		if cat != "" && sec.Category != cat {
			continue
		}

		score := 0.0
		matchedTerms := 0

		for _, tok := range queryTokens {
			df := idx.df[tok]
			if df == 0 {
				continue
			}
			idf := math.Log(1.0 + (numSections-float64(df)+0.5)/(float64(df)+0.5))

			tokMatched := false
			if sec.pathTokens[tok] > 0 {
				score += weightPath * idf
				tokMatched = true
			}
			if sec.titleTokens[tok] > 0 {
				score += weightTitle * idf
				tokMatched = true
			}
			if sec.headingTokens[tok] > 0 {
				score += weightHeading * idf
				tokMatched = true
			}
			if tf := sec.bodyTokens[tok]; tf > 0 {
				ftf := float64(tf)
				tfNorm := (ftf * (bm25K1 + 1.0)) / (ftf + bm25K1*(1.0-bm25B+bm25B*(float64(sec.bodyLen)/idx.avgBodyLen)))
				score += weightBody * idf * tfNorm
				tokMatched = true
			}
			if tokMatched {
				matchedTerms++
			}
		}

		if matchedTerms == 0 {
			continue
		}

		if hasMultiWordPhrase {
			if strings.Contains(sec.lowerTitle, phrase) || strings.Contains(sec.lowerHeading, phrase) {
				score += phraseBonusHeading
			}
			if strings.Contains(sec.lowerBody, phrase) {
				score += phraseBonusBody
			}
		}

		if len(queryTokens) >= 2 && matchedTerms == len(queryTokens) {
			score *= coverageBonusFactor
		}

		matches = append(matches, scoredSection{sec: sec, score: score})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].sec.DocPath != matches[j].sec.DocPath {
			return matches[i].sec.DocPath < matches[j].sec.DocPath
		}
		return matches[i].sec.StartLine < matches[j].sec.StartLine
	})

	perDoc := make(map[string]int)
	for _, m := range matches {
		if len(res.Hits) >= limit {
			break
		}
		if perDoc[m.sec.DocPath] >= maxSectionsPerDoc {
			continue
		}
		perDoc[m.sec.DocPath]++

		matchLine, snippet := buildMatchSnippet(m.sec, queryTokens, phrase, hasMultiWordPhrase)
		heading := m.sec.HeadingPath
		if heading == "" {
			heading = m.sec.Title
		}
		res.Hits = append(res.Hits, SearchHit{
			Path:      m.sec.DocPath,
			Category:  m.sec.Category,
			Title:     m.sec.Title,
			Heading:   heading,
			StartLine: m.sec.StartLine,
			EndLine:   m.sec.EndLine,
			MatchLine: matchLine,
			Score:     math.Round(m.score*100) / 100,
			Snippet:   snippet,
		})
	}
	res.Count = len(res.Hits)
	return res
}

// Read returns a paginated slice of lines from a single documentation file.
func (idx *Index) Read(docPath string, startLine, endLine int) (ReadResult, error) {
	norm, err := normalizeDocPath(docPath)
	if err != nil {
		return ReadResult{}, err
	}

	doc, ok := idx.byPath[norm]
	if !ok && strings.HasPrefix(norm, "docs/") {
		doc, ok = idx.byPath[strings.TrimPrefix(norm, "docs/")]
	}
	if !ok {
		return ReadResult{}, fmt.Errorf("document %q not found; use action=\"list\" or action=\"search\" to find valid document paths", docPath)
	}

	total := doc.LineCount
	if total == 0 {
		return ReadResult{
			Path:       doc.Path,
			Title:      doc.Title,
			TotalLines: 0,
		}, nil
	}

	if startLine <= 0 {
		startLine = 1
	}
	if startLine > total {
		return ReadResult{}, fmt.Errorf("start_line %d exceeds total lines (%d) in %s", startLine, total, doc.Path)
	}

	if endLine <= 0 {
		endLine = startLine + defaultReadWindow - 1
	}
	if endLine < startLine {
		return ReadResult{}, fmt.Errorf("end_line (%d) must be >= start_line (%d)", endLine, startLine)
	}
	if endLine > total {
		endLine = total
	}

	var b strings.Builder
	actualEnd := startLine - 1
	truncated := false

	for lineNum := startLine; lineNum <= endLine; lineNum++ {
		line := doc.Lines[lineNum-1]
		addBytes := len(line)
		if b.Len() > 0 {
			addBytes++ // newline
		}
		if b.Len()+addBytes > maxReadBytes {
			if b.Len() == 0 {
				// Single line exceeds maxReadBytes: truncate safely on rune boundary.
				b.WriteString(truncateUTF8Bytes(line, maxReadBytes))
				actualEnd = lineNum
			}
			truncated = true
			break
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
		actualEnd = lineNum
	}

	hasMore := actualEnd < total
	nextStart := 0
	if hasMore {
		nextStart = actualEnd + 1
	}

	return ReadResult{
		Path:          doc.Path,
		Title:         doc.Title,
		StartLine:     startLine,
		EndLine:       actualEnd,
		TotalLines:    total,
		HasMore:       hasMore,
		NextStartLine: nextStart,
		Truncated:     truncated,
		Content:       b.String(),
	}, nil
}

func normalizeDocPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", fmt.Errorf("path is required; use action=\"list\" or action=\"search\" to discover document paths")
	}
	p = strings.ReplaceAll(p, "\\", "/")
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", fmt.Errorf("invalid path %q: path traversal is not allowed", raw)
		}
	}
	p = strings.TrimPrefix(p, "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = path.Clean(p)
	if p == "." || p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "..") {
		return "", fmt.Errorf("invalid path %q", raw)
	}
	if !strings.HasSuffix(strings.ToLower(p), ".md") {
		return "", fmt.Errorf("invalid path %q: only .md documentation files can be read", raw)
	}
	return p, nil
}

func categoryForPath(docPath string) string {
	switch docPath {
	case "README.md", "docs/README.md":
		return "root"
	}
	if strings.HasPrefix(docPath, "webui/") {
		return "ui"
	}
	if idx := strings.IndexByte(docPath, '/'); idx > 0 {
		return strings.ToLower(docPath[:idx])
	}
	return "root"
}

type headingEntry struct {
	level int
	text  string
}

func parseDoc(docPath, content string) *Doc {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")

	var lines []string
	if normalized != "" {
		lines = strings.Split(strings.TrimSuffix(normalized, "\n"), "\n")
	}

	doc := &Doc{
		Path:      docPath,
		Category:  categoryForPath(docPath),
		LineCount: len(lines),
		Lines:     lines,
	}

	// First pass: split into fence-aware sections and discover the document title.
	var (
		inFence   bool
		fenceChar byte
		fenceLen  int
		stack     []headingEntry

		curStart       = 1
		curHeading     = ""
		curHeadingPath = ""
		hasContent     = false
	)

	type rawSection struct {
		heading     string
		headingPath string
		startLine   int
		endLine     int
	}
	var rawSections []rawSection

	flush := func(endLine int) {
		if endLine < curStart {
			return
		}
		trimmedEnd := endLine
		for trimmedEnd > curStart && strings.TrimSpace(lines[trimmedEnd-1]) == "" {
			trimmedEnd--
		}
		if curHeading == "" && !hasContent {
			return
		}
		rawSections = append(rawSections, rawSection{
			heading:     curHeading,
			headingPath: curHeadingPath,
			startLine:   curStart,
			endLine:     trimmedEnd,
		})
	}

	for i, line := range lines {
		lineNum := i + 1
		if inFence {
			if isClosingFence(line, fenceChar, fenceLen) {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			if strings.TrimSpace(line) != "" {
				hasContent = true
			}
			continue
		}

		if ch, flen, ok := isOpeningFence(line); ok {
			inFence = true
			fenceChar = ch
			fenceLen = flen
			hasContent = true
			continue
		}

		if level, text, ok := parseATXHeading(line); ok {
			if level == 1 && doc.Title == "" {
				doc.Title = text
			}
			if curHeading != "" || hasContent {
				flush(lineNum - 1)
			}
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, headingEntry{level: level, text: text})

			curStart = lineNum
			curHeading = strings.TrimSpace(line)
			curHeadingPath = joinHeadingStack(stack)
			hasContent = true
			continue
		}

		if strings.TrimSpace(line) != "" {
			hasContent = true
		}
	}

	if len(lines) > 0 {
		flush(len(lines))
	}

	if doc.Title == "" {
		base := path.Base(docPath)
		doc.Title = strings.TrimSuffix(base, path.Ext(base))
	}

	if len(rawSections) == 0 && len(lines) > 0 {
		rawSections = append(rawSections, rawSection{
			heading:     doc.Title,
			headingPath: doc.Title,
			startLine:   1,
			endLine:     len(lines),
		})
	}

	pathTokens := countTokens(doc.Path)
	titleTokens := countTokens(doc.Title)
	lowerTitle := normalizePhrase(doc.Title)

	doc.Sections = make([]Section, 0, len(rawSections))
	for _, rs := range rawSections {
		secLines := lines[rs.startLine-1 : rs.endLine]
		body := strings.Join(secLines, "\n")
		heading := rs.heading
		if heading == "" {
			heading = doc.Title
		}
		headingPath := rs.headingPath
		if headingPath == "" {
			headingPath = doc.Title
		}
		bodyToks, bodyLen := countTokensWithLen(body)
		doc.Sections = append(doc.Sections, Section{
			DocPath:       doc.Path,
			Category:      doc.Category,
			Title:         doc.Title,
			Heading:       heading,
			HeadingPath:   headingPath,
			StartLine:     rs.startLine,
			EndLine:       rs.endLine,
			Body:          body,
			pathTokens:    pathTokens,
			titleTokens:   titleTokens,
			headingTokens: countTokens(headingPath),
			bodyTokens:    bodyToks,
			bodyLen:       bodyLen,
			lowerTitle:    lowerTitle,
			lowerHeading:  normalizePhrase(headingPath),
			lowerBody:     normalizePhrase(body),
			lines:         secLines,
		})
	}

	return doc
}

func isOpeningFence(line string) (byte, int, bool) {
	trimmed := trimLeadingIndent(line, 3)
	if len(trimmed) < 3 {
		return 0, 0, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	if count < 3 {
		return 0, 0, false
	}
	// Backtick code fences cannot have backticks in the info string (CommonMark).
	if ch == '`' && strings.ContainsRune(trimmed[count:], '`') {
		return 0, 0, false
	}
	return ch, count, true
}

func isClosingFence(line string, fenceChar byte, minLen int) bool {
	trimmed := trimLeadingIndent(line, 3)
	if len(trimmed) < minLen || trimmed[0] != fenceChar {
		return false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == fenceChar {
		count++
	}
	if count < minLen {
		return false
	}
	return strings.TrimSpace(trimmed[count:]) == ""
}

func parseATXHeading(line string) (int, string, bool) {
	trimmed := trimLeadingIndent(line, 3)
	if len(trimmed) == 0 || trimmed[0] != '#' {
		return 0, "", false
	}
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level < 1 || level > 6 {
		return 0, "", false
	}
	rest := trimmed[level:]
	if len(rest) > 0 && rest[0] != ' ' && rest[0] != '\t' {
		return 0, "", false
	}
	text := strings.TrimSpace(rest)
	// Strip optional closing sequence of '#' preceded by whitespace.
	if idx := strings.LastIndexAny(text, " \t"); idx >= 0 {
		tail := strings.TrimSpace(text[idx:])
		if tail != "" && strings.Trim(tail, "#") == "" {
			text = strings.TrimSpace(text[:idx])
		}
	}
	if text == "" {
		return 0, "", false
	}
	return level, text, true
}

func trimLeadingIndent(s string, maxSpaces int) string {
	i := 0
	for i < len(s) && i < maxSpaces && s[i] == ' ' {
		i++
	}
	return s[i:]
}

func joinHeadingStack(stack []headingEntry) string {
	parts := make([]string, len(stack))
	for i, h := range stack {
		parts[i] = h.text
	}
	return strings.Join(parts, " > ")
}

// extractTokens emits lowercased tokens, preserving compound identifiers
// (joined by '_', '-', or '.') alongside their normalized sub-tokens.
func extractTokens(text string) []string {
	var tokens []string
	var buf strings.Builder

	flushSpan := func() {
		if buf.Len() == 0 {
			return
		}
		raw := strings.Trim(buf.String(), "_-.")
		buf.Reset()
		if raw == "" {
			return
		}

		isCompound := strings.ContainsAny(raw, "_-.")
		if isCompound {
			tokens = append(tokens, raw)
			for _, sub := range splitAlnum(raw) {
				if norm := normalizeToken(sub); norm != "" {
					tokens = append(tokens, norm)
				}
			}
			return
		}

		if norm := normalizeToken(raw); norm != "" {
			tokens = append(tokens, norm)
		}
	}

	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			buf.WriteRune(unicode.ToLower(r))
		case r == '_' || r == '-' || r == '.':
			if buf.Len() > 0 {
				buf.WriteRune(r)
			}
		default:
			flushSpan()
		}
	}
	flushSpan()
	return tokens
}

func splitAlnum(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// normalizeToken applies light plural normalization for tokens of length >= 4.
func normalizeToken(tok string) string {
	if len(tok) < 4 {
		return tok
	}
	if len(tok) >= 5 && strings.HasSuffix(tok, "ies") {
		return tok[:len(tok)-3] + "y"
	}
	for _, suf := range []string{"ches", "shes", "xes", "zes", "sses"} {
		if len(tok) >= 5 && strings.HasSuffix(tok, suf) {
			return tok[:len(tok)-2]
		}
	}
	if strings.HasSuffix(tok, "s") &&
		!strings.HasSuffix(tok, "ss") &&
		!strings.HasSuffix(tok, "us") &&
		!strings.HasSuffix(tok, "is") {
		return tok[:len(tok)-1]
	}
	return tok
}

func countTokens(text string) map[string]int {
	m, _ := countTokensWithLen(text)
	return m
}

func countTokensWithLen(text string) (map[string]int, int) {
	toks := extractTokens(text)
	m := make(map[string]int, len(toks))
	for _, t := range toks {
		m[t]++
	}
	return m, len(toks)
}

func tokenizeQuery(query string) []string {
	raw := extractTokens(query)
	if len(raw) == 0 {
		return nil
	}

	// Filter stop-words conditionally: only drop them if at least one
	// meaningful token remains.
	filtered := make([]string, 0, len(raw))
	for _, tok := range raw {
		if _, isStop := stopWords[tok]; !isStop {
			filtered = append(filtered, tok)
		}
	}
	if len(filtered) == 0 {
		filtered = raw
	}

	seen := make(map[string]struct{}, len(filtered))
	unique := make([]string, 0, len(filtered))
	for _, tok := range filtered {
		if _, ok := seen[tok]; ok {
			continue
		}
		seen[tok] = struct{}{}
		unique = append(unique, tok)
	}
	return unique
}

func normalizePhrase(s string) string {
	fields := strings.Fields(strings.ToLower(s))
	return strings.Join(fields, " ")
}

func buildMatchSnippet(sec *Section, queryTokens []string, phrase string, hasPhrase bool) (int, string) {
	if len(sec.lines) == 0 {
		return sec.StartLine, ""
	}

	bestIdx := 0
	bestScore := -1

	for i, line := range sec.lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lineScore := 0
		if hasPhrase && strings.Contains(normalizePhrase(trimmed), phrase) {
			lineScore += 100
		}
		lineToks := countTokens(trimmed)
		for _, qt := range queryTokens {
			if lineToks[qt] > 0 {
				lineScore += 10
			}
		}
		// Slight preference for non-heading body lines when tied on token count
		// so snippets show actual explanatory text.
		if lineScore > 0 && !strings.HasPrefix(trimmed, "#") {
			lineScore++
		}
		if lineScore > bestScore {
			bestScore = lineScore
			bestIdx = i
		}
	}

	matchLine := sec.StartLine + bestIdx

	// Gather lines around bestIdx to form a ~240-char snippet.
	var parts []string
	totalRunes := 0
	for i := bestIdx; i < len(sec.lines) && totalRunes < maxSnippetRunes+40; i++ {
		trimmed := strings.TrimSpace(sec.lines[i])
		if trimmed == "" {
			if len(parts) > 0 {
				continue
			}
			continue
		}
		parts = append(parts, trimmed)
		totalRunes += utf8.RuneCountInString(trimmed) + 1
	}

	snippet := strings.Join(parts, " ")
	snippet = collapseSpaces(snippet)
	snippet = truncateRunes(snippet, maxSnippetRunes)
	return matchLine, snippet
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	cut := string(runes[:maxRunes-3])
	if lastSpace := strings.LastIndexByte(cut, ' '); lastSpace > len(cut)/2 {
		cut = cut[:lastSpace]
	}
	return strings.TrimRight(cut, " .,;:") + "..."
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}
