package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
	"github.com/FizzyGalacticus/dqm-synth/internal/refresh"
	"github.com/FizzyGalacticus/dqm-synth/internal/web"
)

type fakeProvider struct {
	b      *bestiary.Bestiary
	status refresh.Status
}

func (f *fakeProvider) Current() *bestiary.Bestiary { return f.b }
func (f *fakeProvider) Status() refresh.Status      { return f.status }

var _ refresh.Provider = (*fakeProvider)(nil)

var loadedAt = time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

func newTestServer(t *testing.T, opts ...web.Option) *web.Server {
	t.Helper()
	slime := bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: "Slime", Number: 1}
	dracky := bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: "Dracky", Number: 2}
	b, err := bestiary.New([]bestiary.Monster{
		{Number: 1, Name: "Slime", Rank: "G", Family: "Slime Family", ImageURL: "https://img.game8.jp/1.png"},
		{Number: 2, Name: "Dracky", Rank: "G", Family: "Demon Family"},
		{Number: 3, Name: "Healslime", Rank: "F", Family: "Slime Family", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{slime, dracky}},
			{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{
				{Kind: bestiary.IngredientFamily, Name: "Slime Family"},
				{Kind: bestiary.IngredientFamily, Name: "Demon Family"},
			}},
		}},
		{Number: 4, Name: "King Slime", Rank: "A", Family: "Slime Family", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeQuadruple, Parents: []bestiary.Ingredient{
				slime, slime,
				{Kind: bestiary.IngredientMonster, Name: "Healslime", Number: 3},
				{Kind: bestiary.IngredientMonster, Name: "Ghost"},
			}},
		}},
	}, []bestiary.Family{{Name: "Slime Family", URL: "https://example.com/slime"}})
	require.NoError(t, err)

	provider := &fakeProvider{b: b, status: refresh.Status{Origin: refresh.OriginSource, Monsters: 4, LoadedAt: loadedAt}}

	// The second game's recipe calls for "any F-rank Undead".
	ww, err := bestiary.New([]bestiary.Monster{
		{Number: 641271, Order: 1, Name: "Slime", Rank: "G", Family: "Slime", Scoutable: true},
		{Number: 641300, Order: 2, Name: "Skipper", Rank: "G", Family: "Undead"},
		{Number: 641200, Order: 3, Name: "Ghost", Rank: "F", Family: "Undead"},
		{Number: 641404, Order: 4, Name: "Walking Corpse", Rank: "F", Family: "Undead", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{
				{Kind: bestiary.IngredientFamily, Name: "Undead", Rank: "F"},
				{Kind: bestiary.IngredientFamily, Name: "Slime"},
			}},
		}},
	}, nil)
	require.NoError(t, err)
	wwProvider := &fakeProvider{b: ww, status: refresh.Status{Origin: refresh.OriginInitial, Monsters: 4, LoadedAt: loadedAt}}

	s, err := web.NewServer([]web.Game{
		{ID: "dark-prince", Name: "DQM: The Dark Prince", ShortName: "The Dark Prince",
			Ranks: []string{"G", "X"}, RecipeKinds: []string{"family", "special", "quadruple"}, Data: provider},
		{ID: "withered-world", Name: "DQM: The Withered World", ShortName: "The Withered World",
			Ranks: []string{"G", "F"}, RecipeKinds: []string{"family", "special"}, Beta: true, Data: wwProvider},
	}, append([]web.Option{web.WithVersion("1.2.3")}, opts...)...)
	require.NoError(t, err)
	return s
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	require.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
	var v T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v), rec.Body.String())
	return v
}

func TestStatus(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/status")
	require.Equal(t, http.StatusOK, rec.Code)

	got := decode[map[string]any](t, rec)
	assert.Equal(t, map[string]any{
		"origin":   "source",
		"monsters": float64(4),
		"loadedAt": "2026-09-01T12:00:00Z",
		"version":  "1.2.3",
		"families": float64(2),
	}, got)
}

func TestSearch(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"Slime", "Dracky", "Healslime", "King Slime"}},
		{"q=slime", []string{"Slime", "King Slime", "Healslime"}},
		{"q=slime&limit=1", []string{"Slime"}},
		{"rank=g", []string{"Slime", "Dracky"}},
		{"family=" + url.QueryEscape("Slime Family") + "&rank=F", []string{"Healslime"}},
		{"q=zzz", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			rec := get(t, s, "/api/monsters?"+tt.query)
			require.Equal(t, http.StatusOK, rec.Code)
			got := decode[[]bestiary.Monster](t, rec)
			names := make([]string, 0, len(got))
			for _, m := range got {
				names = append(names, m.Name)
				assert.Nil(t, m.Recipes, "search results are summaries")
			}
			assert.Equal(t, tt.want, names)
		})
	}
}

func TestSearchBadLimit(t *testing.T) {
	for _, limit := range []string{"0", "-1", "abc"} {
		rec := get(t, newTestServer(t), "/api/monsters?limit="+limit)
		assert.Equal(t, http.StatusBadRequest, rec.Code, limit)
		assert.Equal(t, map[string]string{"error": "limit must be a positive integer"}, decode[map[string]string](t, rec))
	}
}

func TestMonster(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/monsters/3")
	require.Equal(t, http.StatusOK, rec.Code)

	var got struct {
		Monster bestiary.Monster `json:"monster"`
		Recipes []struct {
			Kind    string `json:"kind"`
			Parents []struct {
				Kind    string            `json:"kind"`
				Name    string            `json:"name"`
				Number  int               `json:"number"`
				Monster *bestiary.Monster `json:"monster"`
			} `json:"parents"`
		} `json:"recipes"`
		UsedIn []struct {
			Child   bestiary.Monster `json:"child"`
			Kind    string           `json:"kind"`
			Parents []struct {
				Name string `json:"name"`
			} `json:"parents"`
		} `json:"usedIn"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))

	assert.Equal(t, "Healslime", got.Monster.Name)
	assert.Nil(t, got.Monster.Recipes)

	require.Len(t, got.Recipes, 2)
	assert.Equal(t, "special", got.Recipes[0].Kind)
	require.NotNil(t, got.Recipes[0].Parents[0].Monster)
	assert.Equal(t, "Slime Family", got.Recipes[0].Parents[0].Monster.Family)
	assert.Equal(t, "family", got.Recipes[1].Kind)
	assert.Equal(t, "family", got.Recipes[1].Parents[0].Kind)
	assert.Nil(t, got.Recipes[1].Parents[0].Monster)

	require.Len(t, got.UsedIn, 1)
	assert.Equal(t, "King Slime", got.UsedIn[0].Child.Name)
	assert.Equal(t, "quadruple", got.UsedIn[0].Kind)
	assert.Len(t, got.UsedIn[0].Parents, 4)
}

func TestMonsterWithoutRecipesUsesEmptyArrays(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/monsters/2")
	require.Equal(t, http.StatusOK, rec.Code)
	got := decode[map[string]json.RawMessage](t, rec)
	assert.JSONEq(t, `[]`, string(got["recipes"]))
	assert.NotEqual(t, "null", string(got["usedIn"]))
}

func TestMonsterErrors(t *testing.T) {
	s := newTestServer(t)
	assert.Equal(t, http.StatusBadRequest, get(t, s, "/api/monsters/abc").Code)
	assert.Equal(t, http.StatusNotFound, get(t, s, "/api/monsters/99").Code)
}

func TestTree(t *testing.T) {
	s := newTestServer(t)

	rec := get(t, s, "/api/tree/4")
	require.Equal(t, http.StatusOK, rec.Code)
	root := decode[bestiary.TreeNode](t, rec)
	assert.Equal(t, "King Slime", root.Name)
	require.Len(t, root.Recipes, 1)
	parents := root.Recipes[0].Parents
	require.Len(t, parents, 4)
	assert.Len(t, parents[2].Recipes, 2, "default depth expands two generations")
	assert.Equal(t, bestiary.TreeNode{Kind: bestiary.NodeMonster, Name: "Ghost"}, parents[3])

	rec = get(t, s, "/api/tree/4?depth=0")
	require.Equal(t, http.StatusOK, rec.Code)
	root = decode[bestiary.TreeNode](t, rec)
	assert.True(t, root.Expandable)
	assert.Empty(t, root.Recipes)
}

func TestTreeErrors(t *testing.T) {
	s := newTestServer(t)
	for _, target := range []string{"/api/tree/4?depth=-1", "/api/tree/4?depth=6", "/api/tree/4?depth=x", "/api/tree/x"} {
		assert.Equal(t, http.StatusBadRequest, get(t, s, target).Code, target)
	}
	assert.Equal(t, http.StatusNotFound, get(t, s, "/api/tree/99").Code)
}

func TestLineage(t *testing.T) {
	s := newTestServer(t)

	rec := get(t, s, "/api/lineage/4")
	require.Equal(t, http.StatusOK, rec.Code)
	var got struct {
		Target   int `json:"target"`
		Monsters []struct {
			Monster bestiary.Monster `json:"monster"`
			Best    int              `json:"best"`
			Leaves  int              `json:"leaves"`
		} `json:"monsters"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))

	assert.Equal(t, 4, got.Target)
	byNumber := map[int][2]int{}
	for _, e := range got.Monsters {
		byNumber[e.Monster.Number] = [2]int{e.Best, e.Leaves}
	}
	// King Slime = quadruple(Slime, Slime, Healslime, Ghost). Both of
	// Healslime's recipes need 2, and ties go to the first, so the quadruple
	// needs 1+1+2+1.
	assert.Equal(t, map[int][2]int{
		4: {0, 5},
		1: {-1, 1},
		2: {-1, 1},
		3: {0, 2},
	}, byNumber)
	assert.Len(t, got.Monsters[0].Monster.Recipes, 1, "lineage entries include recipes")

	assert.Equal(t, http.StatusNotFound, get(t, s, "/api/lineage/99").Code)
	assert.Equal(t, http.StatusBadRequest, get(t, s, "/api/lineage/x").Code)
}

func TestFamilies(t *testing.T) {
	s := newTestServer(t)

	rec := get(t, s, "/api/families")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `[
		{"name": "Slime Family", "url": "https://example.com/slime", "count": 3},
		{"name": "Demon Family", "count": 1}
	]`, rec.Body.String())

	rec = get(t, s, "/api/families/"+url.PathEscape("Slime Family"))
	require.Equal(t, http.StatusOK, rec.Code)
	var fam struct {
		Family struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"family"`
		Members []bestiary.Monster `json:"members"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &fam))
	assert.Equal(t, "Slime Family", fam.Family.Name)
	assert.Equal(t, 3, fam.Family.Count)
	require.Len(t, fam.Members, 3)
	for _, m := range fam.Members {
		assert.Nil(t, m.Recipes)
	}

	assert.Equal(t, http.StatusNotFound, get(t, s, "/api/families/Nope").Code)
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/nope")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, map[string]string{"error": "not found"}, decode[map[string]string](t, rec))
}

func TestMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/status", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestNewServerValidatesGames(t *testing.T) {
	p := &fakeProvider{}
	_, err := web.NewServer(nil)
	assert.Error(t, err)
	_, err = web.NewServer([]web.Game{{ID: "a", Data: p}, {ID: "a", Data: p}})
	assert.Error(t, err, "duplicate ids")
	_, err = web.NewServer([]web.Game{{ID: "", Data: p}})
	assert.Error(t, err, "empty id")
	_, err = web.NewServer([]web.Game{{ID: "a"}})
	assert.Error(t, err, "no data")
}

func TestGames(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/games")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `[
		{"id": "dark-prince", "name": "DQM: The Dark Prince", "shortName": "The Dark Prince",
		 "ranks": ["G", "X"], "recipeKinds": ["family", "special", "quadruple"]},
		{"id": "withered-world", "name": "DQM: The Withered World", "shortName": "The Withered World",
		 "ranks": ["G", "F"], "recipeKinds": ["family", "special"], "beta": true}
	]`, rec.Body.String())
}

func TestGameRoutesAreSeparate(t *testing.T) {
	s := newTestServer(t)

	legacy := get(t, s, "/api/monsters?q=slime")
	prefixed := get(t, s, "/api/games/dark-prince/monsters?q=slime")
	require.Equal(t, http.StatusOK, prefixed.Code)
	assert.JSONEq(t, legacy.Body.String(), prefixed.Body.String(), "unprefixed routes serve the first game")

	ww := decode[[]bestiary.Monster](t, get(t, s, "/api/games/withered-world/monsters?q=slime"))
	require.Len(t, ww, 1)
	assert.Equal(t, 641271, ww[0].Number)

	assert.Equal(t, "initial", decode[map[string]any](t, get(t, s, "/api/games/withered-world/status"))["origin"])
	assert.Equal(t, http.StatusNotFound, get(t, s, "/api/games/withered-world/monsters/3").Code)
	assert.Equal(t, http.StatusOK, get(t, s, "/api/games/withered-world/lineage/641404").Code)

	rec := get(t, s, "/api/games/nope/monsters")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, map[string]string{"error": "game not found"}, decode[map[string]string](t, rec))
}

func TestRankedFamilyIngredient(t *testing.T) {
	s := newTestServer(t)

	rec := get(t, s, "/api/games/withered-world/tree/641404")
	require.Equal(t, http.StatusOK, rec.Code)
	var tree struct {
		Recipes []struct {
			Parents []struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
				Rank string `json:"rank"`
			} `json:"parents"`
		} `json:"recipes"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &tree))
	require.Len(t, tree.Recipes, 1)
	assert.Equal(t, "family", tree.Recipes[0].Parents[0].Kind)
	assert.Equal(t, "Undead", tree.Recipes[0].Parents[0].Name)
	assert.Equal(t, "F", tree.Recipes[0].Parents[0].Rank)
	assert.Empty(t, tree.Recipes[0].Parents[1].Rank)

	type familyResp struct {
		Family struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
			Rank  string `json:"rank"`
		} `json:"family"`
		Members []bestiary.Monster `json:"members"`
	}
	all := decode[familyResp](t, get(t, s, "/api/games/withered-world/families/Undead"))
	assert.Equal(t, 3, all.Family.Count)
	assert.Empty(t, all.Family.Rank)

	ranked := decode[familyResp](t, get(t, s, "/api/games/withered-world/families/Undead?rank=f"))
	assert.Equal(t, 2, ranked.Family.Count)
	assert.Equal(t, "F", ranked.Family.Rank, "the rank is normalized")
	names := []string{}
	for _, m := range ranked.Members {
		names = append(names, m.Name)
	}
	assert.Equal(t, []string{"Ghost", "Walking Corpse"}, names, "listing order, F-rank only")
}
