package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
	"github.com/FizzyGalacticus/dqm-synth/internal/refresh"
)

const (
	defaultSearchLimit = 50
	maxSearchLimit     = 1000
	defaultTreeDepth   = 2
)

// statusResponse is the /api/status payload.
type statusResponse struct {
	refresh.Status
	Version  string `json:"version"`
	Families int    `json:"families"`
}

// ingredientView is a recipe parent, with the monster summary when known.
type ingredientView struct {
	bestiary.Ingredient
	Monster *bestiary.Monster `json:"monster,omitempty"`
}

type recipeView struct {
	Kind    bestiary.RecipeKind `json:"kind"`
	Parents []ingredientView    `json:"parents"`
}

// usageView describes a recipe in which the monster is a parent.
type usageView struct {
	Child   bestiary.Monster    `json:"child"`
	Kind    bestiary.RecipeKind `json:"kind"`
	Parents []ingredientView    `json:"parents"`
}

type monsterResponse struct {
	Monster bestiary.Monster `json:"monster"`
	Recipes []recipeView     `json:"recipes"`
	UsedIn  []usageView      `json:"usedIn"`
}

// lineageResponse is everything needed to plan synthesizing target.
type lineageResponse struct {
	Target   int                     `json:"target"`
	Monsters []bestiary.LineageEntry `json:"monsters"`
}

type familyView struct {
	bestiary.Family
	Count int `json:"count"`
	// Rank is set when the members were limited to one rank.
	Rank string `json:"rank,omitempty"`
}

type familyResponse struct {
	Family  familyView         `json:"family"`
	Members []bestiary.Monster `json:"members"`
}

// api implements the JSON endpoints against each game's current bestiary.
type api struct {
	games   []Game
	version string
}

// gameHandler serves a request for one game.
type gameHandler func(w http.ResponseWriter, r *http.Request, g Game)

// withGame resolves the {game} path value, defaulting to the first game for
// the unprefixed endpoints.
func (a *api) withGame(h gameHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("game")
		if id == "" {
			h(w, r, a.games[0])
			return
		}
		for _, g := range a.games {
			if g.ID == id {
				h(w, r, g)
				return
			}
		}
		writeError(w, http.StatusNotFound, "game not found")
	}
}

func (a *api) listGames(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.games)
}

func (a *api) status(w http.ResponseWriter, _ *http.Request, g Game) {
	b := g.Data.Current()
	writeJSON(w, http.StatusOK, statusResponse{
		Status:   g.Data.Status(),
		Version:  a.version,
		Families: len(b.Families()),
	})
}

func (a *api) search(w http.ResponseWriter, r *http.Request, g Game) {
	q := r.URL.Query()
	limit := defaultSearchLimit
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = min(n, maxSearchLimit)
	}

	results := g.Data.Current().Search(bestiary.Query{
		Text:   q.Get("q"),
		Rank:   q.Get("rank"),
		Family: q.Get("family"),
		Limit:  limit,
	})
	for i := range results {
		results[i] = summary(results[i])
	}
	writeJSON(w, http.StatusOK, results)
}

func (a *api) monster(w http.ResponseWriter, r *http.Request, g Game) {
	b := g.Data.Current()
	m, ok := lookupMonster(w, r, b)
	if !ok {
		return
	}

	resp := monsterResponse{
		Monster: summary(m),
		Recipes: make([]recipeView, 0, len(m.Recipes)),
		UsedIn:  []usageView{},
	}
	for _, rec := range m.Recipes {
		resp.Recipes = append(resp.Recipes, recipeView{Kind: rec.Kind, Parents: ingredientViews(b, rec.Parents)})
	}
	for _, u := range b.UsedIn(m.Number) {
		child, ok := b.Monster(u.Child)
		if !ok {
			continue
		}
		rec := child.Recipes[u.Recipe]
		resp.UsedIn = append(resp.UsedIn, usageView{
			Child:   summary(child),
			Kind:    rec.Kind,
			Parents: ingredientViews(b, rec.Parents),
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) tree(w http.ResponseWriter, r *http.Request, g Game) {
	b := g.Data.Current()
	m, ok := lookupMonster(w, r, b)
	if !ok {
		return
	}

	depth := defaultTreeDepth
	if raw := r.URL.Query().Get("depth"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > bestiary.MaxTreeDepth {
			writeError(w, http.StatusBadRequest,
				"depth must be an integer from 0 to "+strconv.Itoa(bestiary.MaxTreeDepth))
			return
		}
		depth = n
	}

	node, _ := b.Tree(m.Number, depth)
	writeJSON(w, http.StatusOK, node)
}

func (a *api) lineage(w http.ResponseWriter, r *http.Request, g Game) {
	b := g.Data.Current()
	m, ok := lookupMonster(w, r, b)
	if !ok {
		return
	}
	entries, _ := b.Lineage(m.Number)
	writeJSON(w, http.StatusOK, lineageResponse{Target: m.Number, Monsters: entries})
}

func (a *api) families(w http.ResponseWriter, _ *http.Request, g Game) {
	b := g.Data.Current()
	out := make([]familyView, 0, len(b.Families()))
	for _, f := range b.Families() {
		out = append(out, familyView{Family: f, Count: len(b.Members(f.Name))})
	}
	writeJSON(w, http.StatusOK, out)
}

// family lists a family's members; ?rank= limits them to one rank, for
// recipes that call for e.g. "any F-rank Undead".
func (a *api) family(w http.ResponseWriter, r *http.Request, g Game) {
	b := g.Data.Current()
	f, ok := b.Family(r.PathValue("name"))
	if !ok {
		writeError(w, http.StatusNotFound, "family not found")
		return
	}
	rank := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("rank")))
	all := b.Members(f.Name)
	members := make([]bestiary.Monster, 0, len(all))
	for _, m := range all {
		if rank == "" || strings.EqualFold(m.Rank, rank) {
			members = append(members, summary(m))
		}
	}
	writeJSON(w, http.StatusOK, familyResponse{
		Family:  familyView{Family: f, Count: len(members), Rank: rank},
		Members: members,
	})
}

func lookupMonster(w http.ResponseWriter, r *http.Request, b *bestiary.Bestiary) (bestiary.Monster, bool) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "monster number must be an integer")
		return bestiary.Monster{}, false
	}
	m, ok := b.Monster(n)
	if !ok {
		writeError(w, http.StatusNotFound, "monster not found")
		return bestiary.Monster{}, false
	}
	return m, true
}

func ingredientViews(b *bestiary.Bestiary, parents []bestiary.Ingredient) []ingredientView {
	out := make([]ingredientView, 0, len(parents))
	for _, p := range parents {
		v := ingredientView{Ingredient: p}
		if m, ok := b.Monster(p.Number); ok && p.Kind == bestiary.IngredientMonster {
			s := summary(m)
			v.Monster = &s
		}
		out = append(out, v)
	}
	return out
}

// summary strips recipes, which list views do not need.
func summary(m bestiary.Monster) bestiary.Monster {
	m.Recipes = nil
	return m
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}
