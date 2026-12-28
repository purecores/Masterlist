package main

import (
	"runtime"
	"runtime/debug"
	"strings"
	"unicode"
	"unicode/utf8"
)

// stringInterner deduplicates repeated short strings during bulk DB/PDF loads,
// and is discarded immediately afterward so the intern table itself takes 0 bytes at steady state.
type stringInterner struct {
	m map[string]string
}

func newStringInterner(hint int) *stringInterner {
	return &stringInterner{m: make(map[string]string, hint)}
}

func (si *stringInterner) Intern(s string) string {
	if s == "" {
		return ""
	}
	if v, ok := si.m[s]; ok {
		return v
	}
	// Clone into exact-sized string so we never pin a large SQLite/JSON backing buffer.
	cloned := strings.Clone(s)
	si.m[cloned] = cloned
	return cloned
}

// cloneStr detaches a non-empty string from any larger temporary buffer.
func cloneStr(s string) string {
	if s == "" {
		return ""
	}
	return strings.Clone(s)
}

func asciiLowerByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// foldEqual reports whether s equals lowerTarget (which is already lowercased),
// allocating 0 bytes for ASCII strings.
func foldEqual(s, lowerTarget string) bool {
	if len(s) == 0 {
		return len(lowerTarget) == 0
	}
	if len(s) == len(lowerTarget) && isASCII(s) && isASCII(lowerTarget) {
		for i := range len(s) {
			if asciiLowerByte(s[i]) != lowerTarget[i] {
				return false
			}
		}
		return true
	}
	return strings.EqualFold(s, lowerTarget)
}

// foldHasPrefix reports whether s starts with lowerTarget (already lowercased),
// allocating 0 bytes for ASCII strings.
func foldHasPrefix(s, lowerTarget string) bool {
	if len(lowerTarget) == 0 {
		return true
	}
	if len(s) < len(lowerTarget) {
		return false
	}
	if isASCII(lowerTarget) {
		for i := range len(lowerTarget) {
			if asciiLowerByte(s[i]) != lowerTarget[i] {
				return false
			}
		}
		return true
	}
	if strings.HasPrefix(s, lowerTarget) {
		return true
	}
	// Prefix compare rune-by-rune without allocating a lowercased copy of s.
	si := 0
	for _, tr := range lowerTarget {
		if si >= len(s) {
			return false
		}
		sr, sz := utf8.DecodeRuneInString(s[si:])
		if unicode.ToLower(sr) != tr {
			return false
		}
		si += sz
	}
	return true
}

func hasASCIIAlpha(s string) bool {
	for i := range len(s) {
		b := s[i]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') {
			return true
		}
	}
	return false
}

// foldContains reports whether s contains lowerTarget (already lowercased),
// allocating 0 bytes on the hot path.
func foldContains(s, lowerTarget string) bool {
	n := len(lowerTarget)
	if n == 0 {
		return true
	}
	if len(s) < n {
		return false
	}
	if !isASCII(lowerTarget) {
		if strings.Contains(s, lowerTarget) {
			return true
		}
		// Pure CJK / digit / punctuation targets have no ASCII case variants — skip ToLower allocation!
		if !hasASCIIAlpha(lowerTarget) {
			return false
		}
		return strings.Contains(strings.ToLower(s), lowerTarget)
	}
	first := lowerTarget[0]
	limit := len(s) - n
	for i := 0; i <= limit; i++ {
		if asciiLowerByte(s[i]) != first {
			continue
		}
		ok := true
		for j := 1; j < n; j++ {
			if asciiLowerByte(s[i+j]) != lowerTarget[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func isAlnumSep(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '-' || r == '_' || r == '/' || r == '.' || r == ','
}

func isAlnumKeptRune(r rune) bool {
	if r < 0x80 {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}
	return !isAlnumSep(r)
}

func nextAlnumRune(s string, idx int) (r rune, next int, ok bool) {
	for idx < len(s) {
		b := s[idx]
		if b < 0x80 {
			idx++
			if b >= 'A' && b <= 'Z' {
				return rune(b + ('a' - 'A')), idx, true
			}
			if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
				return rune(b), idx, true
			}
			continue
		}
		rr, sz := utf8.DecodeRuneInString(s[idx:])
		idx += sz
		if !isAlnumSep(rr) {
			return unicode.ToLower(rr), idx, true
		}
	}
	return 0, idx, false
}

// alnumEqual checks if normalizeAlnum(s) == normTarget without allocating.
func alnumEqual(s, normTarget string) bool {
	if normTarget == "" {
		_, _, ok := nextAlnumRune(s, 0)
		return !ok
	}
	si := 0
	for _, tr := range normTarget {
		sr, next, ok := nextAlnumRune(s, si)
		if !ok || sr != tr {
			return false
		}
		si = next
	}
	_, _, more := nextAlnumRune(s, si)
	return !more
}

// alnumHasPrefix checks if normalizeAlnum(s) starts with normTarget without allocating.
func alnumHasPrefix(s, normTarget string) bool {
	if normTarget == "" {
		return true
	}
	si := 0
	for _, tr := range normTarget {
		sr, next, ok := nextAlnumRune(s, si)
		if !ok || sr != tr {
			return false
		}
		si = next
	}
	return true
}

// alnumContains checks if normalizeAlnum(s) contains normTarget without allocating.
func alnumContains(s, normTarget string) bool {
	if normTarget == "" {
		return true
	}
	if len(s) < len(normTarget) {
		return false
	}
	first, firstSz := utf8.DecodeRuneInString(normTarget)
	rest := normTarget[firstSz:]
	si := 0
	for {
		sr, next, ok := nextAlnumRune(s, si)
		if !ok {
			return false
		}
		si = next
		if sr != first {
			continue
		}
		ci := next
		matched := true
		for _, tr := range rest {
			cr, cnext, cok := nextAlnumRune(s, ci)
			if !cok || cr != tr {
				matched = false
				break
			}
			ci = cnext
		}
		if matched {
			return true
		}
	}
}

// alnumSubseq checks if normTarget is a subsequence of normalizeAlnum(s) without allocating.
func alnumSubseq(normTarget, s string) bool {
	if normTarget == "" {
		return true
	}
	if len(s) < len(normTarget) {
		return false
	}
	si := 0
	for _, tr := range normTarget {
		found := false
		for {
			sr, next, ok := nextAlnumRune(s, si)
			if !ok {
				return false
			}
			si = next
			if sr == tr {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// scanASCIIWordsFuzzy evaluates Damerau-Levenshtein distance of normTarget against every
// >=3-char ASCII alphanumeric token in s with 0 heap allocations.
func scanASCIIWordsFuzzy(s, normTarget string, maxDist int, bestScore int, bestWord string) (int, string) {
	if s == "" || normTarget == "" {
		return bestScore, bestWord
	}
	var buf [64]byte
	start := -1
	checkWord := func(end int) bool {
		wlen := end - start
		if wlen < 3 || wlen > len(buf) {
			return false
		}
		diff := wlen - len(normTarget)
		if diff < -maxDist || diff > maxDist {
			return false
		}
		for k := range wlen {
			buf[k] = asciiLowerByte(s[start+k])
		}
		w := string(buf[:wlen]) // compiler stack-allocates when only compared, cloned only if winner
		if d := damerauLevenshtein(normTarget, w, maxDist); d <= maxDist {
			if sc := 180 - d*40; sc > bestScore {
				bestScore = sc
				bestWord = strings.Clone(w)
			}
			if d == 1 {
				return true
			}
		}
		return false
	}
	for i := range len(s) {
		b := s[i]
		alnum := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
		if alnum {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			if checkWord(i) {
				return bestScore, bestWord
			}
			start = -1
		}
	}
	if start >= 0 {
		checkWord(len(s))
	}
	return bestScore, bestWord
}

// compareFold performs zero-allocation ASCII-fast case-insensitive comparison.
func compareFold(a, b string) int {
	n := min(len(a), len(b))
	for i := range n {
		ba, bb := a[i], b[i]
		if ba >= 0x80 || bb >= 0x80 {
			return strings.Compare(strings.ToLower(a), strings.ToLower(b))
		}
		la, lb := asciiLowerByte(ba), asciiLowerByte(bb)
		if la != lb {
			if la < lb {
				return -1
			}
			return 1
		}
	}
	return len(a) - len(b)
}

// compareNaturalBHSFold compares BHS part numbers naturally and case-insensitively with 0 allocations.
func compareNaturalBHSFold(a, b string) int {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		da := a[ia] >= '0' && a[ia] <= '9'
		db := b[ib] >= '0' && b[ib] <= '9'
		if da && db {
			ea, eb := ia, ib
			for ea < len(a) && a[ea] >= '0' && a[ea] <= '9' {
				ea++
			}
			for eb < len(b) && b[eb] >= '0' && b[eb] <= '9' {
				eb++
			}
			sa, sb := strings.TrimLeft(a[ia:ea], "0"), strings.TrimLeft(b[ib:eb], "0")
			if len(sa) != len(sb) {
				if len(sa) < len(sb) {
					return -1
				}
				return 1
			}
			if c := strings.Compare(sa, sb); c != 0 {
				return c
			}
			ia, ib = ea, eb
			continue
		}
		la, lb := asciiLowerByte(a[ia]), asciiLowerByte(b[ib])
		if la != lb {
			if la < lb {
				return -1
			}
			return 1
		}
		ia++
		ib++
	}
	return len(a) - len(b)
}

// trimProcessMemory returns freed Go heap spans and cold OS working-set pages back to the OS.
func trimProcessMemory() {
	runtime.GC()
	debug.FreeOSMemory()
	osTrimWorkingSet()
}
