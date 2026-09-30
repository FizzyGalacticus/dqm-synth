package main

import (
	"os"
	"path/filepath"
)

// game8Fixture reads a fixture shared with the game8 package tests.
func game8Fixture(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join("..", "..", "internal", "game8", "testdata", name))
}
