package miruro

import "testing"

func TestURLEncodeQuery(t *testing.T) {
	if got := URLEncodeQuery("frieren beyond"); got != "frieren+beyond" {
		t.Fatalf("got %q, want %q", got, "frieren+beyond")
	}
	if got := URLEncodeQuery("re:zero"); got != "re%3Azero" {
		t.Fatalf("got %q, want %q", got, "re%3Azero")
	}
	if got := SearchURL("  one piece "); got != "https://miruro.cx/search?q=one+piece" {
		t.Fatalf("got %q", got)
	}
}

func TestParseSearchResults(t *testing.T) {
	sample := `data:{items:[{id:"abc123",external_ids:{mal:["52991"],anilist:["154587"]},title:{romaji:"Sousou no Frieren",english:"Frieren: Beyond Journey's End"},format:"TV",status:"FINISHED",episode_count:28,episode_counts:{raw:28,sub:28,dub:28},season_year:2023,average_score:91,description:"An elf mage.<br><i>New journey.</i>",cover_url:"https://img.example/cover.jpg"},{id:"def456",external_ids:{mal:["1"],anilist:["2"]},title:{romaji:"Cowboy Bebop",english:""},format:"TV",status:"FINISHED",episode_count:26,episode_counts:{sub:26,dub:26},season_year:1998,average_score:86,description:"Space bounty hunters.",cover_url:"https://img.example/cb.jpg"}],entityItems:[]}`
	items := ParseSearchResults(sample)
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].ID != "abc123" || items[0].Title != "Frieren: Beyond Journey's End" {
		t.Fatalf("unexpected item[0]: %+v", items[0])
	}
	if items[0].AnilistID != "154587" || items[0].MalID != "52991" {
		t.Fatalf("unexpected external ids: %+v", items[0])
	}
	if items[0].Year != 2023 || items[0].Score != 91 || items[0].SubCount != 28 || items[0].DubCount != 28 {
		t.Fatalf("unexpected numeric fields: %+v", items[0])
	}
	if items[0].Description != "An elf mage. New journey." {
		t.Fatalf("description = %q", items[0].Description)
	}
	if items[0].CoverURL != "https://img.example/cover.jpg" {
		t.Fatalf("cover = %q", items[0].CoverURL)
	}
	if items[1].ID != "def456" || items[1].Title != "Cowboy Bebop" {
		t.Fatalf("unexpected item[1]: %+v", items[1])
	}
}

func TestParseEpisodes(t *testing.T) {
	html := `a.number=10;b.number=2,{number:1,number:12.5,number:2,number:12}`
	eps := ParseEpisodes(html)
	want := []string{"1", "2", "10", "12", "12.5"}
	if len(eps) != len(want) {
		t.Fatalf("got %v, want %v", eps, want)
	}
	for i := range want {
		if eps[i] != want[i] {
			t.Fatalf("eps[%d] = %q, want %q", i, eps[i], want[i])
		}
	}
}

func TestParseMediaTracks(t *testing.T) {
	html := `
    c[0]={language:"ar",label:"Arabic",file:"https://sub.example/ar.vtt",default:true};
    c[1]={language:"en",label:"English",file:"https://sub.example/en.vtt",default:true};
    tracks:[{track:"ssub",providers:[{provider:"sun",subtitles:c,servers:[{server:"icarus-1",headers:{Origin:"https://ultra.cc",Referer:"https://ultra.cc/"},streams:[{url:"https://cdn.example/master.m3u8",format:"hls",quality:null}]}]}]},{track:"dub",providers:[{provider:"moon",subtitles:[],servers:[{server:"dub-1",headers:{Referer:"https://dubref.cc/embed"},streams:[{url:"https://cdn.example/dub.mp4",format:"mp4",quality:"1080p"}]}]}]}],config:{}
	`
	subStreams := ParseMediaTracks(html, "sub")
	if len(subStreams) != 1 {
		t.Fatalf("len(subStreams) = %d, want 1", len(subStreams))
	}
	if subStreams[0].Server != "icarus-1" || !subStreams[0].IsHLS || subStreams[0].Referer != "https://ultra.cc/" || subStreams[0].Origin != "https://ultra.cc" || subStreams[0].SubURL != "https://sub.example/en.vtt" {
		t.Fatalf("unexpected sub stream: %+v", subStreams[0])
	}

	dubStreams := ParseMediaTracks(html, "dub")
	if len(dubStreams) != 1 {
		t.Fatalf("len(dubStreams) = %d, want 1", len(dubStreams))
	}
	if dubStreams[0].Server != "dub-1" || dubStreams[0].IsHLS || dubStreams[0].Origin != "https://dubref.cc" || dubStreams[0].Quality != "1080p" {
		t.Fatalf("unexpected dub stream: %+v", dubStreams[0])
	}
}

func TestParseMediaTracksInlineSubtitle(t *testing.T) {
	html := `tracks:[{track:"sub",providers:[{provider:"kiwi",subtitles:[{language:"es",label:"Spanish",file:"https://s/es.vtt"},{language:"en-US",label:"English",file:"https://s/en.vtt",default:true}],servers:[{server:"s1",headers:{Referer:"https://r.example/p"},streams:[{url:"https://v.example/a.m3u8",format:"hls"}]}]}]}]`
	subStreams := ParseMediaTracks(html, "sub")
	if len(subStreams) != 1 || subStreams[0].SubURL != "https://s/en.vtt" {
		t.Fatalf("unexpected inline sub parse: %+v", subStreams)
	}
}

func TestParseM3u8(t *testing.T) {
	m3u8 := `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aud",NAME="jpn",DEFAULT=YES,URI="audio/jpn.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
360/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=4500000,RESOLUTION=1920x1080
/abs/1080.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2000000,RESOLUTION=1280x720
https://other.cdn/720.m3u8
`
	parsed := ParseM3u8(m3u8, "https://cdn.example/hls/master.m3u8?tok=1")
	if parsed.AudioURL != "https://cdn.example/hls/audio/jpn.m3u8" {
		t.Fatalf("audio_url = %q", parsed.AudioURL)
	}
	if len(parsed.Variants) != 3 {
		t.Fatalf("len(variants) = %d, want 3", len(parsed.Variants))
	}
	if parsed.Variants[0].Label != "1080p" || parsed.Variants[0].URL != "https://cdn.example/abs/1080.m3u8" {
		t.Fatalf("v[0] = %+v", parsed.Variants[0])
	}
	if parsed.Variants[1].Label != "720p" || parsed.Variants[1].URL != "https://other.cdn/720.m3u8" {
		t.Fatalf("v[1] = %+v", parsed.Variants[1])
	}
	if parsed.Variants[2].Label != "360p" || parsed.Variants[2].URL != "https://cdn.example/hls/360/index.m3u8" {
		t.Fatalf("v[2] = %+v", parsed.Variants[2])
	}
}
