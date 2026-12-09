package withered

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// snapshotJSON is a condensed copy of the game8 data, so the server has
// something to serve before (or without) reaching game8. Refresh it with
// `task snapshot:update`.
//
//go:embed snapshot/withered-world.json
var snapshotJSON []byte

// SnapshotData decodes the embedded data.
func SnapshotData() (*Data, error) {
	return DecodeData(snapshotJSON)
}

// Snapshot builds a bestiary from the embedded data.
func Snapshot() (*bestiary.Bestiary, error) {
	d, err := SnapshotData()
	if err != nil {
		return nil, err
	}
	return Build(d)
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
