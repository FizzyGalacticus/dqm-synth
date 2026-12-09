package withered

import (
	"errors"
	"html"
	"regexp"
	"strings"
)

// ErrUnrecognizedPage is returned for a monster page that has neither a
// synthesis section nor a note that the monster can't be synthesized, which
// usually means game8 changed the page layout.
var ErrUnrecognizedPage = errors.New("withered: unrecognized monster page")

// Section headings on game8's monster pages.
const (
	headingSynthesis   = "Synthesis Guide"
	headingNoSynthesis = "Cannot Be Synthesized"
	headingScout       = "Scout Location"
)

var (
	headingRE = regexp.MustCompile(`(?s)<h([23])\b[^>]*>(.*?)</h[23]>`)
	rowRE     = regexp.MustCompile(`(?s)<tr\b[^>]*>(.*?)</tr>`)
	cellRE    = regexp.MustCompile(`(?s)<(td|th)\b[^>]*>(.*?)</(?:td|th)>`)
	tagRE     = regexp.MustCompile(`(?s)<[^>]*>`)
	altRE     = regexp.MustCompile(`\balt=(?:'([^']*)'|"([^"]*)")`)
	spaceRE   = regexp.MustCompile(`\s+`)
)

// separators are the cells between two parents in a recipe row.
var separators = map[string]bool{"✕": true, "×": true, "x": true, "X": true, "+": true}

// ParsePage reads the recipes and scouting spots from a monster's game8
// page.
func ParsePage(doc []byte) (Page, error) {
	sections := splitSections(string(doc))
	var p Page

	synth, hasSynth := sections[headingSynthesis]
	_, p.NoSynthesis = sections[headingNoSynthesis]
	if !hasSynth && !p.NoSynthesis {
		return Page{}, ErrUnrecognizedPage
	}
	if hasSynth {
		p.Recipes = parseRecipes(synth)
	}

	if scout, ok := sections[headingScout]; ok {
		p.Scout, p.ScoutPending = parseScout(scout)
	}
	return p, nil
}

// splitSections maps each heading's text to the HTML between it and the
// next heading. The first section with a given heading wins.
func splitSections(doc string) map[string]string {
	out := map[string]string{}
	matches := headingRE.FindAllStringSubmatchIndex(doc, -1)
	for i, m := range matches {
		title := text(doc[m[4]:m[5]])
		end := len(doc)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		if _, seen := out[title]; !seen {
			out[title] = doc[m[1]:end]
		}
	}
	return out
}

// parseRecipes reads rows like "F-rank Undead | ✕ | Beast Family". Rows of
// header cells, and notes such as "We have yet to confirm...", are skipped.
func parseRecipes(section string) [][]string {
	var out [][]string
	for _, row := range rows(section) {
		var parents []string
		for _, c := range row {
			if c.header {
				parents = nil
				break
			}
			if t := text(c.html); t != "" && !separators[t] {
				parents = append(parents, t)
			}
		}
		if len(parents) >= 2 {
			out = append(out, parents)
		}
	}
	return out
}

// parseScout reads "Location | Time of Day" rows. The times are icons, so
// they are read from the images' alt text.
func parseScout(section string) (spots []Spot, pending bool) {
	// The table is "Location | Time of Day", but game8 sometimes inserts
	// other columns (a "Lv." column, for one), so the time of day is found
	// by its header rather than by position.
	timeCol := -1
	for _, row := range rows(section) {
		if len(row) == 0 {
			continue
		}
		if row[0].header {
			for i, c := range row {
				if strings.Contains(strings.ToLower(text(c.html)), "time") {
					timeCol = i
					break
				}
			}
			continue
		}
		location := text(row[0].html)
		if len(row) == 1 {
			if strings.Contains(strings.ToLower(location), "confirming") {
				pending = true
			}
			continue
		}
		if location == "" {
			continue
		}
		spot := Spot{Location: location}
		if timeCol > 0 && timeCol < len(row) {
			spot.Times = times(row[timeCol].html)
		} else {
			// Unknown layout: read every column after the location.
			// times drops the non-time (numeric) columns.
			for _, c := range row[1:] {
				spot.Times = append(spot.Times, times(c.html)...)
			}
		}
		spots = append(spots, spot)
	}
	return spots, pending && len(spots) == 0
}

type cell struct {
	header bool
	html   string
}

// rows returns the table rows in section, each as its cells.
func rows(section string) [][]cell {
	var out [][]cell
	for _, r := range rowRE.FindAllStringSubmatch(section, -1) {
		var cells []cell
		for _, c := range cellRE.FindAllStringSubmatch(r[1], -1) {
			cells = append(cells, cell{header: c[1] == "th", html: c[2]})
		}
		out = append(out, cells)
	}
	return out
}

// times lists the alt text of the images in a cell, falling back to its
// text, e.g. ["Day", "Night"].
func times(cellHTML string) []string {
	var out []string
	for _, m := range altRE.FindAllStringSubmatch(cellHTML, -1) {
		if alt := strings.TrimSpace(html.UnescapeString(m[1] + m[2])); alt != "" && !isNumeric(alt) {
			out = append(out, alt)
		}
	}
	if len(out) == 0 {
		if t := text(cellHTML); t != "" && t != "-" && !isNumeric(t) {
			out = append(out, t)
		}
	}
	return out
}

// isNumeric reports whether s is all digits, so a "Lv." or other number that
// slips in isn't mistaken for a time of day.
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// text strips tags and collapses whitespace.
func text(fragment string) string {
	s := html.UnescapeString(tagRE.ReplaceAllString(fragment, " "))
	return strings.TrimSpace(spaceRE.ReplaceAllString(s, " "))
}
