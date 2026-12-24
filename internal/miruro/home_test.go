package miruro

import "testing"

func TestParseHome(t *testing.T) {
	sample := `<script>kit.start(app, el, {data:[{type:"data",data:{hero:[{id:"hero1",externalIds:{mal:["57612"],anilist:["172192"]},title:{romaji:"Kikansha S2",english:"A Returner's Magic S2"},logoUrl:"https://img/logo.png",backdropUrl:"https://img/backdrop.jpg",coverUrl:"https://img/cover.jpg",episodeCount:12,format:"TV",seasonYear:2026,status:"FINISHED",description:"Back in <i>time</i>!",episode:12,audio:"sub"}]}]})</script>
<script>resolve(2, () => [{airing:[{id:"air1",external_ids:{anilist:["21"],mal:["21"]},title:{romaji:"ONE PIECE",english:"ONE PIECE"},format:"TV",status:"RELEASING",season_year:1999,average_score:87,episode_count:null,episode_counts:{raw:1180,sub:1180,dub:1165},description:"Gold Roger",cover_url:"https://img/op.jpg",next_airing:{episode:1181,airing_at:1798985760}}],upcoming:[{id:"up1",external_ids:{anilist:["171952"]},title:{romaji:"Kage Movie",english:"Eminence Movie"},format:"MOVIE",status:"NOT_YET_RELEASED",season_year:2027,episode_count:1,episode_counts:{raw:null,sub:null,dub:null},description:"Shadow Garden",cover_url:"https://img/up.jpg"}]}])</script>`

	feed := ParseHome(sample)
	if len(feed.Hero) != 1 {
		t.Fatalf("expected 1 hero item, got %d", len(feed.Hero))
	}
	h := feed.Hero[0]
	if h.ID != "hero1" || h.AnilistID != "172192" || h.Title != "A Returner's Magic S2" {
		t.Fatalf("unexpected hero item: %+v", h)
	}
	if h.BackdropURL != "https://img/backdrop.jpg" || h.LogoURL != "https://img/logo.png" {
		t.Fatalf("missing backdrop/logo: %+v", h)
	}
	if h.Description != "Back in time !" && h.Description != "Back in time!" {
		t.Fatalf("unexpected cleaned description: %q", h.Description)
	}

	if len(feed.Airing) != 1 {
		t.Fatalf("expected 1 airing item, got %d", len(feed.Airing))
	}
	a := feed.Airing[0]
	if a.ID != "air1" || a.AnilistID != "21" || a.SubCount != 1180 || a.Score != 87 {
		t.Fatalf("unexpected airing item: %+v", a)
	}
	if a.NextAiringEp != 1181 || a.NextAiringAt != 1798985760 {
		t.Fatalf("expected next airing 1181@1798985760, got %d@%d", a.NextAiringEp, a.NextAiringAt)
	}

	if len(feed.Upcoming) != 1 {
		t.Fatalf("expected 1 upcoming item, got %d", len(feed.Upcoming))
	}
	if feed.Upcoming[0].ID != "up1" || feed.Upcoming[0].Status != "NOT_YET_RELEASED" {
		t.Fatalf("unexpected upcoming item: %+v", feed.Upcoming[0])
	}
}

func TestMatchByAnilistOrTitle(t *testing.T) {
	items := []AnimeItem{
		{ID: "m1", AnilistID: "100", Title: "Frieren: Beyond Journey's End"},
		{ID: "m2", AnilistID: "200", Title: "Frieren Season 2", Romaji: "Sousou no Frieren 2"},
	}
	got, ok := MatchByAnilistOrTitle(items, "200", "Frieren")
	if !ok || got.ID != "m2" {
		t.Fatalf("expected match by anilist ID m2, got %+v (ok=%v)", got, ok)
	}
	got, ok = MatchByAnilistOrTitle(items, "", "sousou no frieren 2")
	if !ok || got.ID != "m2" {
		t.Fatalf("expected match by romaji title m2, got %+v (ok=%v)", got, ok)
	}
}
