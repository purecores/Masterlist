package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"
)

const (
	pdfIndexVersion = 2
	maxPDFFiles     = 200000
)

type PDFFile struct {
	Name     string `json:"name"`
	FullPath string `json:"full_path"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"mod_time"`
	Dir      string `json:"dir"`
	Root     string `json:"root"`
}

type DirScanResult struct {
	ConfiguredPath string `json:"configured_path"`
	ResolvedPath   string `json:"resolved_path"`
	Exists         bool   `json:"exists"`
	Count          int    `json:"count"`
	Error          string `json:"error"`
}

type pdfIndexFile struct {
	Version   int             `json:"version"`
	Paths     []string        `json:"paths"`
	ScannedAt string          `json:"scanned_at"`
	Files     []PDFFile       `json:"files"`
	Status    []DirScanResult `json:"status"`
}

type pdfMatch struct {
	shown  []PDFFile
	hidden int
}

var skippedWalkDirs = map[string]bool{
	"$recycle.bin": true, "system volume information": true, "node_modules": true,
	"__pycache__": true, ".git": true, ".svn": true, ".venv": true, "venv": true,
}

type PDFScanner struct {
	scanMu     sync.Mutex
	mu         sync.RWMutex
	exeDir     string
	indexPath  string
	paths      []string
	files      []PDFFile
	nameLower  []string
	pathLower  []string
	status     []DirScanResult
	scannedAt  time.Time
	fromCache  bool
	haveIndex  bool
	scanning   bool
	grams      map[string][]int32
	gen        uint64
	matchCache map[string]pdfMatch
}

func NewPDFScanner(exeDir string, paths []string) *PDFScanner {
	s := &PDFScanner{
		exeDir: exeDir, indexPath: filepath.Join(exeDir, "data", "pdf-index.json"),
		paths: slices.Clone(paths), matchCache: map[string]pdfMatch{},
	}
	s.loadCache()
	return s
}

func (s *PDFScanner) SetPaths(paths []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	newPaths := slices.Clone(paths)
	if slices.EqualFunc(s.paths, newPaths, strings.EqualFold) {
		return
	}
	s.paths = newPaths
	s.gen++
	s.files, s.nameLower, s.pathLower, s.status, s.grams = nil, nil, nil, nil, nil
	s.matchCache = map[string]pdfMatch{}
	s.haveIndex, s.fromCache = false, false
	go s.loadCache()
}

func (s *PDFScanner) Paths() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.paths)
}
func (s *PDFScanner) Count() int { s.mu.RLock(); defer s.mu.RUnlock(); return len(s.files) }
func (s *PDFScanner) Status() []DirScanResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.status)
}
func (s *PDFScanner) ScannedAt() time.Time            { s.mu.RLock(); defer s.mu.RUnlock(); return s.scannedAt }
func (s *PDFScanner) FromCache() bool                 { s.mu.RLock(); defer s.mu.RUnlock(); return s.fromCache }
func (s *PDFScanner) HasIndex() bool                  { s.mu.RLock(); defer s.mu.RUnlock(); return s.haveIndex }
func (s *PDFScanner) Scanning() bool                  { s.mu.RLock(); defer s.mu.RUnlock(); return s.scanning }
func (s *PDFScanner) resolveScanRoot(p string) string { return resolveConfiguredDir(s.exeDir, p) }

func (s *PDFScanner) SearchPDFs(query string) []PDFFile {
	s.mu.RLock()
	files, names, paths, grams := s.files, s.nameLower, s.pathLower, s.grams
	s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return slices.Clone(files)
	}
	if grams != nil && !strings.ContainsAny(q, `/\`) {
		if cands, ok := trigramCandidates(grams, q); ok {
			matches := make([]PDFFile, 0, min(len(cands), 64))
			for _, id := range cands {
				if strings.Contains(names[id], q) {
					matches = append(matches, files[id])
				}
			}
			if len(matches) > 0 {
				return matches
			}
		}
	}
	matches := make([]PDFFile, 0, 64)
	for i, f := range files {
		if strings.Contains(names[i], q) || (i < len(paths) && strings.Contains(paths[i], q)) {
			matches = append(matches, f)
		}
	}
	return matches
}

func (s *PDFScanner) Scan()                                { _, _, _, _ = s.runScan(false) }
func (s *PDFScanner) SyncFileList() (int, int, int, error) { return s.runScan(true) }

func (s *PDFScanner) runScan(mergeMode bool) (added, removed, kept int, err error) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.mu.Lock()
	if s.scanning {
		s.mu.Unlock()
		return 0, 0, 0, nil
	}
	s.scanning = true
	paths, oldFiles := slices.Clone(s.paths), slices.Clone(s.files)
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.scanning = false; s.mu.Unlock() }()

	oldByRoot := make(map[string][]PDFFile, len(paths))
	for _, f := range oldFiles {
		oldByRoot[f.Root] = append(oldByRoot[f.Root], f)
	}

	type outcome struct {
		st    DirScanResult
		files []PDFFile
	}
	outcomes := make([]outcome, len(paths))
	var wg sync.WaitGroup
	for i, p := range paths {
		if resolved := s.resolveScanRoot(p); resolved != "" {
			wg.Add(1)
			go func(idx int, cfgPath, root string) {
				defer wg.Done()
				rf, exists, werr := walkPDFRoot(root)
				outcomes[idx] = outcome{DirScanResult{cfgPath, root, exists, len(rf), werr}, rf}
			}(i, p, resolved)
		}
	}
	wg.Wait()

	statuses := make([]DirScanResult, 0, len(paths))
	var files []PDFFile
	seenPaths := make(map[string]bool, len(oldFiles))
	succeeded, failures, firstFailure := 0, 0, ""
	for _, o := range outcomes {
		if o.st.ResolvedPath == "" {
			continue
		}
		if o.st.Exists {
			succeeded++
			for _, f := range o.files {
				if k := strings.ToLower(f.FullPath); !seenPaths[k] {
					seenPaths[k] = true
					files = append(files, f)
				}
			}
			statuses = append(statuses, o.st)
			continue
		}
		failures++
		if firstFailure == "" {
			firstFailure = o.st.ResolvedPath
		}
		if cached := oldByRoot[o.st.ResolvedPath]; len(cached) > 0 {
			note := "网络或磁盘不可用，保留上次索引中的条目"
			if mergeMode {
				note, o.st.Exists = "不可访问，已沿用上次索引", true
			}
			if o.st.Error != "" {
				o.st.Error += "；" + note
			} else {
				o.st.Error = note
			}
			o.st.Count = len(cached)
			for _, f := range cached {
				if k := strings.ToLower(f.FullPath); !seenPaths[k] {
					seenPaths[k] = true
					files = append(files, f)
					kept++
				}
			}
		}
		statuses = append(statuses, o.st)
	}
	if succeeded == 0 && len(oldFiles) > 0 {
		s.mu.Lock()
		s.status = statuses
		s.mu.Unlock()
		if mergeMode && failures == len(paths) {
			return 0, 0, len(oldFiles), fmt.Errorf("所有数据手册根目录都不可访问（%s），已保留全部缓存条目", firstFailure)
		}
		return 0, 0, kept, nil
	}

	files = dedupePDFIndex(files)
	sortPDFFilesByTimeDesc(files)
	lower, pLower := lowerNamesAndPaths(files)
	grams := buildTrigramIndex(lower)
	added, removed = diffPDFFiles(oldFiles, files)

	now := time.Now()
	s.mu.Lock()
	s.files, s.nameLower, s.pathLower, s.status = files, lower, pLower, statuses
	s.scannedAt, s.fromCache, s.haveIndex, s.grams = now, false, true, grams
	s.gen++
	s.matchCache = map[string]pdfMatch{}
	s.mu.Unlock()
	s.saveCache(paths, now, files, statuses)
	return added, removed, kept, nil
}

func walkPDFRoot(root string) ([]PDFFile, bool, string) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, false, ""
	}
	var files []PDFFile
	errCount, firstErr := 0, ""
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			errCount++
			if firstErr == "" {
				firstErr = err.Error()
			}
			return nil
		}
		if d.IsDir() {
			if skippedWalkDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".pdf") {
			return nil
		}
		var sz, mt int64
		if fi, err := d.Info(); err == nil && !fi.IsDir() {
			sz, mt = fi.Size(), fi.ModTime().UnixNano()
		}
		files = append(files, PDFFile{Name: d.Name(), FullPath: p, Size: sz, ModTime: mt, Dir: filepath.Dir(p), Root: root})
		if len(files) >= maxPDFFiles {
			return errors.New("手册文件数量超过索引上限")
		}
		return nil
	})
	if walkErr != nil && firstErr == "" {
		firstErr = walkErr.Error()
	}
	note := ""
	if errCount > 0 || (walkErr != nil && firstErr != "") {
		note = fmt.Sprintf("%d 个子目录无法访问（网络波动或权限限制）", max(errCount, 1))
		if firstErr != "" {
			note += "：" + firstErr
		}
	}
	return files, true, note
}

func dedupePDFIndex(files []PDFFile) []PDFFile {
	seen := make(map[string]bool, len(files))
	out := files[:0]
	for _, f := range files {
		if f.Size > 0 {
			k := strings.ToLower(f.Name) + "\x00" + strconv.FormatInt(f.Size, 10)
			if seen[k] {
				continue
			}
			seen[k] = true
		}
		out = append(out, f)
	}
	return out
}

func sortPDFFilesByTimeDesc(files []PDFFile) {
	slices.SortFunc(files, func(a, b PDFFile) int {
		if a.ModTime != b.ModTime {
			if a.ModTime > b.ModTime {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.FullPath, b.FullPath)
	})
}

func lowerNames(files []PDFFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = strings.ToLower(f.Name)
	}
	return out
}

func lowerNamesAndPaths(files []PDFFile) ([]string, []string) {
	names, paths := make([]string, len(files)), make([]string, len(files))
	for i, f := range files {
		names[i], paths[i] = strings.ToLower(f.Name), strings.ToLower(f.FullPath)
	}
	return names, paths
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func buildTrigramIndex(names []string) map[string][]int32 { return buildTrigramIndexLimit(names, 96) }

func buildTrigramIndexLimit(names []string, limit int) map[string][]int32 {
	grams := make(map[string][]int32, len(names)*4)
	seen := make(map[string]int32, 96)
	for i, name := range names {
		if limit > 0 && len(name) > limit {
			name = name[:limit]
		}
		id := int32(i + 1)
		if isASCII(name) {
			for j := 0; j+3 <= len(name); j++ {
				g := name[j : j+3]
				if seen[g] != id {
					seen[g] = id
					grams[g] = append(grams[g], int32(i))
				}
			}
			continue
		}
		r := []rune(name)
		for j := 0; j+3 <= len(r); j++ {
			g := string(r[j : j+3])
			if seen[g] != id {
				seen[g] = id
				grams[g] = append(grams[g], int32(i))
			}
		}
	}
	return grams
}

// trigramCandidates picks the rarest trigram in q (and intersects with the 2nd
// rarest when >16 candidates) with zero allocations for ASCII queries.
func trigramCandidates(grams map[string][]int32, q string) ([]int32, bool) {
	var best, second []int32
	check := func(g string) bool {
		ids := grams[g]
		if len(ids) == 0 {
			best = nil
			return false
		}
		if best == nil || len(ids) < len(best) {
			second, best = best, ids
		} else if second == nil || len(ids) < len(second) {
			second = ids
		}
		return true
	}
	if isASCII(q) {
		if len(q) < 3 {
			return nil, false
		}
		for j := 0; j+3 <= len(q); j++ {
			if !check(q[j : j+3]) {
				return nil, true
			}
		}
	} else {
		r := []rune(q)
		if len(r) < 3 {
			return nil, false
		}
		for j := 0; j+3 <= len(r); j++ {
			if !check(string(r[j : j+3])) {
				return nil, true
			}
		}
	}
	if len(best) <= 16 || second == nil {
		return best, true
	}
	out := make([]int32, 0, min(len(best), 32))
	for i, j := 0, 0; i < len(best) && j < len(second); {
		if best[i] == second[j] {
			out = append(out, best[i])
			i++
			j++
		} else if best[i] < second[j] {
			i++
		} else {
			j++
		}
	}
	return out, true
}

func (s *PDFScanner) lookupBHS(bhs string) pdfMatch {
	key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(bhs), " ", ""))
	if len(key) < 3 || (!isASCII(key) && len([]rune(key)) < 3) {
		return pdfMatch{}
	}
	s.mu.RLock()
	if cached, ok := s.matchCache[key]; ok {
		s.mu.RUnlock()
		return cached
	}
	files, names, grams, gen := s.files, s.nameLower, s.grams, s.gen
	s.mu.RUnlock()

	var matches []PDFFile
	if grams != nil {
		if cands, ok := trigramCandidates(grams, key); ok {
			for _, id := range cands {
				if int(id) < len(files) && strings.Contains(names[id], key) {
					matches = append(matches, files[id])
				}
			}
		}
	} else {
		for i, f := range files {
			if strings.Contains(names[i], key) {
				matches = append(matches, f)
			}
		}
	}

	total := len(matches)
	if total > 1 {
		p1, p2, p3 := key+"_", key+".", key+"-"
		slices.SortStableFunc(matches, func(a, b PDFFile) int {
			// Newest PDFs first (descending modification time at 1-second granularity so
			// same-second tie-breaks still prefer exact BHS prefix matches).
			as, bs := a.ModTime/int64(time.Second), b.ModTime/int64(time.Second)
			if as != bs {
				if as > bs {
					return -1
				}
				return 1
			}
			al, bl := strings.ToLower(a.Name), strings.ToLower(b.Name)
			ap := strings.HasPrefix(al, p1) || strings.HasPrefix(al, p2) || strings.HasPrefix(al, p3)
			bp := strings.HasPrefix(bl, p1) || strings.HasPrefix(bl, p2) || strings.HasPrefix(bl, p3)
			if ap != bp {
				if ap {
					return -1
				}
				return 1
			}
			if a.ModTime != b.ModTime {
				if a.ModTime > b.ModTime {
					return -1
				}
				return 1
			}
			return strings.Compare(al, bl)
		})
		seenSizes := make(map[int64]bool, len(matches))
		out := matches[:0]
		for _, f := range matches {
			if f.Size > 0 {
				if seenSizes[f.Size] {
					continue
				}
				seenSizes[f.Size] = true
			}
			out = append(out, f)
		}
		matches = out
	}

	res := pdfMatch{shown: matches, hidden: max(total-len(matches), 0)}
	s.mu.Lock()
	if s.gen == gen {
		if len(s.matchCache) > 4096 {
			s.matchCache = map[string]pdfMatch{}
		}
		s.matchCache[key] = res
	}
	s.mu.Unlock()
	return res
}

func (s *PDFScanner) FindForBHS(bhs string) []PDFFile  { return s.lookupBHS(bhs).shown }
func (s *PDFScanner) HasMatch(bhs string) bool         { return len(s.lookupBHS(bhs).shown) > 0 }
func (s *PDFScanner) DedupedGroupCount(bhs string) int { return s.lookupBHS(bhs).hidden }

func (s *PDFScanner) loadCache() {
	s.mu.RLock()
	indexPath, paths := s.indexPath, slices.Clone(s.paths)
	s.mu.RUnlock()
	if len(paths) == 0 {
		return
	}
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return
	}
	var idx pdfIndexFile
	if json.Unmarshal(data, &idx) != nil || idx.Version != pdfIndexVersion || !slices.EqualFunc(idx.Paths, paths, strings.EqualFold) {
		return
	}
	for i := range idx.Files {
		if idx.Files[i].FullPath == "" {
			return
		}
	}
	sortPDFFilesByTimeDesc(idx.Files)
	lower, pLower := lowerNamesAndPaths(idx.Files)
	grams := buildTrigramIndex(lower)
	ts, _ := time.Parse(time.RFC3339, idx.ScannedAt)

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.files) > 0 || s.scanning {
		return
	}
	s.files, s.nameLower, s.pathLower, s.status = idx.Files, lower, pLower, idx.Status
	if len(s.status) == 0 {
		for _, p := range paths {
			s.status = append(s.status, DirScanResult{p, p, true, len(idx.Files), ""})
		}
	}
	s.scannedAt, s.fromCache, s.haveIndex, s.grams = ts, true, true, grams
	s.gen++
	s.matchCache = map[string]pdfMatch{}
}

func (s *PDFScanner) saveCache(paths []string, at time.Time, files []PDFFile, status []DirScanResult) {
	data, err := json.Marshal(pdfIndexFile{pdfIndexVersion, paths, at.Format(time.RFC3339), files, status})
	if err != nil || os.MkdirAll(filepath.Dir(s.indexPath), 0o755) != nil {
		return
	}
	tmp := s.indexPath + ".tmp"
	if os.WriteFile(tmp, data, 0o666) == nil && os.Rename(tmp, s.indexPath) != nil {
		_ = os.Remove(s.indexPath)
		_ = os.Rename(tmp, s.indexPath)
	}
}

func diffPDFFiles(before, after []PDFFile) (added, removed int) {
	seenAfter := make(map[string]bool, len(after))
	for _, f := range after {
		seenAfter[strings.ToLower(f.FullPath)] = true
	}
	seenBefore := make(map[string]bool, len(before))
	for _, f := range before {
		k := strings.ToLower(f.FullPath)
		seenBefore[k] = true
		if !seenAfter[k] {
			removed++
		}
	}
	for _, f := range after {
		if !seenBefore[strings.ToLower(f.FullPath)] {
			added++
		}
	}
	return
}

func formatFileSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(1024), 0
	for n := bytes / 1024; n >= 1024; n /= 1024 {
		div *= 1024
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func formatModTime(mod int64) string {
	if mod <= 0 {
		return "-"
	}
	return time.Unix(0, mod).Format("2006.01.02 15:04")
}

func (a *app) OpenDatasheetPDF(path string) error {
	if !a.cfg.ReadOnlyPDF {
		return mygo.Shell.OpenPath(path)
	}
	if !fileExists(path) {
		return errors.New("PDF 路径无效")
	}
	copied, err := copyReadOnlyPDF(a.exeDir, path)
	if err != nil {
		return fmt.Errorf("创建只读副本失败: %w", err)
	}
	go cleanupReadOnlyCopies(filepath.Dir(copied), 14*24*time.Hour)
	if reader := cleanPDFReaderArgument(a.cfg.PDFReaderPath); reader != "" {
		args := []string{copied}
		if strings.EqualFold(filepath.Base(reader), "sumatrapdf.exe") {
			args = []string{"-restrict", "-ro", copied}
		}
		if err := startDetached(reader, args); err != nil {
			return fmt.Errorf("用配置的只读阅读器打开失败: %w", err)
		}
		return nil
	}
	for _, p := range readerCandidates("") {
		if strings.EqualFold(filepath.Base(p), "SumatraPDF.exe") && fileExists(p) && startDetached(p, []string{"-restrict", "-ro", copied}) == nil {
			return nil
		}
	}
	return mygo.Shell.OpenPath(copied)
}

func startDetached(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func copyReadOnlyPDF(exeDir, src string) (string, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", src, fi.Size(), fi.ModTime().UnixNano())))
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	if len(base) > 80 {
		base = base[:80]
	}
	dir := filepath.Join(exeDir, "cache", "readonly")
	dst := filepath.Join(dir, sanitizeFileName(base+" (只读 "+hex.EncodeToString(sum[:8])+").pdf"))
	if out, err := os.Stat(dst); err == nil && out.Size() == fi.Size() {
		return dst, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := copyFileAtomic(src, dst); err != nil {
		return "", err
	}
	_ = os.Chmod(dst, 0o444)
	return dst, nil
}

func cleanupReadOnlyCopies(dir string, age time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-age)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".pdf") {
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				p := filepath.Join(dir, e.Name())
				_ = os.Chmod(p, 0o666)
				_ = os.Remove(p)
			}
		}
	}
}

func revealPDF(path string) { mygo.Shell.ShowItemInFolder(path) }
