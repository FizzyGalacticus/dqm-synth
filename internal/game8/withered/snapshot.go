package withered

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// snapshotJSON is a condensed copy of the game8 data, so the server has a
// recent game8 pull to merge with the baseline before (or without) reaching
// game8. Refresh it with `task snapshot:update`.
//
//go:embed snapshot/withered-world.json
var snapshotJSON []byte

// SnapshotData decodes the embedded game8 data.
func SnapshotData() (*Data, error) {
	return DecodeData(snapshotJSON)
}

// game8Snapshot builds a bestiary from the embedded game8 pull.
func game8Snapshot() (*bestiary.Bestiary, error) {
	d, err := SnapshotData()
	if err != nil {
		return nil, err
	}
	return Build(d)
}

// Snapshot is the data served before the first live pull: the full gamewith
// baseline merged with the last embedded game8 pull, so it already holds
// every monster offline.
func Snapshot() (*bestiary.Bestiary, error) {
	base, err := BaselineBestiary()
	if err != nil {
		return nil, err
	}
	live, err := game8Snapshot()
	if err != nil {
		return nil, err
	}
	return Merge(base, live)
}

// DecodeData parses Data as written by EncodeData.
func DecodeData(raw []byte) (*Data, error) {
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("withered: decode data: %w", err)
	}
	if len(d.List.Items()) == 0 {
		return nil, fmt.Errorf("withered: decode data: no monsters")
	}
	return &d, nil
}

// EncodeData writes Data in the snapshot format: indented, so updates
// produce readable diffs.
func EncodeData(d *Data) ([]byte, error) {
	out, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return nil, fmt.Errorf("withered: encode data: %w", err)
	}
	return append(out, '\n'), nil
}
