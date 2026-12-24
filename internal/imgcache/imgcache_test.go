package imgcache

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"sync/atomic"
	"testing"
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
