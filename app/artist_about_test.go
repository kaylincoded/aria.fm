package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// aboutAnswer is an artist answer in the shape the live query has, with
// the biography given.
func aboutAnswer(t *testing.T, bio, kind string) string {
	t.Helper()
	text, err := json.Marshal(bio)
	if err != nil {
		t.Fatal(err)
	}
	return `{"data":{"artistUnion":{"profile":{"name":"Ninth Key","biography":{"text":` + string(text) + `,"type":"` + kind + `"},
"externalLinks":{"items":[{"name":"FACEBOOK","url":"https://facebook.com/NinthKeyOfficial/"},{"name":"TWITTER","url":"http://twitter.com/x"},
{"name":"HOMEPAGE","url":"https://www.ninthkey.example/a"},{"name":"INSTAGRAM","url":"javascript:alert(1)"},{"name":"TIKTOK","url":"file:///etc/passwd"},{"name":"TIKTOK","url":"steam://run/1"},
{"name":"WIKIPEDIA","url":"https://en.wikipedia.org@evil.example/"},{"name":"YOUTUBE","url":"https://"}]}},
"stats":{"followers":85746,"monthlyListeners":912976,"topCities":{"items":[{"city":"Chicago","country":"US","numberOfListeners":12125},{"city":"","country":"AU","numberOfListeners":3}]}}}}}`
}

func TestParseBio(t *testing.T) {
	run := func(s string) types.BioRun { return types.BioRun{Text: s} }
	for _, c := range []struct {
		name, in string
		want     []types.BioParagraph
		by       string
	}{
		{"none", " \n ", nil, ""},
		{"entities", `It&#39;s rock &amp; roll &#x1f5a4;`, []types.BioParagraph{{run("It's rock & roll 🖤")}}, ""},
		{"a bare ampersand", `Rock & Roll`, []types.BioParagraph{{run("Rock & Roll")}}, ""},
		{"an artist and a search", `From <a href="svc:artist:0oSG">David &amp; co</a>, on <a href="svc:search:label%3A%22EMI%22">EMI</a>.`,
			[]types.BioParagraph{{run("From "), {Text: "David & co", ArtistID: "0oSG"}, run(", on EMI.")}}, ""},
		{"paragraphs, lines and a credit", "One.\r\n\nTwo.\nStill two.\n \n\nThree. ~ Stephen Thomas Erlewine, Rovi",
			[]types.BioParagraph{{run("One.")}, {run("Two.\nStill two.")}, {run("Three.")}}, "Stephen Thomas Erlewine, Rovi"},
		{"a credit after a link", `With <a href="svc:artist:1a">Meghan</a>). ~ John Bush &amp; Co, Rovi`,
			[]types.BioParagraph{{run("With "), {Text: "Meghan", ArtistID: "1a"}, run(").")}}, "John Bush & Co, Rovi"},
		{"markup is dropped, words kept", `<b>Loud</b><script>x</script> &lt;b&gt; 3 < 4`, []types.BioParagraph{{run("Loudx <b> 3 < 4")}}, ""},
		{"a link elsewhere is words", `See <a href="https://evil.example">this</a>`, []types.BioParagraph{{run("See this")}}, ""},
		{"a link left open", `See <a href="svc:artist:1a">this`, []types.BioParagraph{{run("See this")}}, ""},
	} {
		got, by := parseBio(c.in)
		if !reflect.DeepEqual(got, c.want) || by != c.by {
			t.Errorf("%s: got %q by %q, want %q by %q", c.name, got, by, c.want, c.by)
		}
	}
}

// Only web addresses are links, whatever the field holds, and what the
// service does not name is called by its host.
func TestArtistAboutFromTheAnswer(t *testing.T) {
	ov, err := parseArtistOverview([]byte(aboutAnswer(t, "Two of us.", "AUTOBIOGRAPHY")))
	if err != nil {
		t.Fatal(err)
	}
	if ov.MonthlyListeners != 912976 || ov.About.Followers != 85746 {
		t.Errorf("listeners %d, followers %d", ov.MonthlyListeners, ov.About.Followers)
	}
	if !ov.About.BioOwn || ov.About.BioBy != "" {
		t.Errorf("an autobiography is by %q, own %v", ov.About.BioBy, ov.About.BioOwn)
	}
	want := []types.ArtistLink{
		{Name: "Facebook", URL: "https://facebook.com/NinthKeyOfficial/"},
		{Name: "X", URL: "https://twitter.com/x"},
		{Name: "ninthkey.example", URL: "https://www.ninthkey.example/a"},
	}
	if !reflect.DeepEqual(ov.About.Links, want) {
		t.Errorf("links %+v, want %+v", ov.About.Links, want)
	}
	if want := []types.ArtistCity{{Name: "Chicago", Country: "US", Listeners: 12125}}; !reflect.DeepEqual(ov.About.Cities, want) {
		t.Errorf("cities %+v, want %+v", ov.About.Cities, want)
	}
}

// An artist with no biography still has the type, as the live answer does.
func TestNoBiographyIsNobodys(t *testing.T) {
	ov, err := parseArtistOverview([]byte(aboutAnswer(t, "", "AUTOBIOGRAPHY")))
	if err != nil {
		t.Fatal(err)
	}
	if ov.About.BioOwn || len(ov.About.Bio) != 0 {
		t.Errorf("got %+v", ov.About)
	}
}

func TestGetArtistAboutIsCached(t *testing.T) {
	fastOverviewRetries(t)
	p := &overviewPlayer{bodies: []string{aboutAnswer(t, "Two of us.", "AUTOBIOGRAPHY")}}
	a := overviewApp(t, p)
	first, err := a.GetArtistAbout("x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.urls[0], "queryNpvArtist") {
		t.Errorf("asked %s, want the query without the discography", p.urls[0])
	}
	if a.metaStore == nil {
		t.Skip("no store")
	}
	data, ok, _ := a.metaStore.GetEntity("artist_about", "x")
	var cached types.ArtistAbout
	if !ok || json.Unmarshal([]byte(data), &cached) != nil || !reflect.DeepEqual(&cached, first) {
		t.Errorf("cached %q, want %+v", data, first)
	}
}

// An answer with nothing in it must not pin an empty page.
func TestGetArtistAboutDoesNotCacheNothing(t *testing.T) {
	a := overviewApp(t, &overviewPlayer{bodies: []string{overviewOK}})
	about, err := a.GetArtistAbout("x")
	if err != nil || !about.Empty() {
		t.Fatalf("got %+v, %v", about, err)
	}
	if a.metaStore != nil {
		if data, ok, _ := a.metaStore.GetEntity("artist_about", "x"); ok {
			t.Errorf("cached %q", data)
		}
	}
}
