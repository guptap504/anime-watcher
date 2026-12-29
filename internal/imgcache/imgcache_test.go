package imgcache

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 229, G: 9, B: 20, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCacheMemoryAndDisk(t *testing.T) {
	dir := t.TempDir()
	pngBytes := makeTinyPNG(t)

	var fetches atomic.Int32
	fetchFn := func(ctx context.Context, url, ref, orig string) ([]byte, int, error) {
		fetches.Add(1)
		return pngBytes, 200, nil
	}

	c1 := New(dir, 4, 2)
	bmp, ok, err := c1.LoadOrFetch(context.Background(), "https://example.com/poster.png", 100, fetchFn)
	if err != nil || !ok || bmp == nil {
		t.Fatalf("first fetch failed: ok=%v err=%v", ok, err)
	}
	if fetches.Load() != 1 {
		t.Fatalf("expected 1 network fetch, got %d", fetches.Load())
	}

	// Second call hits L1 memory.
	bmp2, ok, err := c1.LoadOrFetch(context.Background(), "https://example.com/poster.png", 100, fetchFn)
	if err != nil || !ok || bmp2 != bmp {
		t.Fatalf("expected L1 hit")
	}
	if fetches.Load() != 1 {
		t.Fatalf("expected still 1 network fetch, got %d", fetches.Load())
	}

	// Fresh Cache instance pointing to same dir hits L2 disk with zero network fetches.
	c2 := New(dir, 4, 2)
	bmp3, ok, err := c2.LoadOrFetch(context.Background(), "https://example.com/poster.png", 100, fetchFn)
	if err != nil || !ok || bmp3 == nil {
		t.Fatalf("expected L2 disk hit: ok=%v err=%v", ok, err)
	}
	if fetches.Load() != 1 {
		t.Fatalf("expected 0 extra network fetches after disk hit, got %d", fetches.Load())
	}
}

func TestPruneDiskTTLAndSizeCap(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	writeImg := func(name string, size int, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, bytes.Repeat([]byte("x"), size), 0o644); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(-age)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
		return p
	}

	expired := writeImg("old.img", 100, 40*24*time.Hour)
	oldestKept := writeImg("lru1.img", 100, 10*24*time.Hour)
	middleKept := writeImg("lru2.img", 100, 5*24*time.Hour)
	newestKept := writeImg("lru3.img", 100, 1*time.Hour)

	c := New(dir, 4, 2)
	removed, freed := c.PruneDisk(200, 30*24*time.Hour)
	if removed != 2 || freed != 200 {
		t.Fatalf("expected 2 files / 200 bytes pruned (1 expired + 1 LRU), got removed=%d freed=%d", removed, freed)
	}
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatalf("expected expired file removed")
	}
	if _, err := os.Stat(oldestKept); !os.IsNotExist(err) {
		t.Fatalf("expected oldest LRU file removed")
	}
	if _, err := os.Stat(middleKept); err != nil {
		t.Fatalf("expected middle file kept: %v", err)
	}
	if _, err := os.Stat(newestKept); err != nil {
		t.Fatalf("expected newest file kept: %v", err)
	}

	files, total := c.DiskUsage()
	if files != 2 || total != 200 {
		t.Fatalf("expected DiskUsage (2, 200), got (%d, %d)", files, total)
	}
	clrCount, clrBytes := c.Clear()
	if clrCount != 2 || clrBytes != 200 {
		t.Fatalf("expected Clear (2, 200), got (%d, %d)", clrCount, clrBytes)
	}
	if f2, b2 := c.DiskUsage(); f2 != 0 || b2 != 0 {
		t.Fatalf("expected empty disk cache after Clear, got (%d, %d)", f2, b2)
	}
}
