package cast

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"aniwatch-mygo/internal/miruro"
)

const proxyUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// FetchFallbackFunc optionally falls back to curl-impersonate if an upstream CDN blocks Go's TLS stack.
type FetchFallbackFunc func(ctx context.Context, targetURL, referer, origin string) ([]byte, int, error)

// ResolveEpisodeFunc lazily resolves a playable miruro stream for a queued episode on demand.
type ResolveEpisodeFunc func(ctx context.Context, episode string) (miruro.PlayableStream, error)

// QueueItem describes one episode in a Chromecast media queue.
type QueueItem struct {
	Episode  string
	Title    string
	Subtitle string
	CoverURL string
	Stream   *miruro.PlayableStream // pre-resolved for initial episode; nil for future episodes resolved lazily
}

type resolveFlight struct {
	done chan struct{}
	st   miruro.PlayableStream
	err  error
}

// Proxy serves active single-item or multi-episode queued miruro.cx streams and WebVTT subtitles
// over the local LAN with CORS headers and upstream Referer/Origin injection.
type Proxy struct {
	mu           sync.RWMutex
	ln           net.Listener
	srv          *http.Server
	port         int
	activeToken  string
	activeStream miruro.PlayableStream
	cachedSubVTT string
	subLoaded    bool

	// Per-episode lazy resolution state for queued series casting.
	epStreams  map[string]miruro.PlayableStream
	epSubVTT   map[string]string
	epResolver ResolveEpisodeFunc
	epFlights  map[string]*resolveFlight

	httpClient *http.Client
	fallback   FetchFallbackFunc
}

// NewProxy creates a LAN proxy (lazy-started on Start).
func NewProxy(fallback FetchFallbackFunc) *Proxy {
	if fallback == nil {
		fallback = miruro.Fetch
	}
	return &Proxy{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     60 * time.Second,
			},
		},
		fallback: fallback,
	}
}

// Start binds the HTTP server to 0.0.0.0:0 if not already listening.
func (p *Proxy) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ln != nil {
		return nil
	}
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		return fmt.Errorf("cast proxy listen: %w", err)
	}
	p.ln = ln
	p.port = ln.Addr().(*net.TCPAddr).Port
	p.srv = &http.Server{
		Handler:           http.HandlerFunc(p.handle),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = p.srv.Serve(ln)
	}()
	return nil
}

// Close stops the LAN proxy server.
func (p *Proxy) Close() {
	p.mu.Lock()
	srv := p.srv
	p.srv = nil
	p.ln = nil
	p.port = 0
	p.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

// Port returns the bound TCP port (0 if not started).
func (p *Proxy) Port() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.port
}

// SetStream registers a single stream as the active proxied media and returns the LAN URLs.
func (p *Proxy) SetStream(targetHost string, st miruro.PlayableStream) (mediaURL, subURL, contentType string, err error) {
	if err := p.Start(); err != nil {
		return "", "", "", err
	}
	lanIP, err := ResolveLANIP(targetHost)
	if err != nil {
		return "", "", "", err
	}
	tok := randomToken()

	p.mu.Lock()
	p.activeToken = tok
	p.activeStream = st
	p.cachedSubVTT = ""
	p.subLoaded = false
	p.epStreams = nil
	p.epSubVTT = nil
	p.epResolver = nil
	p.epFlights = nil
	port := p.port
	p.mu.Unlock()

	base := fmt.Sprintf("http://%s:%d/s/%s", lanIP, port, tok)
	if st.IsHLS {
		mediaURL = base + "/master.m3u8"
		contentType = "application/x-mpegurl"
	} else {
		mediaURL = base + "/proxy?u=" + url.QueryEscape(st.URL)
		contentType = "video/mp4"
	}
	if st.SubURL != "" {
		subURL = base + "/subs.vtt"
	}
	return mediaURL, subURL, contentType, nil
}

// SetQueue registers a multi-episode queue session with lazy on-demand episode resolution.
// Returns the session base URL (http://<lan-ip>:<port>/s/<tok>).
func (p *Proxy) SetQueue(targetHost string, items []QueueItem, resolver ResolveEpisodeFunc) (string, error) {
	if err := p.Start(); err != nil {
		return "", err
	}
	lanIP, err := ResolveLANIP(targetHost)
	if err != nil {
		return "", err
	}
	tok := randomToken()

	streams := make(map[string]miruro.PlayableStream, len(items))
	for _, it := range items {
		if it.Stream != nil && it.Episode != "" {
			streams[it.Episode] = *it.Stream
		}
	}

	p.mu.Lock()
	p.activeToken = tok
	p.activeStream = miruro.PlayableStream{}
	p.cachedSubVTT = ""
	p.subLoaded = false
	p.epStreams = streams
	p.epSubVTT = make(map[string]string)
	p.epResolver = resolver
	p.epFlights = make(map[string]*resolveFlight)
	port := p.port
	p.mu.Unlock()

	return fmt.Sprintf("http://%s:%d/s/%s", lanIP, port, tok), nil
}

// ResolveLANIP finds the local IPv4 address used to route packets to targetHost.
func ResolveLANIP(targetHost string) (string, error) {
	if targetHost != "" {
		conn, err := net.DialTimeout("udp4", net.JoinHostPort(targetHost, "8009"), 1*time.Second)
		if err == nil {
			defer conn.Close()
			if ua, ok := conn.LocalAddr().(*net.UDPAddr); ok && ua.IP != nil && !ua.IP.IsLoopback() {
				return ua.IP.String(), nil
			}
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok {
				if v4 := ipnet.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
					return v4.String(), nil
				}
			}
		}
	}
	return "", fmt.Errorf("could not determine local LAN IPv4 address")
}

func (p *Proxy) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Cache-Control", "no-store")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Expected paths:
	//   /s/<token>/master.m3u8 | proxy | subs.vtt
	//   /s/<token>/ep/<ep>/master.m3u8 | proxy | subs.vtt
	path := strings.TrimPrefix(r.URL.Path, "/s/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	tok, rest := parts[0], parts[1]

	p.mu.RLock()
	activeTok := p.activeToken
	singleStream := p.activeStream
	p.mu.RUnlock()

	if tok == "" || tok != activeTok {
		http.NotFound(w, r)
		return
	}

	if strings.HasPrefix(rest, "ep/") {
		epRest := strings.TrimPrefix(rest, "ep/")
		epParts := strings.SplitN(epRest, "/", 2)
		if len(epParts) != 2 || epParts[0] == "" {
			http.NotFound(w, r)
			return
		}
		ep, endpoint := epParts[0], epParts[1]
		st, err := p.getOrResolveEpisode(r.Context(), ep)
		if err != nil {
			http.Error(w, "failed to resolve episode "+ep+": "+err.Error(), http.StatusBadGateway)
			return
		}
		epBaseURL := "http://" + r.Host + "/s/" + tok + "/ep/" + url.PathEscape(ep)
		switch endpoint {
		case "master.m3u8":
			p.serveMaster(w, r, epBaseURL, st)
		case "proxy":
			target := r.URL.Query().Get("u")
			if target == "" {
				http.Error(w, "missing u parameter", http.StatusBadRequest)
				return
			}
			p.serveProxied(w, r, epBaseURL, target, st)
		case "subs.vtt":
			p.serveEpisodeSubtitles(w, r, ep, st)
		default:
			http.NotFound(w, r)
		}
		return
	}

	baseURL := "http://" + r.Host + "/s/" + tok
	switch rest {
	case "master.m3u8":
		p.serveMaster(w, r, baseURL, singleStream)
	case "proxy":
		target := r.URL.Query().Get("u")
		if target == "" {
			http.Error(w, "missing u parameter", http.StatusBadRequest)
			return
		}
		p.serveProxied(w, r, baseURL, target, singleStream)
	case "subs.vtt":
		p.serveSubtitles(w, r, singleStream)
	default:
		http.NotFound(w, r)
	}
}

func (p *Proxy) getOrResolveEpisode(ctx context.Context, ep string) (miruro.PlayableStream, error) {
	p.mu.Lock()
	if st, ok := p.epStreams[ep]; ok && st.URL != "" {
		p.mu.Unlock()
		return st, nil
	}
	if fl, busy := p.epFlights[ep]; busy {
		p.mu.Unlock()
		select {
		case <-fl.done:
			return fl.st, fl.err
		case <-ctx.Done():
			return miruro.PlayableStream{}, ctx.Err()
		}
	}
	resolver := p.epResolver
	if resolver == nil {
		p.mu.Unlock()
		return miruro.PlayableStream{}, fmt.Errorf("episode %s not available", ep)
	}
	fl := &resolveFlight{done: make(chan struct{})}
	if p.epFlights == nil {
		p.epFlights = make(map[string]*resolveFlight)
	}
	p.epFlights[ep] = fl
	p.mu.Unlock()

	resCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	st, err := resolver(resCtx, ep)

	p.mu.Lock()
	fl.st = st
	fl.err = err
	if err == nil && st.URL != "" {
		if p.epStreams == nil {
			p.epStreams = make(map[string]miruro.PlayableStream)
		}
		p.epStreams[ep] = st
	}
	delete(p.epFlights, ep)
	close(fl.done)
	p.mu.Unlock()

	return st, err
}

func (p *Proxy) serveMaster(w http.ResponseWriter, r *http.Request, baseURL string, st miruro.PlayableStream) {
	if !st.IsHLS {
		p.serveProxied(w, r, baseURL, st.URL, st)
		return
	}
	if st.AudioURL != "" {
		audioProxy := baseURL + "/proxy?u=" + url.QueryEscape(st.AudioURL)
		videoProxy := baseURL + "/proxy?u=" + url.QueryEscape(st.URL)
		bw := 4500000
		if st.Height >= 1080 {
			bw = 6000000
		} else if st.Height > 0 && st.Height <= 480 {
			bw = 1800000
		}
		var b strings.Builder
		b.WriteString("#EXTM3U\n")
		b.WriteString("#EXT-X-VERSION:3\n")
		b.WriteString(fmt.Sprintf("#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"aud\",NAME=\"Default\",DEFAULT=YES,AUTOSELECT=YES,URI=\"%s\"\n", audioProxy))
		b.WriteString(fmt.Sprintf("#EXT-X-STREAM-INF:BANDWIDTH=%d,AUDIO=\"aud\"\n", bw))
		b.WriteString(videoProxy + "\n")
		body := b.String()
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, body)
		}
		return
	}

	p.serveProxied(w, r, baseURL, st.URL, st)
}

func (p *Proxy) serveProxied(w http.ResponseWriter, r *http.Request, baseURL, targetURL string, st miruro.PlayableStream) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		http.Error(w, "invalid target URL", http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", proxyUserAgent)
	if st.Referer != "" {
		req.Header.Set("Referer", st.Referer)
	}
	if st.Origin != "" {
		req.Header.Set("Origin", st.Origin)
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}

	resp, err := p.httpClient.Do(req)
	useFallback := err != nil || (resp != nil && (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusServiceUnavailable))
	if useFallback && p.fallback != nil {
		if resp != nil {
			resp.Body.Close()
		}
		body, code, fbErr := p.fallback(r.Context(), targetURL, st.Referer, st.Origin)
		if fbErr != nil || code < 200 || code >= 300 {
			http.Error(w, fmt.Sprintf("upstream error (HTTP %d)", code), http.StatusBadGateway)
			return
		}
		p.writePossiblyPlaylist(w, r, baseURL, targetURL, "", body)
		return
	}
	if err != nil {
		http.Error(w, "upstream fetch failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if isPlaylistResponse(targetURL, ct) {
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		if readErr != nil {
			http.Error(w, "read playlist failed", http.StatusBadGateway)
			return
		}
		p.writePossiblyPlaylist(w, r, baseURL, targetURL, ct, raw)
		return
	}

	if ct != "" {
		w.Header().Set("Content-Type", ct)
	} else if strings.HasSuffix(strings.ToLower(targetURL), ".ts") {
		w.Header().Set("Content-Type", "video/mp2t")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	if ar := resp.Header.Get("Accept-Ranges"); ar != "" {
		w.Header().Set("Accept-Ranges", ar)
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (p *Proxy) writePossiblyPlaylist(w http.ResponseWriter, r *http.Request, baseURL, targetURL, ct string, raw []byte) {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "#EXTM3U") {
		rewritten := RewriteM3U8(trimmed, targetURL, baseURL+"/proxy?u=")
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(rewritten)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, rewritten)
		}
		return
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(raw)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(raw)
	}
}

func (p *Proxy) serveSubtitles(w http.ResponseWriter, r *http.Request, st miruro.PlayableStream) {
	if st.SubURL == "" {
		writeEmptyVTT(w, r)
		return
	}
	p.mu.RLock()
	loaded := p.subLoaded
	vtt := p.cachedSubVTT
	p.mu.RUnlock()

	if !loaded {
		raw, err := p.fetchBytes(r.Context(), st.SubURL, st.Referer, st.Origin)
		if err != nil {
			writeEmptyVTT(w, r)
			return
		}
		vtt = ConvertToWebVTT(string(raw))
		p.mu.Lock()
		p.cachedSubVTT = vtt
		p.subLoaded = true
		p.mu.Unlock()
	}

	writeVTT(w, r, vtt)
}

func (p *Proxy) serveEpisodeSubtitles(w http.ResponseWriter, r *http.Request, ep string, st miruro.PlayableStream) {
	if st.SubURL == "" {
		writeEmptyVTT(w, r)
		return
	}
	p.mu.RLock()
	vtt, ok := p.epSubVTT[ep]
	p.mu.RUnlock()

	if !ok {
		raw, err := p.fetchBytes(r.Context(), st.SubURL, st.Referer, st.Origin)
		if err != nil {
			writeEmptyVTT(w, r)
			return
		}
		vtt = ConvertToWebVTT(string(raw))
		p.mu.Lock()
		if p.epSubVTT == nil {
			p.epSubVTT = make(map[string]string)
		}
		p.epSubVTT[ep] = vtt
		p.mu.Unlock()
	}
	writeVTT(w, r, vtt)
}

func writeEmptyVTT(w http.ResponseWriter, r *http.Request) {
	writeVTT(w, r, "WEBVTT\n\n")
}

func writeVTT(w http.ResponseWriter, r *http.Request, vtt string) {
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(vtt)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, vtt)
	}
}

func (p *Proxy) fetchBytes(ctx context.Context, targetURL, referer, origin string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", proxyUserAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := p.httpClient.Do(req)
	if err == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		defer resp.Body.Close()
		return io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	}
	if resp != nil {
		resp.Body.Close()
	}
	if p.fallback != nil {
		body, code, fbErr := p.fallback(ctx, targetURL, referer, origin)
		if fbErr == nil && code >= 200 && code < 300 {
			return body, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
}

func isPlaylistResponse(targetURL, contentType string) bool {
	lct := strings.ToLower(contentType)
	if strings.Contains(lct, "mpegurl") || strings.Contains(lct, "m3u8") {
		return true
	}
	lu := strings.ToLower(targetURL)
	if q := strings.IndexByte(lu, '?'); q >= 0 {
		lu = lu[:q]
	}
	return strings.HasSuffix(lu, ".m3u8") || strings.HasSuffix(lu, ".m3u")
}

// RewriteM3U8 rewrites every segment, sub-playlist, key, and map URI inside an HLS playlist
// so it routes through proxyPrefix + url.QueryEscape(resolvedAbsURL).
func RewriteM3U8(playlist, baseURL, proxyPrefix string) string {
	lines := strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n")
	var out strings.Builder
	out.Grow(len(playlist) * 2)

	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			if i < len(lines)-1 {
				out.WriteByte('\n')
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			if idx := strings.Index(line, `URI="`); idx >= 0 {
				valStart := idx + len(`URI="`)
				if endQ := strings.IndexByte(line[valStart:], '"'); endQ >= 0 {
					origURI := line[valStart : valStart+endQ]
					absURI := resolveRelURL(baseURL, origURI)
					rewrittenURI := proxyPrefix + url.QueryEscape(absURI)
					line = line[:valStart] + rewrittenURI + line[valStart+endQ:]
				}
			}
			out.WriteString(line)
			out.WriteByte('\n')
			continue
		}
		absURI := resolveRelURL(baseURL, line)
		out.WriteString(proxyPrefix)
		out.WriteString(url.QueryEscape(absURI))
		out.WriteByte('\n')
	}
	return out.String()
}

func resolveRelURL(baseStr, refStr string) string {
	refStr = strings.TrimSpace(refStr)
	if strings.HasPrefix(refStr, "http://") || strings.HasPrefix(refStr, "https://") {
		return refStr
	}
	base, err := url.Parse(baseStr)
	if err != nil {
		return refStr
	}
	ref, err := url.Parse(refStr)
	if err != nil {
		return refStr
	}
	return base.ResolveReference(ref).String()
}

func randomToken() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
