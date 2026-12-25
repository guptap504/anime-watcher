package cast

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"aniwatch-mygo/internal/miruro"
)

func TestCastMessageProtoRoundTripAndFraming(t *testing.T) {
	orig := CastMessage{
		ProtocolVersion: protoVersionCastV2,
		SourceID:        "sender-123",
		DestinationID:   "receiver-0",
		Namespace:       nsReceiver,
		PayloadType:     payloadTypeString,
		PayloadUTF8:     `{"type":"LAUNCH","appId":"CC1AD845","requestId":1}`,
	}
	var buf bytes.Buffer
	if err := WriteFrame(&buf, orig); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	got, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if got.ProtocolVersion != orig.ProtocolVersion ||
		got.SourceID != orig.SourceID ||
		got.DestinationID != orig.DestinationID ||
		got.Namespace != orig.Namespace ||
		got.PayloadType != orig.PayloadType ||
		got.PayloadUTF8 != orig.PayloadUTF8 {
		t.Fatalf("roundtrip mismatch:\ngot:  %+v\nwant: %+v", got, orig)
	}
}

func TestConvertToWebVTT(t *testing.T) {
	// SRT conversion
	srt := "1\r\n00:00:01,500 --> 00:00:04,250\r\nHello world!\r\n"
	gotSRT := ConvertToWebVTT(srt)
	if !strings.HasPrefix(gotSRT, "WEBVTT\n\n") || !strings.Contains(gotSRT, "00:00:01.500 --> 00:00:04.250") {
		t.Fatalf("unexpected SRT->VTT: %q", gotSRT)
	}

	// ASS conversion (strips tags, converts \N, skips drawing commands, sorts cues)
	ass := `[Script Info]
Title: Test
[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:05.00,0:00:08.50,Default,,0,0,0,,{\an8\i1}Second\Nline
Dialogue: 0,0:00:01.25,0:00:03.00,Default,,0,0,0,,First, with comma
Dialogue: 0,0:00:02.00,0:00:04.00,Signs,,0,0,0,,{\p1}m 0 0 l 10 10{\p0}
`
	gotASS := ConvertToWebVTT(ass)
	if !strings.Contains(gotASS, "00:00:01.250 --> 00:00:03.000\nFirst, with comma") {
		t.Fatalf("missing first ASS cue: %q", gotASS)
	}
	if !strings.Contains(gotASS, "00:00:05.000 --> 00:00:08.500\nSecond\nline") {
		t.Fatalf("missing second ASS cue: %q", gotASS)
	}
	if strings.Contains(gotASS, "m 0 0") || strings.Contains(gotASS, `\an8`) {
		t.Fatalf("drawing command or ASS tag leaked into VTT: %q", gotASS)
	}
	if strings.Index(gotASS, "First") > strings.Index(gotASS, "Second") {
		t.Fatalf("expected ASS cues sorted by start time: %q", gotASS)
	}
}

func TestRewriteM3U8(t *testing.T) {
	in := `#EXTM3U
#EXT-X-VERSION:3
#EXT-X-KEY:METHOD=AES-128,URI="keys/k.bin"
#EXT-X-MAP:URI="/init.mp4"
#EXTINF:6.0,
seg001.ts
#EXTINF:6.0,
https://cdn.example.com/abs/seg002.ts
`
	out := RewriteM3U8(in, "https://cdn.example.com/hls/ep1/index.m3u8", "http://192.168.1.10:8888/s/tok/proxy?u=")
	wantKey := `URI="http://192.168.1.10:8888/s/tok/proxy?u=` + url.QueryEscape("https://cdn.example.com/hls/ep1/keys/k.bin") + `"`
	wantMap := `URI="http://192.168.1.10:8888/s/tok/proxy?u=` + url.QueryEscape("https://cdn.example.com/init.mp4") + `"`
	wantSeg1 := "http://192.168.1.10:8888/s/tok/proxy?u=" + url.QueryEscape("https://cdn.example.com/hls/ep1/seg001.ts")
	wantSeg2 := "http://192.168.1.10:8888/s/tok/proxy?u=" + url.QueryEscape("https://cdn.example.com/abs/seg002.ts")

	for _, want := range []string{wantKey, wantMap, wantSeg1, wantSeg2} {
		if !strings.Contains(out, want) {
			t.Fatalf("rewritten m3u8 missing %q:\n%s", want, out)
		}
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProxyHandlersSplitAudioCORSAndSubtitles(t *testing.T) {
	var seenReferer, seenOrigin string
	p := NewProxy(nil)
	p.httpClient = &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			seenReferer = r.Header.Get("Referer")
			seenOrigin = r.Header.Get("Origin")
			if strings.HasSuffix(r.URL.Path, ".ass") {
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{"Content-Type": []string{"text/plain"}},
					Body:       io.NopCloser(strings.NewReader("[Events]\nDialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Hi TV")),
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/vnd.apple.mpegurl"}},
				Body:       io.NopCloser(strings.NewReader("#EXTM3U\n#EXTINF:4.0,\nchunk1.ts\n")),
			}, nil
		}),
	}
	p.activeToken = "abc123"
	p.activeStream = miruro.PlayableStream{
		Label:    "1080p",
		Height:   1080,
		URL:      "https://cdn.test/v/video.m3u8",
		AudioURL: "https://cdn.test/a/audio.m3u8",
		SubURL:   "https://cdn.test/s/en.ass",
		Referer:  "https://miruro.cx/",
		Origin:   "https://miruro.cx",
		IsHLS:    true,
	}

	// 1. OPTIONS preflight returns CORS + 204
	reqOpt := httptest.NewRequest(http.MethodOptions, "http://192.168.1.9:9999/s/abc123/master.m3u8", nil)
	recOpt := httptest.NewRecorder()
	p.handle(recOpt, reqOpt)
	if recOpt.Code != http.StatusNoContent || recOpt.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("OPTIONS failed: code=%d cors=%q", recOpt.Code, recOpt.Header().Get("Access-Control-Allow-Origin"))
	}

	// 2. master.m3u8 synthesizes split audio + video HLS master
	reqM := httptest.NewRequest(http.MethodGet, "http://192.168.1.9:9999/s/abc123/master.m3u8", nil)
	recM := httptest.NewRecorder()
	p.handle(recM, reqM)
	bodyM := recM.Body.String()
	if recM.Code != 200 || !strings.Contains(bodyM, `TYPE=AUDIO`) || !strings.Contains(bodyM, url.QueryEscape("https://cdn.test/a/audio.m3u8")) {
		t.Fatalf("unexpected master.m3u8: code=%d body=%s", recM.Code, bodyM)
	}

	// 3. proxy injects Referer/Origin and rewrites nested chunk1.ts
	reqP := httptest.NewRequest(http.MethodGet, "http://192.168.1.9:9999/s/abc123/proxy?u="+url.QueryEscape("https://cdn.test/v/video.m3u8"), nil)
	recP := httptest.NewRecorder()
	p.handle(recP, reqP)
	if recP.Code != 200 || seenReferer != "https://miruro.cx/" || seenOrigin != "https://miruro.cx" {
		t.Fatalf("proxy header injection failed: code=%d ref=%q orig=%q", recP.Code, seenReferer, seenOrigin)
	}
	if !strings.Contains(recP.Body.String(), url.QueryEscape("https://cdn.test/v/chunk1.ts")) {
		t.Fatalf("proxy did not rewrite nested segment: %s", recP.Body.String())
	}

	// 4. subs.vtt converts ASS -> WebVTT with text/vtt & CORS
	reqS := httptest.NewRequest(http.MethodGet, "http://192.168.1.9:9999/s/abc123/subs.vtt", nil)
	recS := httptest.NewRecorder()
	p.handle(recS, reqS)
	if recS.Code != 200 || !strings.Contains(recS.Header().Get("Content-Type"), "text/vtt") || !strings.Contains(recS.Body.String(), "Hi TV") {
		t.Fatalf("subs.vtt failed: code=%d ct=%q body=%q", recS.Code, recS.Header().Get("Content-Type"), recS.Body.String())
	}
}

func TestParseDNSSDTXTLineAndManualAddress(t *testing.T) {
	kv := parseDNSSDTXTLine(`id=abc123 md=Chromecast\ Ultra fn=Living\ Room\ TV`)
	if kv["id"] != "abc123" || kv["md"] != "Chromecast Ultra" || kv["fn"] != "Living Room TV" {
		t.Fatalf("unexpected TXT parse: %+v", kv)
	}
	dev, err := DeviceFromAddress("192.168.1.45")
	if err != nil || dev.Host != "192.168.1.45" || dev.Port != 8009 {
		t.Fatalf("unexpected manual device: %+v err=%v", dev, err)
	}
	dev2, err := DeviceFromAddress("192.168.1.45:8010")
	if err != nil || dev2.Port != 8010 {
		t.Fatalf("unexpected custom port device: %+v err=%v", dev2, err)
	}
}

func TestReceiverAndMediaStatusParsing(t *testing.T) {
	c := NewClient()
	c.launchWaitCh = make(chan string, 1)
	c.status.Connected = true
	c.status.HasSubTrack = true

	c.handleReceiverStatus(`{"type":"RECEIVER_STATUS","status":{"applications":[{"appId":"CC1AD845","sessionId":"sess-1","transportId":"tr-1"}],"volume":{"level":0.65,"muted":true}}}`)
	if c.transportID != "tr-1" || c.sessionID != "sess-1" {
		t.Fatalf("expected transportId=tr-1 sessionId=sess-1, got %q %q", c.transportID, c.sessionID)
	}
	st := c.Status()
	if !st.Muted || int(st.Volume) != 65 {
		t.Fatalf("expected muted=true vol=65, got %+v", st)
	}

	c.handleMediaStatus(`{"type":"MEDIA_STATUS","status":[{"mediaSessionId":7,"currentItemId":2,"playerState":"PAUSED","currentTime":125.5,"activeTrackIds":[1],"media":{"contentId":"http://192.168.1.9:9999/s/tok/ep/6/master.m3u8","duration":1440.0},"items":[{"itemId":1,"customData":{"episode":"5"}},{"itemId":2,"customData":{"episode":"6"}}]}]}`)
	st = c.Status()
	if st.MediaSessionID != 7 || st.PlayerState != "PAUSED" || st.CurrentTime != 125.5 || st.Duration != 1440.0 || !st.SubActive || st.CurrentEpisode != "6" {
		t.Fatalf("unexpected media status: %+v", st)
	}
}

func TestProxyLazyEpisodeResolutionAndEmptySubsFallback(t *testing.T) {
	var resolveCalls atomic.Int32
	p := NewProxy(nil)
	p.httpClient = &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/vnd.apple.mpegurl"}},
				Body:       io.NopCloser(strings.NewReader("#EXTM3U\n#EXTINF:5.0,\nseg1.ts\n")),
			}, nil
		}),
	}
	p.activeToken = "qtok"
	p.epStreams = map[string]miruro.PlayableStream{}
	p.epSubVTT = map[string]string{}
	p.epFlights = map[string]*resolveFlight{}
	p.epResolver = func(_ context.Context, ep string) (miruro.PlayableStream, error) {
		resolveCalls.Add(1)
		return miruro.PlayableStream{
			URL:   "https://cdn.test/ep" + ep + "/index.m3u8",
			IsHLS: true,
		}, nil
	}

	// First request for ep 2 resolves lazily and rewrites segment under /s/qtok/ep/2/proxy?u=...
	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.9:9999/s/qtok/ep/2/master.m3u8", nil)
	rec := httptest.NewRecorder()
	p.handle(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/s/qtok/ep/2/proxy?u=") {
		t.Fatalf("lazy master failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Second request (subs.vtt for ep 2) hits cached stream (0 extra resolve calls) and returns valid empty WebVTT.
	reqSub := httptest.NewRequest(http.MethodGet, "http://192.168.1.9:9999/s/qtok/ep/2/subs.vtt", nil)
	recSub := httptest.NewRecorder()
	p.handle(recSub, reqSub)
	if recSub.Code != 200 || !strings.HasPrefix(recSub.Body.String(), "WEBVTT") {
		t.Fatalf("empty subs fallback failed: code=%d body=%q", recSub.Code, recSub.Body.String())
	}
	if resolveCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 lazy resolve call, got %d", resolveCalls.Load())
	}
}
