package withered

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return data
}

func page(t *testing.T, name string) Page {
	t.Helper()
	p, err := ParsePage(fixture(t, name))
	require.NoError(t, err)
	return p
}

func TestParsePageRecipes(t *testing.T) {
	p := page(t, "walking-corpse.html")
	assert.Equal(t, [][]string{
		{"F-rank Undead", "Beast Family"},
		{"Slime", "Cruel Cucumber"},
	}, p.Recipes)
	assert.False(t, p.NoSynthesis)
	assert.Empty(t, p.Scout)
	assert.True(t, p.ScoutPending)
}

func TestParsePageNoSynthesisAndScout(t *testing.T) {
	p := page(t, "slime.html")
	assert.Empty(t, p.Recipes)
	assert.True(t, p.NoSynthesis)
	assert.Equal(t, []Spot{
		{Location: "Witherwood Plains", Times: []string{"Day", "Night"}},
		{Location: "The Sogswamp", Times: []string{"Night"}},
	}, p.Scout)
	assert.False(t, p.ScoutPending)
}

func TestParsePageUnconfirmed(t *testing.T) {
	p := page(t, "lips.html")
	assert.Empty(t, p.Recipes, "a note row is not a recipe")
	assert.False(t, p.NoSynthesis)
	assert.True(t, p.ScoutPending)
}

func TestParsePageUnrecognized(t *testing.T) {
	_, err := ParsePage(fixture(t, "unrecognized.html"))
	assert.ErrorIs(t, err, ErrUnrecognizedPage)
}

func TestArchiveID(t *testing.T) {
	tests := map[string]string{
		"https://game8.co/games/Dragon-Quest-Monsters-The-Withered-World/archives/641271":  "641271",
		"https://game8.co/games/Dragon-Quest-Monsters-The-Withered-World/archives/641271/": "641271",
		"https://game8.co/games/x/archives/12ab":                                           "",
		"https://game8.co/games/x":                                                         "",
		"":                                                                                 "",
	}
	for in, want := range tests {
		assert.Equal(t, want, archiveID(in), in)
	}
}

func testData(t *testing.T) *Data {
	t.Helper()
	list, err := DecodeList(fixture(t, "list.json"))
	require.NoError(t, err)
	return &Data{List: *list, Pages: map[string]Page{
		"100": page(t, "slime.html"),
		"300": page(t, "walking-corpse.html"),
		"200": page(t, "lips.html"),
		"400": page(t, "goonache.html"),
	}}
}

func TestBuild(t *testing.T) {
	b, err := Build(testData(t))
	require.NoError(t, err)

	names := []string{}
	for _, m := range b.Monsters() {
		names = append(names, m.Name)
	}
	assert.Equal(t, []string{"Slime", "Walking Corpse", "Lips", "Goonache Goodie"}, names,
		"list order is kept and monsters without a page are skipped")

	slime, ok := b.Monster(100)
	require.True(t, ok)
	assert.True(t, slime.Scoutable)
	assert.Equal(t, bestiary.Habitat{Field: "Witherwood Plains (Day, Night), The Sogswamp (Night)"}, slime.Habitat)
	assert.Empty(t, slime.Recipes)
	assert.Empty(t, slime.Unconfirmed, "the page says it can't be synthesized")
	assert.Zero(t, slime.ListNumber)

	corpse, ok := b.Monster(300)
	require.True(t, ok)
	assert.False(t, corpse.Scoutable)
	assert.Equal(t, []string{bestiary.UnconfirmedScouting}, corpse.Unconfirmed)
	assert.Equal(t, []bestiary.Recipe{
		{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{
			{Kind: bestiary.IngredientFamily, Name: "Undead", Rank: "F"},
			{Kind: bestiary.IngredientFamily, Name: "Beast"},
		}},
		{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{
			{Kind: bestiary.IngredientMonster, Name: "Slime", Number: 100},
			{Kind: bestiary.IngredientMonster, Name: "Cruel Cucumber"},
		}},
	}, corpse.Recipes)

	lips, ok := b.MonsterByName("Lips")
	require.True(t, ok, "names are trimmed")
	assert.Equal(t, 7, lips.ListNumber)
	assert.Equal(t, []string{bestiary.UnconfirmedRecipes, bestiary.UnconfirmedScouting}, lips.Unconfirmed)

	goonache, ok := b.Monster(400)
	require.True(t, ok)
	assert.Equal(t, 200, goonache.Recipes[0].Parents[1].Number, "parents resolve by trimmed name")

	f, ok := b.Family("Undead")
	require.True(t, ok)
	assert.Equal(t, "https://img.game8.jp/undead.png", f.ImageURL)
	assert.True(t, b.IsFamily("???"), "every family in the filter is listed, even without members")
	assert.Len(t, b.UsedIn(100), 2, "Slime is used by Walking Corpse and Goonache Goodie")
}

func TestHabitatFallsBackToListLocation(t *testing.T) {
	d := testData(t)
	d.Pages["100"] = Page{NoSynthesis: true}
	b, err := Build(d)
	require.NoError(t, err)
	slime, _ := b.Monster(100)
	assert.Equal(t, "Witherwood Plains", slime.Habitat.Field)
	assert.True(t, slime.Scoutable)
}

func TestHabitatSharedTimes(t *testing.T) {
	h := habitat([]Spot{
		{Location: "A", Times: []string{"Day", "Night"}},
		{Location: "B", Times: []string{"Day", "Night"}},
	}, "")
	assert.Equal(t, bestiary.Habitat{Field: "A, B", TimeOfDay: "Day, Night"}, h)
}

func TestDecodeList(t *testing.T) {
	_, err := DecodeList([]byte(`not json`))
	assert.ErrorContains(t, err, "decode list")
	_, err = DecodeList([]byte(`{"collectionArraySchema":{"collectionItems":[]}}`))
	assert.ErrorContains(t, err, "no monsters")
}

func TestDataRoundTrip(t *testing.T) {
	d := testData(t)
	raw, err := EncodeData(d)
	require.NoError(t, err)
	back, err := DecodeData(raw)
	require.NoError(t, err)
	assert.Equal(t, d, back)

	_, err = DecodeData([]byte(`{}`))
	assert.ErrorContains(t, err, "no monsters")
}

func TestSnapshot(t *testing.T) {
	b, err := Snapshot()
	require.NoError(t, err)
	assert.Greater(t, b.Len(), 100)

	withRecipes := 0
	for _, m := range b.Monsters() {
		if len(m.Recipes) > 0 {
			withRecipes++
		}
		for _, r := range m.Recipes {
			for _, p := range r.Parents {
				if p.Kind == bestiary.IngredientFamily {
					assert.True(t, b.IsFamily(p.Name), "%s needs unknown family %q", m.Name, p.Name)
				}
			}
		}
	}
	assert.Greater(t, withRecipes, 50)
}

// upstream serves the fixtures as game8 would, requiring the referer on the
// list request.
func upstream(t *testing.T, pages map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	list := string(fixture(t, "list.json"))
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/list.json" {
			if r.Header.Get("Referer") != "https://game8.co/ref" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(list))
			return
		}
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		name, ok := pages[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(fixture(t, name))
	}))
	t.Cleanup(srv.Close)
	// Point the list's page URLs at the test server.
	list = strings.ReplaceAll(list, "https://game8.co/", srv.URL+"/")
	return srv, &hits
}

func testClient(srv *httptest.Server) *Client {
	u, _ := url.Parse(srv.URL)
	return NewClient(
		WithHTTPClient(srv.Client()),
		WithListURL(srv.URL+"/list.json"),
		WithReferer("https://game8.co/ref"),
		withPageHost(u.Host),
		WithConcurrency(2),
	)
}

var allPages = map[string]string{
	"100": "slime.html",
	"300": "walking-corpse.html",
	"200": "lips.html",
	"400": "goonache.html",
}

func TestClientFetchDataBuilds(t *testing.T) {
	srv, _ := upstream(t, allPages)
	d, err := testClient(srv).FetchData(t.Context())
	require.NoError(t, err)
	b, err := Build(d)
	require.NoError(t, err)
	assert.Equal(t, 4, b.Len(), "FetchData+Build is the game8 pull alone")
	corpse, ok := b.Monster(300)
	require.True(t, ok)
	assert.Len(t, corpse.Recipes, 2)
}

func TestClientFetchMergesBaseline(t *testing.T) {
	srv, _ := upstream(t, allPages)
	b, err := testClient(srv).Fetch(t.Context())
	require.NoError(t, err)

	// Fetch merges the game8 pull onto the full baseline roster, so the
	// result covers every monster, not just the four the fake game8 lists.
	assert.Greater(t, b.Len(), 500)
	// A baseline monster the fake game8 never lists is still present...
	_, ok := b.MonsterByName("King Slime")
	assert.True(t, ok)
	// ...and a monster both sources have keeps the baseline's identity.
	corpse, ok := b.MonsterByName("Walking Corpse")
	require.True(t, ok)
	assert.NotEqual(t, 300, corpse.Number, "baseline id wins over the game8 page id")
	assert.NotEmpty(t, corpse.Recipes)
}

func TestClientFailsOnMissingPage(t *testing.T) {
	pages := map[string]string{"100": "slime.html", "300": "walking-corpse.html", "200": "lips.html"}
	srv, hits := upstream(t, pages)
	_, err := testClient(srv).Fetch(t.Context())
	assert.ErrorContains(t, err, "404")
	assert.LessOrEqual(t, int(hits.Load()), 1+4*2, "each page is tried at most twice")
}

func TestClientRejectsMostlyUnrecognizedPages(t *testing.T) {
	pages := map[string]string{"100": "slime.html", "300": "unrecognized.html", "200": "lips.html", "400": "goonache.html"}
	srv, _ := upstream(t, pages)
	_, err := testClient(srv).Fetch(t.Context())
	assert.ErrorIs(t, err, ErrUnrecognizedPage, "1 of 5 listed monsters is over the 10% limit")
}

func TestClientRefusesOtherHosts(t *testing.T) {
	srv, _ := upstream(t, allPages)
	c := testClient(srv)
	c.pageHost = "game8.co"
	_, err := c.Fetch(t.Context())
	assert.ErrorContains(t, err, "refusing to fetch")
}

func TestClientNeedsReferer(t *testing.T) {
	srv, _ := upstream(t, allPages)
	_, err := NewClient(WithHTTPClient(srv.Client()), WithListURL(srv.URL+"/list.json"), WithReferer("")).Fetch(t.Context())
	assert.ErrorContains(t, err, "403")
}
