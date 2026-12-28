package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"myaaw/internal/agentdir"
)

const (
	maxReadSize          = 2 << 20 // 2 MiB
	maxWriteSize         = 2 << 20 // 2 MiB
	maxSearch            = 50
	maxNameSearchResults = 200
	maxNameSearchDepth   = 20
	maxNameSearchEntries = 100000
	maxNameSearchTimeout = 2 * time.Second
)

var (
	ErrInvalidPath   = errors.New("invalid path")
	ErrPathNotFound  = errors.New("path not found")
	ErrPathTooLarge  = errors.New("file is too large")
	ErrBinaryFile    = errors.New("binary files cannot be displayed")
	ErrRootProtected = errors.New("agent root cannot be modified")
)

// FileEntry describes one directory entry using virtual paths, along with the
// resolved absolute path on the host filesystem.
type FileEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	HostPath string `json:"host_path,omitempty"`
	IsDir    bool   `json:"is_dir"`
	Size     int64  `json:"size"`
	ModTime  string `json:"mod_time,omitempty"`
}

// FileContent is a text file returned to the client.
type FileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time,omitempty"`
}

// coreContextFiles are the only root-level Markdown files exposed by the
// context API. Files under memory/ are additional allowed context files.
var coreContextFiles = []string{
	"AGENTS.md",
	"HEARTBEAT.md",
	"IDENTITY.md",
	"MEMORY.md",
	"SECURITY.md",
	"SOUL.md",
	"TOOLS.md",
	"USER.md",
}

// ContextFile describes a core context file or a memory Markdown file.
type ContextFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Folder  string `json:"folder"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time,omitempty"`
}

// ContextContent is a context file with its text content.
type ContextContent struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Folder  string `json:"folder"`
	Content string `json:"content"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time,omitempty"`
}

// SearchMatch is one matching line (content mode) or path entry (name mode)
// found under an agent root or attached project.
type SearchMatch struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Text    string `json:"text"`
	Name    string `json:"name,omitempty"`
	RelPath string `json:"rel_path,omitempty"`
	IsDir   bool   `json:"is_dir,omitempty"`
	Size    int64  `json:"size,omitempty"`
}

type agentRoot struct {
	virtual string
	abs     string
}

// FileService exposes the per-agent home, skills, jobs, and user directories.
type FileService struct{}

func NewFileService() *FileService {
	return &FileService{}
}

// List returns the virtual roots or the entries of a directory.
func (s *FileService) List(agentName, virtualPath string) ([]FileEntry, error) {
	return s.ListInProject(agentName, virtualPath, "")
}

// ListInProject lists virtual roots or entries of a directory, exposing /project
// rooted at projectRoot when non-empty.
func (s *FileService) ListInProject(agentName, virtualPath, projectRoot string) ([]FileEntry, error) {
	if virtualPath == "" || virtualPath == "/" {
		hostByVirtual := make(map[string]string, 4)
		if roots, err := s.roots(agentName); err == nil {
			for _, r := range roots {
				hostByVirtual[r.virtual] = r.abs
			}
		}
		entries := []FileEntry{
			{Name: "home", Path: "/home", HostPath: hostByVirtual["/home"], IsDir: true},
			{Name: "user", Path: "/user", HostPath: hostByVirtual["/user"], IsDir: true},
			{Name: "skills", Path: "/skills", HostPath: hostByVirtual["/skills"], IsDir: true},
			{Name: "jobs", Path: "/jobs", HostPath: hostByVirtual["/jobs"], IsDir: true},
		}
		if trimmedProject := strings.TrimSpace(projectRoot); trimmedProject != "" {
			entries = append(entries, FileEntry{Name: "project", Path: "/project", HostPath: trimmedProject, IsDir: true})
		}
		return entries, nil
	}

	abs, virtual, root, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(abs)
	if err != nil {
		if os.IsNotExist(err) {
			// A virtual root that has not been created yet (for example /user
			// before the first upload) reads as empty instead of missing.
			if virtual == root.virtual {
				return []FileEntry{}, nil
			}
			return nil, ErrPathNotFound
		}
		return nil, err
	}

	result := make([]FileEntry, 0, len(entries))
	for _, entry := range entries {
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		result = append(result, FileEntry{
			Name:     entry.Name(),
			Path:     path.Join(virtual, entry.Name()),
			HostPath: filepath.Join(abs, entry.Name()),
			IsDir:    entry.IsDir(),
			Size:     info.Size(),
			ModTime:  info.ModTime().UTC().Format(time.RFC3339),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

// Read returns a text file.
func (s *FileService) Read(agentName, virtualPath string) (FileContent, error) {
	return s.ReadInProject(agentName, virtualPath, "")
}

// ReadInProject returns a text file, allowing /project when projectRoot is set.
func (s *FileService) ReadInProject(agentName, virtualPath, projectRoot string) (FileContent, error) {
	abs, virtual, _, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return FileContent{}, err
	}

	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return FileContent{}, ErrPathNotFound
		}
		return FileContent{}, err
	}
	if info.IsDir() {
		return FileContent{}, fmt.Errorf("%w: path is a directory", ErrInvalidPath)
	}
	if info.Size() > maxReadSize {
		return FileContent{}, ErrPathTooLarge
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		return FileContent{}, err
	}
	if looksBinary(data) {
		return FileContent{}, ErrBinaryFile
	}

	return FileContent{
		Path:    virtual,
		Content: string(data),
		Size:    info.Size(),
		ModTime: info.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

// Raw resolves a virtual path to an absolute file path for streaming. It
// returns the same errors as Read, but does not touch the file contents, so it
// works for images, video, PDFs, and other binaries.
func (s *FileService) Raw(agentName, virtualPath string) (string, string, error) {
	return s.RawInProject(agentName, virtualPath, "")
}

// RawInProject resolves a virtual path (including /project when projectRoot is
// set) to an absolute file path for streaming.
func (s *FileService) RawInProject(agentName, virtualPath, projectRoot string) (string, string, error) {
	abs, virtual, root, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return "", "", err
	}

	// Serve the resolved target instead of the requested path: opening `abs`
	// again would follow a symlink that could have been swapped after the check.
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", ErrPathNotFound
		}
		return "", "", err
	}
	if !isWithin(canonicalPath(root.abs), canonicalPath(real)) {
		return "", "", fmt.Errorf("%w: symlink escapes the agent root", ErrInvalidPath)
	}

	info, err := os.Stat(real)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", ErrPathNotFound
		}
		return "", "", err
	}
	if info.IsDir() {
		return "", "", fmt.Errorf("%w: path is a directory", ErrInvalidPath)
	}
	return real, virtual, nil
}

// Write creates or overwrites a text file.
func (s *FileService) Write(agentName, virtualPath, content string) (FileContent, error) {
	return s.WriteInProject(agentName, virtualPath, content, "")
}

// WriteInProject creates or overwrites a text file, allowing /project when set.
func (s *FileService) WriteInProject(agentName, virtualPath, content, projectRoot string) (FileContent, error) {
	if len(content) > maxWriteSize {
		return FileContent{}, ErrPathTooLarge
	}

	abs, virtual, _, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return FileContent{}, err
	}
	if isProtectedGitPath(virtual) {
		return FileContent{}, ErrRootProtected
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return FileContent{}, err
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return FileContent{}, err
	}

	info, err := os.Stat(abs)
	if err != nil {
		return FileContent{}, err
	}
	return FileContent{
		Path:    virtual,
		Content: content,
		Size:    info.Size(),
		ModTime: info.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

// Mkdir creates a directory and any missing parents.
func (s *FileService) Mkdir(agentName, virtualPath string) error {
	return s.MkdirInProject(agentName, virtualPath, "")
}

// MkdirInProject creates a directory under agent roots or /project.
func (s *FileService) MkdirInProject(agentName, virtualPath, projectRoot string) error {
	abs, virtual, _, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return err
	}
	if isProtectedGitPath(virtual) {
		return ErrRootProtected
	}
	return os.MkdirAll(abs, 0o755)
}

// Rename moves a file or directory inside the same agent root.
func (s *FileService) Rename(agentName, from, to string) error {
	return s.RenameInProject(agentName, from, to, "")
}

// RenameInProject moves a file or directory inside the agent roots or /project.
func (s *FileService) RenameInProject(agentName, from, to, projectRoot string) error {
	fromAbs, fromVirtual, fromRoot, err := s.resolveWithProject(agentName, from, projectRoot)
	if err != nil {
		return err
	}
	if isRootPath(fromVirtual) || isProtectedGitPath(fromVirtual) {
		return ErrRootProtected
	}
	toAbs, toVirtual, toRoot, err := s.resolveWithProject(agentName, to, projectRoot)
	if err != nil {
		return err
	}
	if isRootPath(toVirtual) || isProtectedGitPath(toVirtual) {
		return ErrRootProtected
	}
	if fromRoot.virtual != toRoot.virtual {
		return fmt.Errorf("%w: cannot move across roots", ErrInvalidPath)
	}
	if _, err := os.Stat(toAbs); err == nil {
		return fmt.Errorf("%w: destination already exists", ErrInvalidPath)
	}
	return os.Rename(fromAbs, toAbs)
}

// Delete removes a file or directory. The virtual roots cannot be deleted.
func (s *FileService) Delete(agentName, virtualPath string, recursive bool) error {
	return s.DeleteInProject(agentName, virtualPath, recursive, "")
}

// DeleteInProject removes a file or directory under agent roots or /project.
func (s *FileService) DeleteInProject(agentName, virtualPath string, recursive bool, projectRoot string) error {
	abs, virtual, _, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return err
	}
	if isRootPath(virtual) || isProtectedGitPath(virtual) {
		return ErrRootProtected
	}

	if recursive {
		return os.RemoveAll(abs)
	}
	return os.Remove(abs)
}

// Search scans files under a root for a case-insensitive substring.
func (s *FileService) Search(agentName, virtualPath, query string) ([]SearchMatch, error) {
	return s.SearchInProject(agentName, virtualPath, query, "")
}

// SearchInProject scans files under an agent root or /project.
func (s *FileService) SearchInProject(agentName, virtualPath, query, projectRoot string) ([]SearchMatch, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("%w: query must not be empty", ErrInvalidPath)
	}
	if virtualPath == "" {
		if strings.TrimSpace(projectRoot) != "" {
			virtualPath = "/project"
		} else {
			virtualPath = "/home"
		}
	}

	abs, virtual, _, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return nil, err
	}

	needle := strings.ToLower(query)
	matches := make([]SearchMatch, 0, maxSearch)

	walkErr := filepath.WalkDir(abs, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if len(matches) >= maxSearch {
			return fs.SkipAll
		}
		if entry.IsDir() {
			// Skip heavy or VCS metadata directories during project search.
			switch entry.Name() {
			case ".git", "node_modules", ".venv", "venv", "dist", "build", ".next", ".svelte-kit":
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil || info.Size() > maxReadSize {
			return nil
		}

		data, readErr := os.ReadFile(filePath)
		if readErr != nil || looksBinary(data) {
			return nil
		}

		rel, relErr := filepath.Rel(abs, filePath)
		if relErr != nil {
			return nil
		}
		matchPath := path.Join(virtual, filepath.ToSlash(rel))

		for i, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(strings.ToLower(line), needle) {
				continue
			}
			matches = append(matches, SearchMatch{
				Path: matchPath,
				Line: i + 1,
				Text: strings.TrimSpace(line),
			})
			if len(matches) >= maxSearch {
				return fs.SkipAll
			}
		}
		return nil
	})
	if walkErr != nil {
		if os.IsNotExist(walkErr) {
			return nil, ErrPathNotFound
		}
		return nil, walkErr
	}
	return matches, nil
}

// SearchNames recursively searches filenames and relative paths under an agent root.
func (s *FileService) SearchNames(agentName, virtualPath, query string, limit int) ([]SearchMatch, bool, error) {
	return s.SearchNamesInProject(agentName, virtualPath, query, "", limit)
}

// SearchNamesInProject recursively searches filenames and relative paths under
// an agent root or attached /project root, skipping heavy/noisy directories,
// bounding traversal cost, and ranking exact basename > prefix > basename
// substring > relative path substring.
func (s *FileService) SearchNamesInProject(agentName, virtualPath, query, projectRoot string, limit int) ([]SearchMatch, bool, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, false, fmt.Errorf("%w: query must not be empty", ErrInvalidPath)
	}
	if limit <= 0 || limit > maxNameSearchResults {
		limit = maxNameSearchResults
	}
	if virtualPath == "" {
		if strings.TrimSpace(projectRoot) != "" {
			virtualPath = "/project"
		} else {
			virtualPath = "/home"
		}
	}

	abs, virtual, _, err := s.resolveWithProject(agentName, virtualPath, projectRoot)
	if err != nil {
		return nil, false, err
	}

	info, statErr := os.Stat(abs)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return nil, false, ErrPathNotFound
		}
		return nil, false, statErr
	}
	if !info.IsDir() {
		return nil, false, fmt.Errorf("%w: path is not a directory", ErrInvalidPath)
	}

	needle := strings.ToLower(strings.ReplaceAll(query, "\\", "/"))

	type rankedMatch struct {
		match     SearchMatch
		depth     int
		baseLower string
		relLower  string
	}

	var buckets [4][]rankedMatch
	bucketCap := limit * 4
	if bucketCap > 800 {
		bucketCap = 800
	}
	totalMatched := 0
	visited := 0
	truncated := false
	start := time.Now()

	walkErr := filepath.WalkDir(abs, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if filePath == abs {
			return nil
		}
		visited++
		if visited > maxNameSearchEntries {
			truncated = true
			return fs.SkipAll
		}
		if visited&255 == 0 && time.Since(start) > maxNameSearchTimeout {
			truncated = true
			return fs.SkipAll
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}

		name := entry.Name()
		if entry.IsDir() && shouldSkipNameSearchDir(name) {
			return fs.SkipDir
		}

		rel, relErr := filepath.Rel(abs, filePath)
		if relErr != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		depth := strings.Count(relSlash, "/")

		baseLower := strings.ToLower(name)
		relLower := strings.ToLower(relSlash)

		rank := -1
		switch {
		case baseLower == needle:
			rank = 0
		case strings.HasPrefix(baseLower, needle):
			rank = 1
		case strings.Contains(baseLower, needle):
			rank = 2
		case strings.Contains(relLower, needle):
			rank = 3
		}

		if rank >= 0 {
			totalMatched++
			if len(buckets[rank]) < bucketCap {
				var size int64
				if !entry.IsDir() {
					if fi, fiErr := entry.Info(); fiErr == nil {
						size = fi.Size()
					}
				}
				buckets[rank] = append(buckets[rank], rankedMatch{
					match: SearchMatch{
						Path:    path.Join(virtual, relSlash),
						Line:    0,
						Text:    relSlash,
						Name:    name,
						RelPath: relSlash,
						IsDir:   entry.IsDir(),
						Size:    size,
					},
					depth:     depth,
					baseLower: baseLower,
					relLower:  relLower,
				})
			} else {
				truncated = true
			}
		}

		if entry.IsDir() && depth >= maxNameSearchDepth {
			truncated = true
			return fs.SkipDir
		}
		return nil
	})
	if walkErr != nil {
		if os.IsNotExist(walkErr) {
			return nil, false, ErrPathNotFound
		}
		return nil, false, walkErr
	}

	resultCap := totalMatched
	if resultCap > limit {
		resultCap = limit
		truncated = true
	}
	results := make([]SearchMatch, 0, resultCap)
	for rank := range buckets {
		if len(results) >= limit {
			break
		}
		bucket := buckets[rank]
		if len(bucket) == 0 {
			continue
		}
		sort.Slice(bucket, func(i, j int) bool {
			if bucket[i].depth != bucket[j].depth {
				return bucket[i].depth < bucket[j].depth
			}
			if len(bucket[i].baseLower) != len(bucket[j].baseLower) {
				return len(bucket[i].baseLower) < len(bucket[j].baseLower)
			}
			return bucket[i].relLower < bucket[j].relLower
		})
		for _, item := range bucket {
			results = append(results, item.match)
			if len(results) >= limit {
				break
			}
		}
	}

	return results, truncated, nil
}

func shouldSkipNameSearchDir(name string) bool {
	switch name {
	case ".git", "node_modules", ".venv", "venv", "__pycache__", ".svelte-kit", "dist", "target", ".next":
		return true
	default:
		return false
	}
}

// ListContext returns the allowed core files and .md files under memory/.
func (s *FileService) ListContext(agentName string) ([]ContextFile, error) {
	if err := agentdirValidateAgent(agentName); err != nil {
		return nil, err
	}
	home, err := agentdir.Home(agentName)
	if err != nil {
		return nil, err
	}

	files := make([]ContextFile, 0, len(coreContextFiles))
	for _, name := range coreContextFiles {
		info, statErr := os.Lstat(filepath.Join(home, name))
		if statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return nil, statErr
		}
		if !info.Mode().IsRegular() {
			continue
		}
		files = append(files, ContextFile{
			Name:    name,
			Path:    name,
			Folder:  "root",
			Size:    info.Size(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
		})
	}

	memoryFiles := make([]ContextFile, 0)
	memoryDir := filepath.Join(home, "memory")
	walkErr := filepath.WalkDir(memoryDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry == nil {
			return nil
		}
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !strings.EqualFold(path.Ext(entry.Name()), ".md") {
			return nil
		}
		rel, relErr := filepath.Rel(home, filePath)
		if relErr != nil {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil
		}
		memoryFiles = append(memoryFiles, ContextFile{
			Name:    entry.Name(),
			Path:    filepath.ToSlash(rel),
			Folder:  "memory",
			Size:    info.Size(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
		})
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}

	sort.Slice(memoryFiles, func(i, j int) bool {
		return memoryFiles[i].Path < memoryFiles[j].Path
	})
	return append(files, memoryFiles...), nil
}

// ReadContext returns an allowed core file or a .md file under memory/.
func (s *FileService) ReadContext(agentName, relPath string) (ContextContent, error) {
	cleaned, err := normalizeContextPath(relPath)
	if err != nil {
		return ContextContent{}, err
	}

	content, err := s.Read(agentName, "/home/"+cleaned)
	if err != nil {
		return ContextContent{}, err
	}
	return ContextContent{
		Name:    path.Base(cleaned),
		Path:    cleaned,
		Folder:  contextFolder(cleaned),
		Content: content.Content,
		Size:    content.Size,
		ModTime: content.ModTime,
	}, nil
}

// WriteContext creates or updates an allowed core file or a .md file under memory/.
func (s *FileService) WriteContext(agentName, relPath, content string) (ContextContent, error) {
	cleaned, err := normalizeContextPath(relPath)
	if err != nil {
		return ContextContent{}, err
	}

	written, err := s.Write(agentName, "/home/"+cleaned, content)
	if err != nil {
		return ContextContent{}, err
	}
	return ContextContent{
		Name:    path.Base(cleaned),
		Path:    cleaned,
		Folder:  contextFolder(cleaned),
		Content: written.Content,
		Size:    written.Size,
		ModTime: written.ModTime,
	}, nil
}

// normalizeContextPath accepts a home-relative path and limits it to the core
// allowlist or any .md file under memory/.
func normalizeContextPath(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	rel = strings.TrimPrefix(rel, "/")
	rel = strings.TrimPrefix(rel, "home/")
	if rel == "" {
		return "", fmt.Errorf("%w: path is required", ErrInvalidPath)
	}
	if strings.ContainsAny(rel, "\\:\x00") {
		return "", fmt.Errorf("%w: path contains unsupported characters", ErrInvalidPath)
	}

	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: path escapes the home directory", ErrInvalidPath)
	}
	if !strings.EqualFold(path.Ext(cleaned), ".md") {
		return "", fmt.Errorf("%w: only .md files are supported", ErrInvalidPath)
	}

	if strings.Contains(cleaned, "/") {
		if !strings.HasPrefix(cleaned, "memory/") {
			return "", fmt.Errorf("%w: only core context files or files under memory/ are supported", ErrInvalidPath)
		}
		return cleaned, nil
	}

	if !isCoreContextFile(cleaned) {
		return "", fmt.Errorf("%w: %s is not a supported context file (allowed: %s)", ErrInvalidPath, cleaned, strings.Join(coreContextFiles, ", "))
	}
	return cleaned, nil
}

func isCoreContextFile(name string) bool {
	for _, candidate := range coreContextFiles {
		if name == candidate {
			return true
		}
	}
	return false
}

func contextFolder(cleaned string) string {
	if strings.HasPrefix(cleaned, "memory/") {
		return "memory"
	}
	return "root"
}

// resolve maps a virtual path (/home, /user, /skills, /jobs) to a filesystem
// path and rejects traversal, other agents, and symlink escapes.
func (s *FileService) resolve(agentName, virtualPath string) (string, string, agentRoot, error) {
	return s.resolveWithProject(agentName, virtualPath, "")
}

func (s *FileService) resolveWithProject(agentName, virtualPath, projectRoot string) (string, string, agentRoot, error) {
	if err := agentdirValidateAgent(agentName); err != nil {
		return "", "", agentRoot{}, err
	}

	roots, err := s.roots(agentName)
	if err != nil {
		return "", "", agentRoot{}, err
	}
	if trimmedProject := strings.TrimSpace(projectRoot); trimmedProject != "" {
		roots = append(roots, agentRoot{virtual: "/project", abs: trimmedProject})
	}

	if strings.ContainsRune(virtualPath, '\x00') {
		return "", "", agentRoot{}, fmt.Errorf("%w: path contains NUL byte", ErrInvalidPath)
	}
	if virtualPath == "" {
		virtualPath = "/home"
	}
	if !strings.HasPrefix(virtualPath, "/") {
		virtualPath = "/home/" + virtualPath
	}
	cleaned := path.Clean(virtualPath)
	if cleaned == "/" {
		return "", "", agentRoot{}, fmt.Errorf("%w: choose /home, /user, /skills, or /jobs", ErrInvalidPath)
	}

	for _, root := range roots {
		if cleaned != root.virtual && !strings.HasPrefix(cleaned, root.virtual+"/") {
			continue
		}
		rel := strings.TrimPrefix(cleaned, root.virtual)
		abs := filepath.Join(root.abs, filepath.FromSlash(rel))
		if err := ensureSymlinksInside(root.abs, abs); err != nil {
			return "", "", agentRoot{}, err
		}
		return abs, cleaned, root, nil
	}

	return "", "", agentRoot{}, fmt.Errorf("%w: path must start with /home, /user, /skills, /jobs, or /project", ErrInvalidPath)
}

func (s *FileService) roots(agentName string) ([]agentRoot, error) {
	if err := agentdirValidateAgent(agentName); err != nil {
		return nil, err
	}

	home, err := agentdir.Home(agentName)
	if err != nil {
		return nil, err
	}
	user, err := agentdir.UserDir(agentName)
	if err != nil {
		return nil, err
	}
	skills, err := agentdir.SkillsDir(agentName)
	if err != nil {
		return nil, err
	}
	jobs, err := agentdir.JobsDir(agentName)
	if err != nil {
		return nil, err
	}

	return []agentRoot{
		{virtual: "/home", abs: home},
		{virtual: "/user", abs: user},
		{virtual: "/skills", abs: skills},
		{virtual: "/jobs", abs: jobs},
	}, nil
}

func isRootPath(virtual string) bool {
	return virtual == "/home" || virtual == "/user" || virtual == "/skills" || virtual == "/jobs" || virtual == "/project"
}

// isProtectedGitPath blocks mutating .git metadata inside an attached /project
// root (preventing tampering with .git/hooks or .git/config via file edits).
func isProtectedGitPath(virtual string) bool {
	if virtual != "/project" && !strings.HasPrefix(virtual, "/project/") {
		return false
	}
	rel := strings.TrimPrefix(virtual, "/project/")
	for _, part := range strings.Split(rel, "/") {
		if part == ".git" {
			return true
		}
	}
	return false
}

func looksBinary(data []byte) bool {
	limit := len(data)
	if limit > 8000 {
		limit = 8000
	}
	for _, b := range data[:limit] {
		if b == 0 {
			return true
		}
	}
	return false
}

// ensureSymlinksInside rejects symlinks that resolve outside the root. For
// paths that do not exist yet, the nearest existing ancestor is checked. Both
// sides are canonicalized first so macOS roots like /var/folders/... (which
// resolve to /private/var/folders/...) compare consistently.
func ensureSymlinksInside(root, abs string) error {
	if !isWithin(canonicalPath(root), canonicalPath(abs)) {
		return fmt.Errorf("%w: symlink escapes the agent root", ErrInvalidPath)
	}
	return nil
}

// canonicalPath resolves symlinks in the longest existing prefix of path and
// re-appends the missing components, so paths that do not exist yet still
// compare against existing ones correctly.
func canonicalPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	abs = filepath.Clean(abs)

	current := abs
	missing := make([]string, 0, 4)
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			if len(missing) == 0 {
				return resolved
			}
			return filepath.Join(append([]string{resolved}, missing...)...)
		}
		if !os.IsNotExist(err) {
			return abs
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs
		}
		missing = append([]string{filepath.Base(current)}, missing...)
		current = parent
	}
}

func isWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

func agentdirValidateAgent(name string) error {
	if err := agentdir.ValidateName(name); err != nil {
		return ErrAgentNotFound
	}
	if !agentdir.AgentInitialized(name) {
		return ErrAgentNotFound
	}
	return nil
}
