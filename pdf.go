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

// PDFSyncReport records a full or incremental (NEW PARTS) PDF synchronization run
// so the UI can display newly added, updated, and removed PDFs intuitively.
type PDFSyncReport struct {
	Mode           string            `json:"mode"` // "full" | "new_parts"
	SyncedAt       time.Time         `json:"synced_at"`
	Duration       time.Duration     `json:"duration"`
	TotalCount     int               `json:"total_count"`
	Added          []PDFFile         `json:"added"`
	Updated        []PDFFile         `json:"updated"`
	Removed        []PDFFile         `json:"removed"`
	MatchedNewBHS  map[string]string `json:"matched_new_bhs,omitempty"` // lower(FullPath) -> matched BHSNo
	KeptCount      int               `json:"kept_count"`
	DirStatuses    []DirScanResult   `json:"dir_statuses"`
	Error          string            `json:"error,omitempty"`
	SummaryMessage string            `json:"summary_message"`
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

// flatTrigramIndex is a zero-pointer compressed-sparse-row (CSR) ASCII trigram index.
// Compared to map[string][]int32 it uses ~15x less RAM, 3 total allocations, and 0 GC pointer scans.
type flatTrigramIndex struct {
	keys     []uint32 // sorted packed 3-byte ASCII trigrams: b0<<16 | b1<<8 | b2
	offsets  []int32  // len(keys)+1; postings for keys[i] are postings[offsets[i]:offsets[i+1]]
	postings []int32  // sorted file indices per trigram
}

func packASCII3(a, b, c byte) uint32 {
	return uint32(asciiLowerByte(a))<<16 | uint32(asciiLowerByte(b))<<8 | uint32(asciiLowerByte(c))
}

func buildFlatPDFIndex(files []PDFFile) flatTrigramIndex {
	if len(files) == 0 {
		return flatTrigramIndex{}
	}
	type pair struct {
		key uint32
		id  int32
	}
	pairs := make([]pair, 0, len(files)*16)
	var seen [96]uint32
	for i, f := range files {
		name := f.Name
		if len(name) > 96 {
			name = name[:96]
		}
		nSeen := 0
		for j := 0; j+3 <= len(name); j++ {
			b0, b1, b2 := name[j], name[j+1], name[j+2]
			if b0 >= 0x80 || b1 >= 0x80 || b2 >= 0x80 {
				continue
			}
			k := packASCII3(b0, b1, b2)
			dup := false
			for s := range nSeen {
				if seen[s] == k {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			if nSeen < len(seen) {
				seen[nSeen] = k
				nSeen++
			}
			pairs = append(pairs, pair{key: k, id: int32(i)})
		}
	}
	if len(pairs) == 0 {
		return flatTrigramIndex{}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		if a.key != b.key {
			if a.key < b.key {
				return -1
			}
			return 1
		}
		return int(a.id - b.id)
	})
	// Count unique keys and deduplicated postings.
	uniqKeys := 1
	uniqPairs := 1
	for i := 1; i < len(pairs); i++ {
		if pairs[i].key != pairs[i-1].key {
			uniqKeys++
			uniqPairs++
		} else if pairs[i].id != pairs[i-1].id {
			uniqPairs++
		}
	}
	keys := make([]uint32, 0, uniqKeys)
	offsets := make([]int32, 0, uniqKeys+1)
	postings := make([]int32, 0, uniqPairs)
	keys = append(keys, pairs[0].key)
	offsets = append(offsets, 0)
	postings = append(postings, pairs[0].id)
	for i := 1; i < len(pairs); i++ {
		if pairs[i].key != pairs[i-1].key {
			offsets = append(offsets, int32(len(postings)))
			keys = append(keys, pairs[i].key)
			postings = append(postings, pairs[i].id)
		} else if pairs[i].id != pairs[i-1].id {
			postings = append(postings, pairs[i].id)
		}
	}
	offsets = append(offsets, int32(len(postings)))
	return flatTrigramIndex{keys: keys, offsets: offsets, postings: postings}
}

func (idx *flatTrigramIndex) lookup(key uint32) []int32 {
	i, ok := slices.BinarySearch(idx.keys, key)
	if !ok {
		return nil
	}
	return idx.postings[idx.offsets[i]:idx.offsets[i+1]]
}

func (idx *flatTrigramIndex) candidates(q string) ([]int32, bool) {
	if len(idx.keys) == 0 || len(q) < 3 || !isASCII(q) {
		return nil, false
	}
	var best, second []int32
	for j := 0; j+3 <= len(q); j++ {
		ids := idx.lookup(packASCII3(q[j], q[j+1], q[j+2]))
		if len(ids) == 0 {
			return nil, true
		}
		if best == nil || len(ids) < len(best) {
			second, best = best, ids
		} else if second == nil || len(ids) < len(second) {
			second = ids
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

func internPDFFiles(files []PDFFile) {
	intern := newStringInterner(128)
	for i := range files {
		files[i].Dir = intern.Intern(files[i].Dir)
		files[i].Root = intern.Intern(files[i].Root)
	}
}

type PDFScanner struct {
	scanMu     sync.Mutex
	mu         sync.RWMutex
	exeDir     string
	indexPath  string
	paths      []string
	files      []PDFFile
	status     []DirScanResult
	scannedAt  time.Time
	fromCache  bool
	haveIndex  bool
	scanning   bool
	idx        flatTrigramIndex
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

func (s *PDFScanner) rebuildIndexLocked() {
	internPDFFiles(s.files)
	s.idx = buildFlatPDFIndex(s.files)
	s.gen++
	s.matchCache = map[string]pdfMatch{}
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
	s.files, s.status, s.idx = nil, nil, flatTrigramIndex{}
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
	files, idx := s.files, s.idx
	s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return slices.Clone(files)
	}
	if !strings.ContainsAny(q, `/\`) {
		if cands, ok := idx.candidates(q); ok {
			matches := make([]PDFFile, 0, min(len(cands), 64))
			for _, id := range cands {
				if foldContains(files[id].Name, q) {
					matches = append(matches, files[id])
				}
			}
			if len(matches) > 0 {
				return matches
			}
		}
	}
	matches := make([]PDFFile, 0, 64)
	for _, f := range files {
		if foldContains(f.Name, q) || foldContains(f.FullPath, q) {
			matches = append(matches, f)
		}
	}
	return matches
}

func (s *PDFScanner) Scan() { _, _ = s.SyncWithReport(false) }
func (s *PDFScanner) SyncFileList() (int, int, int, error) {
	rep, err := s.SyncWithReport(true)
	if rep == nil {
		return 0, 0, 0, err
	}
	return len(rep.Added), len(rep.Removed), rep.KeptCount, err
}

func (s *PDFScanner) SyncWithReport(mergeMode bool) (*PDFSyncReport, error) {
	start := time.Now()
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.mu.Lock()
	if s.scanning {
		s.mu.Unlock()
		return nil, nil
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
	succeeded, failures, kept, firstFailure := 0, 0, 0, ""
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
		rep := &PDFSyncReport{
			Mode: "full", SyncedAt: time.Now(), Duration: time.Since(start),
			TotalCount: len(oldFiles), KeptCount: len(oldFiles), DirStatuses: statuses,
		}
		if mergeMode && failures == len(paths) {
			err := fmt.Errorf("所有数据手册根目录都不可访问（%s），已保留全部缓存条目", firstFailure)
			rep.Error = err.Error()
			rep.SummaryMessage = rep.Error
			return rep, err
		}
		rep.SummaryMessage = fmt.Sprintf("目录暂不可访问，已保留缓存中的 %s 份 PDF", formatInt(len(oldFiles)))
		return rep, nil
	}

	files = dedupePDFIndex(files)
	sortPDFFilesByTimeDesc(files)
	internPDFFiles(files)
	idx := buildFlatPDFIndex(files)
	added, updated, removed := diffPDFFileLists(oldFiles, files)

	now := time.Now()
	s.mu.Lock()
	s.files, s.status = files, statuses
	s.scannedAt, s.fromCache, s.haveIndex, s.idx = now, false, true, idx
	s.gen++
	s.matchCache = map[string]pdfMatch{}
	s.mu.Unlock()
	s.saveCache(paths, now, files, statuses)

	rep := &PDFSyncReport{
		Mode: "full", SyncedAt: now, Duration: time.Since(start),
		TotalCount: len(files), Added: added, Updated: updated, Removed: removed,
		KeptCount: kept, DirStatuses: statuses,
	}
	rep.SummaryMessage = formatPDFSyncSummary(rep)
	return rep, nil
}

// SyncNewPartsDir incrementally walks only the NEW PARTS folder (fast even on a network drive)
// and merges any newly added or updated PDFs into the live index without resetting the 24h full-sync clock.
func (s *PDFScanner) SyncNewPartsDir(configuredDir string, newBHS []string) (*PDFSyncReport, error) {
	start := time.Now()
	root := s.resolveScanRoot(configuredDir)
	if root == "" {
		return nil, fmt.Errorf("未配置 NEW PARTS 目录")
	}
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.mu.Lock()
	if s.scanning {
		s.mu.Unlock()
		return nil, nil
	}
	s.scanning = true
	paths := slices.Clone(s.paths)
	oldFiles := slices.Clone(s.files)
	oldStatuses := slices.Clone(s.status)
	prevScannedAt := s.scannedAt
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.scanning = false; s.mu.Unlock() }()

	found, exists, walkNote := walkPDFRoot(root)
	st := DirScanResult{ConfiguredPath: configuredDir, ResolvedPath: root, Exists: exists, Count: len(found), Error: walkNote}
	if !exists {
		err := fmt.Errorf("NEW PARTS 目录不可访问：%s", root)
		return &PDFSyncReport{
			Mode: "new_parts", SyncedAt: time.Now(), Duration: time.Since(start),
			TotalCount: len(oldFiles), DirStatuses: []DirScanResult{st}, Error: err.Error(), SummaryMessage: err.Error(),
		}, err
	}

	// Build lookup of existing files by lower(FullPath) so we detect both new and updated PDFs accurately.
	oldByPath := make(map[string]int, len(oldFiles))
	merged := slices.Clone(oldFiles)
	for i, f := range merged {
		oldByPath[strings.ToLower(f.FullPath)] = i
	}

	// Determine the matching configured root if NEW PARTS sits inside an existing Datasheet root
	// so future full-sync fallback caching groups these files under the parent root cleanly.
	parentRoot := root
	for _, p := range paths {
		if rp := s.resolveScanRoot(p); rp != "" && isSubPathFold(root, rp) {
			parentRoot = rp
			break
		}
	}

	var added, updated []PDFFile
	for _, f := range found {
		f.Root = parentRoot
		k := strings.ToLower(f.FullPath)
		if idx, ok := oldByPath[k]; ok {
			prev := merged[idx]
			if prev.Size != f.Size || prev.ModTime != f.ModTime {
				merged[idx] = f
				updated = append(updated, f)
			}
			continue
		}
		oldByPath[k] = len(merged)
		merged = append(merged, f)
		added = append(added, f)
	}
	sortPDFFilesByTimeDesc(added)
	sortPDFFilesByTimeDesc(updated)

	matched := matchNewBHSForPDFs(added, updated, newBHS)

	if len(added) > 0 || len(updated) > 0 {
		merged = dedupePDFIndex(merged)
		sortPDFFilesByTimeDesc(merged)
		internPDFFiles(merged)
		idx := buildFlatPDFIndex(merged)
		saveAt := prevScannedAt
		if saveAt.IsZero() {
			saveAt = time.Now()
		}
		s.mu.Lock()
		s.files = merged
		s.haveIndex, s.idx = true, idx
		if s.scannedAt.IsZero() {
			s.scannedAt = saveAt
		}
		s.gen++
		s.matchCache = map[string]pdfMatch{}
		s.mu.Unlock()
		s.saveCache(paths, saveAt, merged, oldStatuses)
	}

	rep := &PDFSyncReport{
		Mode: "new_parts", SyncedAt: time.Now(), Duration: time.Since(start),
		TotalCount: s.Count(), Added: added, Updated: updated,
		MatchedNewBHS: matched, DirStatuses: []DirScanResult{st},
	}
	rep.SummaryMessage = formatPDFSyncSummary(rep)
	return rep, nil
}

func isSubPathFold(child, parent string) bool {
	c := strings.ToLower(filepath.Clean(child))
	p := strings.ToLower(filepath.Clean(parent))
	if c == p {
		return true
	}
	if !strings.HasSuffix(p, string(filepath.Separator)) {
		p += string(filepath.Separator)
	}
	return strings.HasPrefix(c, p)
}

func matchNewBHSForPDFs(added, updated []PDFFile, newBHS []string) map[string]string {
	if len(newBHS) == 0 {
		return nil
	}
	type bhsKey struct {
		orig  string
		lower string
	}
	keys := make([]bhsKey, 0, len(newBHS))
	for _, b := range newBHS {
		clean := strings.TrimSpace(b)
		low := strings.ToLower(strings.ReplaceAll(clean, " ", ""))
		if len(low) >= 3 {
			keys = append(keys, bhsKey{orig: clean, lower: low})
		}
	}
	if len(keys) == 0 {
		return nil
	}
	out := make(map[string]string)
	check := func(list []PDFFile) {
		for _, f := range list {
			nl := strings.ToLower(f.Name)
			for _, k := range keys {
				if strings.Contains(nl, k.lower) {
					out[strings.ToLower(f.FullPath)] = k.orig
					break
				}
			}
		}
	}
	check(added)
	check(updated)
	return out
}

func formatPDFSyncSummary(r *PDFSyncReport) string {
	prefix := "全量同步完成"
	if r.Mode == "new_parts" {
		prefix = "NEW PARTS 增量同步完成"
	}
	parts := []string{
		fmt.Sprintf("新增 %d 份", len(r.Added)),
		fmt.Sprintf("更新 %d 份", len(r.Updated)),
	}
	if r.Mode == "full" {
		parts = append(parts, fmt.Sprintf("移除 %d 份", len(r.Removed)))
		if r.KeptCount > 0 {
			parts = append(parts, fmt.Sprintf("沿用缓存 %d 份", r.KeptCount))
		}
	}
	return fmt.Sprintf("%s：%s，当前共 %s 份 PDF，用时 %.1f 秒",
		prefix, strings.Join(parts, "，"), formatInt(r.TotalCount), r.Duration.Seconds())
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

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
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
	files, idx, gen := s.files, s.idx, s.gen
	s.mu.RUnlock()

	var matches []PDFFile
	if cands, ok := idx.candidates(key); ok {
		for _, id := range cands {
			if int(id) < len(files) && foldContains(files[id].Name, key) {
				matches = append(matches, files[id])
			}
		}
	} else {
		for _, f := range files {
			if foldContains(f.Name, key) {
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
			ap := foldHasPrefix(a.Name, p1) || foldHasPrefix(a.Name, p2) || foldHasPrefix(a.Name, p3)
			bp := foldHasPrefix(b.Name, p1) || foldHasPrefix(b.Name, p2) || foldHasPrefix(b.Name, p3)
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
			return compareFold(a.Name, b.Name)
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
		if len(s.matchCache) > 256 {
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
	internPDFFiles(idx.Files)
	flatIdx := buildFlatPDFIndex(idx.Files)
	ts, _ := time.Parse(time.RFC3339, idx.ScannedAt)

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.files) > 0 || s.scanning {
		return
	}
	s.files, s.status = idx.Files, idx.Status
	if len(s.status) == 0 {
		for _, p := range paths {
			s.status = append(s.status, DirScanResult{p, p, true, len(idx.Files), ""})
		}
	}
	s.scannedAt, s.fromCache, s.haveIndex, s.idx = ts, true, true, flatIdx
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

func diffPDFFileLists(before, after []PDFFile) (added, updated, removed []PDFFile) {
	beforeMap := make(map[string]PDFFile, len(before))
	for _, f := range before {
		beforeMap[strings.ToLower(f.FullPath)] = f
	}
	afterMap := make(map[string]PDFFile, len(after))
	for _, f := range after {
		k := strings.ToLower(f.FullPath)
		afterMap[k] = f
		if prev, ok := beforeMap[k]; !ok {
			added = append(added, f)
		} else if prev.Size != f.Size || prev.ModTime != f.ModTime {
			updated = append(updated, f)
		}
	}
	for _, f := range before {
		if _, ok := afterMap[strings.ToLower(f.FullPath)]; !ok {
			removed = append(removed, f)
		}
	}
	sortPDFFilesByTimeDesc(added)
	sortPDFFilesByTimeDesc(updated)
	sortPDFFilesByTimeDesc(removed)
	return
}

func diffPDFFiles(before, after []PDFFile) (added, removed int) {
	a, _, r := diffPDFFileLists(before, after)
	return len(a), len(r)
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
