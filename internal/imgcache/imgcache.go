package imgcache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

var defaultImageHTTP = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
	},
}

// FetchHTTP downloads image bytes using Go's pooled net/http client (avoiding browser
// navigation headers like Sec-Fetch-Dest: document that cause hosts such as MangaDex
// to return an HTML viewer page instead of raw image bytes).
func FetchHTTP(ctx context.Context, targetURL, referer, origin string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, -1, err
	}
	req.Header.Set("User-Agent", "AnimeWatcher/1.0 (https://github.com/guptap504/anime-watcher)")
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/*,*/*;q=0.8")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := defaultImageHTTP.Do(req)
	if err != nil {
		return nil, -1, err
	}
	defer resp.Body.Close()
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") {
		return nil, http.StatusUnsupportedMediaType, fmt.Errorf("expected image, got %s", ct)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return raw, resp.StatusCode, nil
}

// FetchFunc matches miruro.Fetch for downloading image bytes.
type FetchFunc func(ctx context.Context, targetURL, referer, origin string) ([]byte, int, error)

// Cache is a two-tier (bounded in-memory LRU + disk) decoded bitmap cache.
type Cache struct {
	dir    string
	maxMem int
	sem    chan struct{}

	mu       sync.Mutex
	mem      map[string]*ui.Bitmap
	order    []string // oldest at 0, newest at end
	inflight map[string]struct{}
}

// DefaultDir returns ~/Library/Caches/com.aniwatch.app/images on macOS.
func DefaultDir() string {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return filepath.Join(os.TempDir(), "aniwatch-images")
	}
	return filepath.Join(dir, "com.aniwatch.app", "images")
}

// New creates a new two-tier image cache.
func New(dir string, maxMem, maxConcurrent int) *Cache {
	if dir == "" {
		dir = DefaultDir()
	}
	if maxMem <= 0 {
		maxMem = 160
	}
	if maxConcurrent <= 0 {
		maxConcurrent = 6
	}
	return &Cache{
		dir:      dir,
		maxMem:   maxMem,
		sem:      make(chan struct{}, maxConcurrent),
		mem:      make(map[string]*ui.Bitmap, maxMem),
		inflight: make(map[string]struct{}),
	}
}

func cacheKey(url string, maxDim int) string {
	return fmt.Sprintf("%s#%d", url, maxDim)
}

func diskHash(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:16])
}

// Get returns a cached in-memory bitmap if present.
func (c *Cache) Get(url string, maxDim int) *ui.Bitmap {
	if url == "" {
		return nil
	}
	k := cacheKey(url, maxDim)
	c.mu.Lock()
	defer c.mu.Unlock()
	bmp := c.mem[k]
	if bmp != nil {
		c.touchLocked(k)
	}
	return bmp
}

// LoadOrFetch returns a bitmap from L1 memory, L2 disk, or network download (decoded scaled to maxDim).
// Returns (nil, false, nil) if another goroutine is already fetching the same key.
func (c *Cache) LoadOrFetch(ctx context.Context, url string, maxDim int, fetchFn FetchFunc) (*ui.Bitmap, bool, error) {
	if url == "" {
		return nil, false, nil
	}
	if maxDim <= 0 {
		maxDim = 260
	}
	k := cacheKey(url, maxDim)

	c.mu.Lock()
	if bmp := c.mem[k]; bmp != nil {
		c.touchLocked(k)
		c.mu.Unlock()
		return bmp, true, nil
	}
	if _, busy := c.inflight[k]; busy {
		c.mu.Unlock()
		return nil, false, nil
	}
	c.inflight[k] = struct{}{}
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.inflight, k)
		c.mu.Unlock()
	}()

	// Try L2 disk cache first (no semaphore wait needed for fast local read).
	diskPath := filepath.Join(c.dir, diskHash(url)+".img")
	if raw, err := os.ReadFile(diskPath); err == nil && len(raw) > 0 {
		if bmp, decErr := ui.DecodeBitmapScaled(raw, maxDim); decErr == nil && bmp != nil {
			c.putMem(k, bmp)
			return bmp, true, nil
		}
		_ = os.Remove(diskPath)
	}

	if fetchFn == nil {
		return nil, false, nil
	}

	// Acquire bounded download slot.
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}

	body, code, err := fetchFn(ctx, url, "", "")
	if err != nil || code < 200 || code >= 300 || len(body) == 0 {
		if err == nil {
			err = fmt.Errorf("image HTTP %d", code)
		}
		return nil, false, err
	}

	bmp, err := ui.DecodeBitmapScaled(body, maxDim)
	if err != nil || bmp == nil {
		return nil, false, err
	}

	// Write raw bytes to disk cache best-effort.
	if mkErr := os.MkdirAll(c.dir, 0o755); mkErr == nil {
		tmp := diskPath + ".tmp"
		if wErr := os.WriteFile(tmp, body, 0o644); wErr == nil {
			_ = os.Rename(tmp, diskPath)
		}
	}

	c.putMem(k, bmp)
	return bmp, true, nil
}

// Snapshot returns a shallow map copy of url -> *ui.Bitmap (keyed by raw URL for easy UI lookup).
func (c *Cache) Snapshot() map[string]*ui.Bitmap {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]*ui.Bitmap, len(c.mem))
	for k, v := range c.mem {
		out[k] = v
	}
	return out
}

// Key exposes the composite cache key (url#maxDim) used in Snapshot maps.
func Key(url string, maxDim int) string {
	return cacheKey(url, maxDim)
}

func (c *Cache) putMem(k string, bmp *ui.Bitmap) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.mem[k]; !exists {
		c.order = append(c.order, k)
	} else {
		c.touchLocked(k)
	}
	c.mem[k] = bmp
	for len(c.order) > c.maxMem {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.mem, evict)
	}
}

func (c *Cache) touchLocked(k string) {
	for i, existing := range c.order {
		if existing == k {
			copy(c.order[i:], c.order[i+1:])
			c.order[len(c.order)-1] = k
			return
		}
	}
	c.order = append(c.order, k)
}
