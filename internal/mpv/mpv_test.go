package mpv

import (
	"slices"
	"testing"

	"aniwatch-mygo/internal/miruro"
)

func TestFitVideoSize(t *testing.T) {
	w1, h1 := FitVideoSize(1000, 500, 1920, 1080)
	if h1 != 500 || w1 < 888 || w1 > 890 {
		t.Fatalf("got (%v, %v), want (~888.9, 500)", w1, h1)
	}
	w2, h2 := FitVideoSize(640, 600, 1920, 1080)
	if w2 != 640 || h2 != 360 {
		t.Fatalf("got (%v, %v), want (640, 360)", w2, h2)
	}
}

func TestComputeRenderDims(t *testing.T) {
	w, h := ComputeRenderDims(2560, 1440, 1920, 1080)
	if w != 1280 || h != 720 {
		t.Fatalf("got (%d, %d), want (1280, 720)", w, h)
	}
	w2, h2 := ComputeRenderDims(50, 50, 1920, 1080)
	if w2 < 160 || h2 < 90 || w2%2 != 0 || h2%2 != 0 {
		t.Fatalf("unexpected clamped dims: (%d, %d)", w2, h2)
	}
}

func TestBuildIINAArgs(t *testing.T) {
	st := miruro.PlayableStream{
		URL:      "https://cdn.example/master.m3u8",
		Referer:  "https://ref.example/",
		Origin:   "https://ref.example",
		AudioURL: "https://cdn.example/audio.m3u8",
		SubURL:   "https://sub.example/en.vtt",
		IsHLS:    true,
	}
	args := BuildIINAArgs(st, "Frieren — Episode 1", 95.5)
	for _, want := range []string{
		"--no-stdin",
		"--mpv-resume-playback=no",
		"--mpv-referrer=https://ref.example/",
		"--mpv-http-header-fields=Origin: https://ref.example",
		`--mpv-audio-files=https\://cdn.example/audio.m3u8`,
		`--mpv-sub-files=https\://sub.example/en.vtt`,
		"--mpv-force-media-title=Frieren — Episode 1",
		"--mpv-start=95.500",
		"https://cdn.example/master.m3u8",
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing arg %q in %v", want, args)
		}
	}
}
