package youtube

import "testing"

func TestRankPicksTheRecord(t *testing.T) {
	song := Song{Artist: "Justice", Title: "D.A.N.C.E.", Number: 3, Seconds: 242}
	got := Rank(song, []Hit{
		{ID: "video", Title: "Justice - D.A.N.C.E. (Official Video)", Channel: "Justice", Seconds: 181},
		{ID: "lyrics", Title: "Justice - D.A.N.C.E. (Lyrics)", Channel: "7clouds", Seconds: 243},
		{ID: "record", Title: "Justice - D.A.N.C.E. (Official Audio)", Channel: "Justice", Seconds: 243},
		{ID: "remix", Title: "Justice - D.A.N.C.E. (remix)", Channel: "Justice", Seconds: 243},
		{ID: "other", Title: "Dance", Channel: "Someone", Seconds: 242},
	})
	if len(got) != 3 || got[0].ID != "record" || !got[0].Sure || got[1].Sure || got[2].Sure {
		t.Fatalf("%+v", got)
	}
	if FileName(Song{Title: `A/B: "C"?`, Number: 7}) != "07 A_B_ _C__" {
		t.Fatal(FileName(Song{Title: `A/B: "C"?`, Number: 7}))
	}
}

func TestOfficialChannelsAreSure(t *testing.T) {
	song := Song{Artist: "Beartooth", Title: "Doubt Me", Seconds: 190.8}
	got := Rank(song, []Hit{
		{ID: "a", Title: "Will Deely & Zach Huston - Doubt Me (Official Guitar Playthrough)", Channel: "BEARTOOTHband", Seconds: 191},
		{ID: "b", Title: "Doubt Me (Live)", Channel: "BEARTOOTHband", Seconds: 192},
		{ID: "c", Title: "Beartooth - Doubt Me (Official Music Video)", Channel: "BEARTOOTHband", Seconds: 194},
		{ID: "d", Title: "Beartooth - Doubt Me Lyrics", Channel: "Unicorn Pretty Pants", Seconds: 191},
		{ID: "e", Title: "Beartooth - Doubt Me [Smooth Mix]", Channel: "BEARTOOTHband", Seconds: 191},
	})
	for _, h := range got {
		if h.Sure != (h.ID == "c") {
			t.Fatalf("%+v", got)
		}
	}
}

func TestBotCheckIsSaidPlainly(t *testing.T) {
	printed := "WARNING: x\nERROR: [youtube] abc: Sign in to confirm you\u2019re not a bot. Use --cookies-from-browser\n"
	if err := toolError("yt-dlp", printed); err != ErrBlocked {
		t.Fatal(err)
	}
}
