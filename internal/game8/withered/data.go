// Package withered adapts game8.co's Dragon Quest Monsters: The Withered
// World guide into a bestiary.
//
// Unlike The Dark Prince, game8 has no synthesis calculator for this game.
// The monster list is a "collection browser" tool mapping that holds each
// monster's name, rank, family and a link to its page, and the recipes and
// scouting spots are only published on those pages. A Client therefore
// fetches the list and then every monster's page, and condenses them into
// Data, which is also the form of the snapshot embedded in the binary.
//
// Recipes in this game can call for "any F-rank Undead": a family limited
// to one rank. These become family ingredients with a Rank.
package withered

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Data is everything needed to build the bestiary: the monster list and
// what was read from each monster's page, keyed by the page's archive id.
type Data struct {
	List  List            `json:"list"`
	Pages map[string]Page `json:"pages"`
}

// List is the part of game8's monster list mapping that the bestiary uses.
type List struct {
	CollectionArraySchema struct {
		CollectionItems []Item `json:"collectionItems"`
	} `json:"collectionArraySchema"`
	Filters     []Filter          `json:"filters"`
	IconMapping map[string]string `json:"iconMapping"`
}

// Item is one monster in the list. Values are strings, as game8 sends them.
type Item struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ImageURL      string `json:"imageUrl"`
	URL           string `json:"url"`
	SortNumber    string `json:"sortNumber"`
	Family        string `json:"family"`
	Rank          string `json:"rank"`
	EggType       string `json:"eggType"`
	ScoutLocation string `json:"scoutLocation"`
}

// Filter is one of the list's filter controls; the "family" filter names
// every family.
type Filter struct {
	ID      string         `json:"id"`
	Options []FilterOption `json:"options"`
}

// FilterOption is one choice in a filter.
type FilterOption struct {
	Value          string `json:"value"`
	IconMappingKey string `json:"iconMappingKey"`
}

// DecodeList parses game8's monster list mapping.
func DecodeList(data []byte) (*List, error) {
	var l List
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("withered: decode list: %w", err)
	}
	if len(l.CollectionArraySchema.CollectionItems) == 0 {
		return nil, fmt.Errorf("withered: decode list: no monsters in document")
	}
	return &l, nil
}

// Items returns the monsters in the list.
func (l *List) Items() []Item {
	return l.CollectionArraySchema.CollectionItems
}

// Page is what a monster's game8 page says about obtaining it.
type Page struct {
	// Recipes lists each synthesis recipe's parents as game8 writes them:
	// a monster name, "Beast Family" or "F-rank Undead".
	Recipes [][]string `json:"recipes,omitempty"`
	// NoSynthesis is set when the page says the monster can't be
	// synthesized. Without it, an empty Recipes means none are known yet.
	NoSynthesis bool `json:"noSynthesis,omitempty"`
	// Scout lists where the monster can be scouted.
	Scout []Spot `json:"scout,omitempty"`
	// ScoutPending is set while game8 is still confirming whether the
	// monster can be scouted.
	ScoutPending bool `json:"scoutPending,omitempty"`
}

// Spot is a scouting location and the times of day the monster is there.
type Spot struct {
	Location string   `json:"location"`
	Times    []string `json:"times,omitempty"`
}

// archiveID extracts the article id from a game8 page URL such as
// https://game8.co/games/Dragon-Quest-Monsters-The-Withered-World/archives/641271.
func archiveID(url string) string {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	i := strings.LastIndex(url, "/archives/")
	if i < 0 {
		return ""
	}
	id := url[i+len("/archives/"):]
	for _, r := range id {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return id
}
