package game8

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEnglishList(t *testing.T) {
	tests := map[string]string{
		"":                       "",
		"Any Weather":            "Any Weather",
		" Clear , Smog ":         "Clear, Smog",
		"砂嵐":                     "Sandstorm",
		"Clear, 砂嵐, Star Shower": "Clear, Sandstorm, Star Shower",
		"Clear, 未翻訳, カタカナ, ひらがな": "Clear",
		"Clear,,":     "Clear",
		"Crème, Niño": "Crème, Niño",
	}
	for in, want := range tests {
		assert.Equal(t, want, englishList(in), in)
	}
}
