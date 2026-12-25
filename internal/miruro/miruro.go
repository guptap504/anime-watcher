package miruro

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// AnimeItem represents one anime search result or catalog item parsed from miruro.cx or AniList.
type AnimeItem struct {
	ID           string
	AnilistID    string
	MalID        string
	Title        string
	Romaji       string
	Format       string
	Status       string
	Year         uint64
	Score        uint64
	EpCount      uint64
	SubCount     uint64
	DubCount     uint64
	Description  string
	CoverURL     string
	BackdropURL  string
	LogoURL      string
	Genres       []string
	NextAiringEp uint64
	NextAiringAt int64
}

// StreamCandidate is one raw server stream extracted from a miruro.cx watch page.
type StreamCandidate struct {
	Provider string
	Server   string
	URL      string
	Referer  string
	Origin   string
	IsHLS    bool
	Quality  string
	SubURL   string
}

// PlayableStream is a resolved playable stream variant (after optional HLS master playlist parsing).
type PlayableStream struct {
	Label    string
	Height   uint64
	Server   string
	URL      string
	Referer  string
	Origin   string
	IsHLS    bool
	AudioURL string
	SubURL   string
}

// M3u8Variant is one quality entry in an HLS master playlist.
type M3u8Variant struct {
	Label  string
	Height uint64
	URL    string
}

// M3u8Parsed holds parsed HLS master playlist variants and optional separate audio stream URL.
type M3u8Parsed struct {
	Variants []M3u8Variant
	AudioURL string
}

const (
	defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	maxFetchBytes    = 16 * 1024 * 1024
)

// FindCurlExe locates curl-impersonate (preferring curl_firefox135, curl_chrome136) with fallback to curl.
func FindCurlExe() string {
	if runtime.GOOS == "windows" {
		for _, name := range []string{"curl_firefox135.exe", "curl_chrome136.exe", "curl.exe"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
		return `C:\Windows\System32\curl.exe`
	}
	candidates := []string{
		"/opt/homebrew/bin/curl_firefox135",
		"/opt/homebrew/bin/curl_chrome136",
		"/opt/homebrew/bin/curl_chrome116",
		"/usr/local/bin/curl_firefox135",
		"/usr/local/bin/curl_chrome136",
		"/usr/bin/curl_firefox135",
		"/usr/bin/curl_chrome136",
		"/opt/homebrew/opt/curl/bin/curl",
		"/usr/bin/curl",
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p
		}
	}
	for _, name := range []string{"curl_firefox135", "curl_chrome136", "curl"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return "/usr/bin/curl"
}

// Fetch performs an HTTP GET via curl-impersonate to bypass Cloudflare challenges on miruro.cx.
func Fetch(ctx context.Context, targetURL, referer, origin string) ([]byte, int, error) {
	curlBin := FindCurlExe()
	args := []string{
		"-sL",
		"--max-time", "15",
		"-A", defaultUserAgent,
	}
	if referer != "" {
		args = append(args, "-H", "Referer: "+referer)
	}
	if origin != "" {
		args = append(args, "-H", "Origin: "+origin)
	}
	args = append(args, "-w", "\n%{http_code}", targetURL)

	cmd := exec.CommandContext(ctx, curlBin, args...)
	configureCmd(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, -1, err
	}
	if err := cmd.Start(); err != nil {
		return nil, -1, err
	}

	raw, readErr := io.ReadAll(io.LimitReader(stdout, maxFetchBytes))
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, -1, readErr
	}

	httpCode := -1
	body := raw
	if len(raw) >= 4 {
		idx := bytes.LastIndexByte(raw, '\n')
		if idx >= 0 && idx+1 < len(raw) {
			codeStr := strings.TrimSpace(string(raw[idx+1:]))
			if code, parseErr := strconv.Atoi(codeStr); parseErr == nil {
				httpCode = code
				body = raw[:idx]
			}
		}
	}
	if waitErr != nil && httpCode <= 0 {
		return body, httpCode, waitErr
	}
	return body, httpCode, nil
}

// URLEncodeQuery percent-encodes a query string for miruro.cx /search?q=...
func URLEncodeQuery(q string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(q) + 16)
	for i := 0; i < len(q); i++ {
		ch := q[i]
		safe := (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~'
		if safe {
			b.WriteByte(ch)
		} else if ch == ' ' {
			b.WriteByte('+')
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[(ch>>4)&0x0F])
			b.WriteByte(hex[ch&0x0F])
		}
	}
	return b.String()
}

// SearchURL builds the miruro.cx search URL for query.
func SearchURL(query string) string {
	return "https://miruro.cx/search?q=" + URLEncodeQuery(strings.TrimSpace(query))
}

// WatchURL builds the miruro.cx watch URL for showID and episode ep.
func WatchURL(showID, ep string) string {
	return fmt.Sprintf("https://miruro.cx/watch/%s/x?ep=%s", showID, ep)
}

func findFrom(s, needle string, from int) int {
	if from < 0 || from > len(s) || needle == "" {
		return -1
	}
	idx := strings.Index(s[from:], needle)
	if idx < 0 {
		return -1
	}
	return from + idx
}

func hexVal(ch byte) rune {
	switch {
	case ch >= '0' && ch <= '9':
		return rune(ch - '0')
	case ch >= 'a' && ch <= 'f':
		return rune(ch-'a') + 10
	case ch >= 'A' && ch <= 'F':
		return rune(ch-'A') + 10
	default:
		return 0
	}
}

func parseHex4(s string, pos int) rune {
	return (hexVal(s[pos]) << 12) |
		(hexVal(s[pos+1]) << 8) |
		(hexVal(s[pos+2]) << 4) |
		hexVal(s[pos+3])
}

func parseJSString(s string, afterOpenQuote int) (string, int) {
	var out strings.Builder
	i := afterOpenQuote
	n := len(s)
	for i < n {
		ch := s[i]
		if ch == '"' {
			return out.String(), i + 1
		}
		if ch == '\\' && i+1 < n {
			nx := s[i+1]
			switch nx {
			case 'n':
				out.WriteByte('\n')
				i += 2
			case 'r':
				i += 2
			case 't':
				out.WriteByte(' ')
				i += 2
			case '"', '\\', '/':
				out.WriteByte(nx)
				i += 2
			case 'u':
				if i+5 < n {
					cp := parseHex4(s, i+2)
					if utf8.ValidRune(cp) {
						out.WriteRune(cp)
					}
					i += 6
				} else {
					out.WriteByte(nx)
					i += 2
				}
			default:
				out.WriteByte(nx)
				i += 2
			}
		} else {
			out.WriteByte(ch)
			i++
		}
	}
	return out.String(), n
}

func extractJSStr(chunk, key string) string {
	pat := key + `:"`
	idx := strings.Index(chunk, pat)
	if idx < 0 {
		return ""
	}
	val, _ := parseJSString(chunk, idx+len(pat))
	return val
}

func extractJSFirstArrStr(chunk, key string) string {
	pat := key + `:["`
	idx := strings.Index(chunk, pat)
	if idx < 0 {
		return ""
	}
	val, _ := parseJSString(chunk, idx+len(pat))
	return val
}

func extractJSU64(chunk, key string) uint64 {
	pat := key + ":"
	idx := strings.Index(chunk, pat)
	if idx < 0 {
		return 0
	}
	i := idx + len(pat)
	var acc uint64
	anyDigit := false
	for i < len(chunk) {
		ch := chunk[i]
		if ch >= '0' && ch <= '9' {
			acc = acc*10 + uint64(ch-'0')
			anyDigit = true
			i++
		} else {
			break
		}
	}
	if anyDigit {
		return acc
	}
	return 0
}

func extractBalancedBlock(chunk, key string, openCh, closeCh byte) string {
	pat := key + ":" + string(openCh)
	idx := strings.Index(chunk, pat)
	if idx < 0 {
		return ""
	}
	start := idx + len(pat)
	depth := 1
	inStr := false
	i := start
	n := len(chunk)
	for i < n && depth > 0 {
		ch := chunk[i]
		if inStr {
			if ch == '\\' && i+1 < n {
				i += 2
				continue
			}
			if ch == '"' {
				inStr = false
			}
		} else {
			if ch == '"' {
				inStr = true
			} else if ch == openCh {
				depth++
			} else if ch == closeCh {
				depth--
				if depth == 0 {
					return chunk[start:i]
				}
			}
		}
		i++
	}
	return chunk[start:n]
}

func extractJSBraceBlock(chunk, key string) string {
	return extractBalancedBlock(chunk, key, '{', '}')
}

func extractJSBracketBlock(chunk, key string) string {
	return extractBalancedBlock(chunk, key, '[', ']')
}

func cleanDescription(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	inTag := false
	prevSpace := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '<' {
			inTag = true
			continue
		}
		if ch == '>' {
			inTag = false
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if !inTag {
			if ch == '\n' || ch == '\r' || ch == '\t' || ch == ' ' {
				if !prevSpace && b.Len() > 0 {
					b.WriteByte(' ')
					prevSpace = true
				}
			} else {
				b.WriteByte(ch)
				prevSpace = false
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// ParseSearchResults parses anime items from a miruro.cx /search?q=... HTML page.
func ParseSearchResults(html string) []AnimeItem {
	var out []AnimeItem
	itemsBlock := extractJSBracketBlock(html, "items")
	if itemsBlock == "" {
		return out
	}

	const needle = `{id:"`
	pos := 0
	for {
		start := findFrom(itemsBlock, needle, pos)
		if start < 0 {
			break
		}
		nextPos := len(itemsBlock)
		if nx := findFrom(itemsBlock, `},{id:"`, start+len(needle)); nx >= 0 {
			nextPos = nx + 1
		}
		chunk := itemsBlock[start:nextPos]
		id := extractJSStr(chunk, "id")
		if id != "" {
			ext := extractJSBraceBlock(chunk, "external_ids")
			titleBlk := extractJSBraceBlock(chunk, "title")
			countsBlk := extractJSBraceBlock(chunk, "episode_counts")
			english := extractJSStr(titleBlk, "english")
			romaji := extractJSStr(titleBlk, "romaji")
			displayTitle := english
			if displayTitle == "" {
				displayTitle = romaji
			}
			if displayTitle != "" {
				out = append(out, AnimeItem{
					ID:          id,
					AnilistID:   extractJSFirstArrStr(ext, "anilist"),
					MalID:       extractJSFirstArrStr(ext, "mal"),
					Title:       displayTitle,
					Romaji:      romaji,
					Format:      extractJSStr(chunk, "format"),
					Status:      extractJSStr(chunk, "status"),
					Year:        extractJSU64(chunk, "season_year"),
					Score:       extractJSU64(chunk, "average_score"),
					EpCount:     extractJSU64(chunk, "episode_count"),
					SubCount:    extractJSU64(countsBlk, "sub"),
					DubCount:    extractJSU64(countsBlk, "dub"),
					Description: cleanDescription(extractJSStr(chunk, "description")),
					CoverURL:    extractJSStr(chunk, "cover_url"),
				})
			}
		}
		if nextPos >= len(itemsBlock) {
			break
		}
		pos = nextPos
	}
	return out
}

func splitEpNum(s string) (uint64, uint64) {
	var whole, frac uint64
	var fracScale uint64 = 10000
	afterDot := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '.' {
			afterDot = true
		} else if ch >= '0' && ch <= '9' {
			d := uint64(ch - '0')
			if !afterDot {
				whole = whole*10 + d
			} else if fracScale > 1 {
				fracScale /= 10
				frac += d * fracScale
			}
		}
	}
	return whole, frac
}

// CompareEpStr compares two episode number strings numerically ("2" < "10", "12" < "12.5").
func CompareEpStr(a, b string) int {
	ai, af := splitEpNum(a)
	bi, bf := splitEpNum(b)
	if ai < bi {
		return -1
	}
	if ai > bi {
		return 1
	}
	if af < bf {
		return -1
	}
	if af > bf {
		return 1
	}
	return 0
}

// ParseEpisodes extracts and numerically sorts unique episode numbers from a miruro.cx watch page.
func ParseEpisodes(html string) []string {
	seen := make(map[string]struct{})
	var eps []string
	n := len(html)
	pos := 0
	for {
		idx := findFrom(html, "number", pos)
		if idx < 0 {
			break
		}
		if idx > 0 && idx+7 < n {
			prev := html[idx-1]
			sep := html[idx+6]
			validPrefix := (prev == ',' || prev == '{' || prev == ';') && sep == ':'
			validAssign := prev == '.' && sep == '='
			if validPrefix || validAssign {
				d0 := idx + 7
				if html[d0] >= '0' && html[d0] <= '9' {
					j := d0
					seenDot := false
					for j < n {
						ch := html[j]
						if ch >= '0' && ch <= '9' {
							j++
						} else if ch == '.' && !seenDot && j+1 < n && html[j+1] >= '0' && html[j+1] <= '9' {
							seenDot = true
							j++
						} else {
							break
						}
					}
					numS := html[d0:j]
					if numS != "" {
						if _, ok := seen[numS]; !ok {
							seen[numS] = struct{}{}
							eps = append(eps, numS)
						}
					}
					pos = j
					continue
				}
			}
		}
		pos = idx + 6
	}
	sort.Slice(eps, func(i, j int) bool {
		return CompareEpStr(eps[i], eps[j]) < 0
	})
	return eps
}

// OriginFromURL derives https://host origin from a URL.
func OriginFromURL(u string) string {
	schemeEnd := strings.Index(u, "://")
	if schemeEnd < 0 {
		return ""
	}
	hostStart := schemeEnd + 3
	if slash := findFrom(u, "/", hostStart); slash >= 0 {
		return u[:slash]
	}
	return u
}

func isEnglishSubEntry(entry string) bool {
	lang := extractJSStr(entry, "language")
	label := extractJSStr(entry, "label")
	return lang == "en" ||
		lang == "eng" ||
		strings.HasPrefix(lang, "en-") ||
		lang == "English" ||
		lang == "english" ||
		strings.HasPrefix(label, "English") ||
		strings.HasPrefix(label, "english")
}

func findEnglishSubtitle(prov, hoisted string) string {
	inline := extractJSBracketBlock(prov, "subtitles")
	best := ""
	if inline != "" {
		pos := 0
		for {
			s0 := findFrom(inline, "{", pos)
			if s0 < 0 {
				break
			}
			s1 := findFrom(inline, "}", s0)
			if s1 < 0 {
				break
			}
			entry := inline[s0 : s1+1]
			if isEnglishSubEntry(entry) {
				file := extractJSStr(entry, "file")
				if file != "" && (best == "" || strings.Contains(entry, "default:true")) {
					best = file
				}
			}
			pos = s1 + 1
		}
	}
	if best != "" {
		return best
	}

	subPos := strings.Index(prov, "subtitles:")
	if subPos < 0 {
		return ""
	}
	vstart := subPos + len("subtitles:")
	if vstart >= len(prov) {
		return ""
	}
	firstCh := prov[vstart]
	if !(firstCh >= 'a' && firstCh <= 'z') {
		return ""
	}
	vend := vstart
	for vend < len(prov) {
		ch := prov[vend]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' {
			vend++
		} else {
			break
		}
	}
	varName := prov[vstart:vend]
	if varName == "" || varName == "null" {
		return ""
	}

	pat := varName + "["
	hpos := 0
	for {
		hit := findFrom(hoisted, pat, hpos)
		if hit < 0 {
			break
		}
		eqBrace := findFrom(hoisted, "]={", hit)
		if eqBrace < 0 {
			break
		}
		endBrace := findFrom(hoisted, "}", eqBrace+3)
		if endBrace < 0 {
			break
		}
		entry := hoisted[eqBrace+2 : endBrace+1]
		if isEnglishSubEntry(entry) {
			file := extractJSStr(entry, "file")
			if file != "" && (best == "" || strings.Contains(entry, "default:true")) {
				best = file
			}
		}
		hpos = endBrace + 1
	}
	return best
}

// ParseMediaTracks parses stream candidates from a miruro.cx watch page for mode ("sub" or "dub").
func ParseMediaTracks(html, mode string) []StreamCandidate {
	tracksIdx := strings.Index(html, "tracks:[")
	if tracksIdx < 0 {
		return nil
	}
	hoistedStart := 0
	if tracksIdx > 32768 {
		hoistedStart = tracksIdx - 32768
	}
	hoisted := html[hoistedStart:tracksIdx]
	tracksBlock := extractJSBracketBlock(html[tracksIdx:], "tracks")
	if tracksBlock == "" {
		return nil
	}

	wanted := []string{"ssub", "sub"}
	if mode == "dub" {
		wanted = []string{"dub"}
	}
	for _, kind := range wanted {
		trackPat := fmt.Sprintf(`{track:"%s"`, kind)
		tStart := strings.Index(tracksBlock, trackPat)
		if tStart < 0 {
			continue
		}
		tEnd := len(tracksBlock)
		if nx := findFrom(tracksBlock, `{track:"`, tStart+len(trackPat)); nx >= 0 {
			tEnd = nx
		}
		found := parseProvidersInTrack(tracksBlock[tStart:tEnd], hoisted)
		if len(found) > 0 {
			return found
		}
	}
	return nil
}

func parseProvidersInTrack(trackChunk, hoisted string) []StreamCandidate {
	var out []StreamCandidate
	const pNeedle = `{provider:"`
	pPos := 0
	for {
		pStart := findFrom(trackChunk, pNeedle, pPos)
		if pStart < 0 {
			break
		}
		pEnd := len(trackChunk)
		if nx := findFrom(trackChunk, pNeedle, pStart+len(pNeedle)); nx >= 0 {
			pEnd = nx
		}
		prov := trackChunk[pStart:pEnd]
		providerName := extractJSStr(prov, "provider")
		subURL := findEnglishSubtitle(prov, hoisted)

		const sNeedle = `{server:"`
		sPos := 0
		for {
			sStart := findFrom(prov, sNeedle, sPos)
			if sStart < 0 {
				break
			}
			sEnd := len(prov)
			if nx := findFrom(prov, sNeedle, sStart+len(sNeedle)); nx >= 0 {
				sEnd = nx
			}
			srv := prov[sStart:sEnd]
			serverName := extractJSStr(srv, "server")
			referer := extractJSStr(srv, "Referer")
			origin := extractJSStr(srv, "Origin")
			if origin == "" {
				origin = OriginFromURL(referer)
			}
			streamsBlk := extractJSBracketBlock(srv, "streams")
			const uNeedle = `{url:"`
			uPos := 0
			for {
				uStart := findFrom(streamsBlk, uNeedle, uPos)
				if uStart < 0 {
					break
				}
				uEnd := len(streamsBlk)
				if nx := findFrom(streamsBlk, uNeedle, uStart+len(uNeedle)); nx >= 0 {
					uEnd = nx
				}
				st := streamsBlk[uStart:uEnd]
				u := extractJSStr(st, "url")
				if u != "" {
					fmtStr := extractJSStr(st, "format")
					qual := extractJSStr(st, "quality")
					if qual == "" {
						qual = "Auto"
					}
					out = append(out, StreamCandidate{
						Provider: providerName,
						Server:   serverName,
						URL:      u,
						Referer:  referer,
						Origin:   origin,
						IsHLS:    strings.Contains(fmtStr, "hls") || strings.Contains(u, ".m3u8"),
						Quality:  qual,
						SubURL:   subURL,
					})
				}
				if uEnd >= len(streamsBlk) {
					break
				}
				uPos = uEnd
			}
			if sEnd >= len(prov) {
				break
			}
			sPos = sEnd
		}
		if pEnd >= len(trackChunk) {
			break
		}
		pPos = pEnd
	}
	return out
}

// ResolveM3u8URL resolves a possibly-relative URI from an .m3u8 playlist against baseURL.
func ResolveM3u8URL(uri, baseURL string) string {
	trimmed := strings.TrimSpace(uri)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "//") {
		return "https:" + trimmed
	}
	cleanBase := baseURL
	if q := strings.IndexByte(baseURL, '?'); q >= 0 {
		cleanBase = baseURL[:q]
	}
	if strings.HasPrefix(trimmed, "/") {
		return OriginFromURL(cleanBase) + trimmed
	}
	lastSlash := strings.LastIndexByte(cleanBase, '/')
	if lastSlash < 0 {
		return trimmed
	}
	return cleanBase[:lastSlash+1] + trimmed
}

func extractAttrQuoted(line, keyEq string) string {
	pat := keyEq + `"`
	idx := strings.Index(line, pat)
	if idx < 0 {
		return ""
	}
	start := idx + len(pat)
	end := findFrom(line, `"`, start)
	if end < 0 {
		return ""
	}
	return line[start:end]
}

func parseResolutionHeight(line string) uint64 {
	idx := strings.Index(line, "RESOLUTION=")
	if idx < 0 {
		return 0
	}
	xIdx := findFrom(line, "x", idx+len("RESOLUTION="))
	if xIdx < 0 {
		return 0
	}
	i := xIdx + 1
	var acc uint64
	for i < len(line) {
		ch := line[i]
		if ch >= '0' && ch <= '9' {
			acc = acc*10 + uint64(ch-'0')
			i++
		} else {
			break
		}
	}
	return acc
}

// ParseM3u8 parses an HLS .m3u8 playlist into quality variants (sorted highest first) + optional separate audio URL.
func ParseM3u8(playlist, baseURL string) M3u8Parsed {
	if !strings.Contains(playlist, "#EXTM3U") {
		return M3u8Parsed{}
	}
	rawLines := strings.Split(playlist, "\n")
	audioURL := ""
	audioIsDefault := false
	var variants []M3u8Variant

	for i := 0; i < len(rawLines); i++ {
		line := strings.TrimSpace(rawLines[i])
		if strings.HasPrefix(line, "#EXT-X-MEDIA:") && strings.Contains(line, "TYPE=AUDIO") {
			isDef := strings.Contains(line, "DEFAULT=YES")
			if audioURL == "" || (isDef && !audioIsDefault) {
				if uri := extractAttrQuoted(line, "URI="); uri != "" {
					audioURL = ResolveM3u8URL(uri, baseURL)
					audioIsDefault = isDef
				}
			}
		} else if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			height := parseResolutionHeight(line)
			label := "Auto"
			if height > 0 {
				label = fmt.Sprintf("%dp", height)
			}
			for j := i + 1; j < len(rawLines); j++ {
				nextL := strings.TrimSpace(rawLines[j])
				if nextL != "" && !strings.HasPrefix(nextL, "#") {
					variants = append(variants, M3u8Variant{
						Label:  label,
						Height: height,
						URL:    ResolveM3u8URL(nextL, baseURL),
					})
					i = j
					break
				}
			}
		}
	}

	if len(variants) == 0 {
		variants = append(variants, M3u8Variant{Label: "Auto", Height: 0, URL: baseURL})
	} else {
		sort.SliceStable(variants, func(i, j int) bool {
			return variants[i].Height > variants[j].Height
		})
	}
	return M3u8Parsed{Variants: variants, AudioURL: audioURL}
}
