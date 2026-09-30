package game8

import (
	"embed"
	"fmt"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// snapshotFS holds a copy of the game8 mappings so the server has data to
// serve before (or without) reaching game8. Refresh it with
// `task snapshot:update`.
//
//go:embed snapshot/recipes.json snapshot/families.json
var snapshotFS embed.FS

// Snapshot builds a bestiary from the embedded copy of the game8 data.
func Snapshot() (*bestiary.Bestiary, error) {
	recipes, err := snapshotDocument("snapshot/recipes.json")
	if err != nil {
		return nil, err
	}
	families, err := snapshotDocument("snapshot/families.json")
	if err != nil {
		return nil, err
	}
	return Build(recipes, families)
}

func snapshotDocument(name string) (*Document, error) {
	data, err := snapshotFS.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("game8: snapshot: %w", err)
	}
	doc, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("game8: snapshot %s: %w", name, err)
	}
	return doc, nil
}
