// Package chordlib looks up guitar and ukulele chord shapes by ChordPro
// chord name, from the chords-db data (MIT License; see
// LICENSE-chords-db.txt). Ukulele shapes are for standard GCEA tuning.
package chordlib

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"

	"github.com/chris-skud/go-chordpro/ast"
)

//go:embed guitar.json
var guitarJSON []byte

//go:embed ukulele.json
var ukuleleJSON []byte

// The instruments there are shapes for.
const (
	Guitar  = "guitar"
	Ukulele = "ukulele"
)

type position struct {
	Frets    []int `json:"frets"`
	Fingers  []int `json:"fingers"`
	BaseFret int   `json:"baseFret"`
}

type entry struct {
	Key       string     `json:"key"`
	Suffix    string     `json:"suffix"`
	Positions []position `json:"positions"`
}

type library struct {
	once   sync.Once
	data   []byte
	shapes map[string][]position // "1|m7" (pitch class 1 = C#/Db) → positions
}

var libraries = map[string]*library{
	Guitar:  {data: guitarJSON},
	Ukulele: {data: ukuleleJSON},
}

func (l *library) load() {
	var db struct {
		Chords map[string][]entry `json:"chords"`
	}
	if err := json.Unmarshal(l.data, &db); err != nil {
		panic("chordlib: bad embedded chord data: " + err.Error())
	}
	l.shapes = map[string][]position{}
	for _, list := range db.Chords {
		for _, e := range list {
			if pc, ok := pitch[e.Key]; ok {
				l.shapes[shapeKey(pc, e.Suffix)] = e.Positions
			}
		}
	}
}

func shapeKey(pc int, suffix string) string {
	return string(rune('a'+pc)) + "|" + suffix
}

// Every spelling of a note, as its pitch class (C = 0).
var pitch = map[string]int{
	"C": 0, "B#": 0, "C#": 1, "Db": 1, "D": 2, "D#": 3, "Eb": 3,
	"E": 4, "Fb": 4, "E#": 5, "F": 5, "F#": 6, "Gb": 6, "G": 7,
	"G#": 8, "Ab": 8, "A": 9, "A#": 10, "Bb": 10, "B": 11, "Cb": 11,
}

// Other ways of writing a chord type, mapped to chords-db's suffix.
var suffixes = map[string]string{
	"": "major", "maj": "major", "M": "major",
	"m": "minor", "min": "minor", "-": "minor",
	"o": "dim", "°": "dim", "o7": "dim7", "°7": "dim7",
	"+": "aug", "#5": "aug", "+7": "aug7", "7#5": "aug7", "7+5": "aug7",
	"M7": "maj7", "Maj7": "maj7", "Δ7": "maj7", "Δ": "maj7", "ma7": "maj7",
	"min7": "m7", "-7": "m7", "m7-5": "m7b5", "ø": "m7b5", "ø7": "m7b5", "-7b5": "m7b5",
	"min6": "m6", "-6": "m6", "min9": "m9", "-9": "m9", "m(maj7)": "mmaj7", "mM7": "mmaj7", "m(M7)": "mmaj7",
	"6/9": "69", "2": "add9", "sus2/4": "sus2sus4", "7sus": "7sus4", "M9": "maj9", "Maj9": "maj9",
}

// Chord types one instrument's data lacks, and the nearest it has.
var nearest = map[string]string{"sus": "sus4"}

// split reads a chord name into its root, chord type, and bass note.
func split(name string) (root, quality, bass string, ok bool) {
	name = strings.TrimSpace(name)
	if name == "" || name[0] < 'A' || name[0] > 'G' {
		return "", "", "", false
	}
	n := 1
	if len(name) > 1 && (name[1] == '#' || name[1] == 'b') {
		n = 2
	}
	root, rest := name[:n], name[n:]
	if i := strings.LastIndex(rest, "/"); i >= 0 {
		b := rest[i+1:]
		if _, ok := pitch[b]; ok {
			rest, bass = rest[:i], b
		}
	}
	return root, rest, bass, true
}

// suffixFor maps a chord type to chords-db's suffix name, if it has one.
func suffixFor(quality string) (string, bool) {
	if s, ok := suffixes[quality]; ok {
		return s, true
	}
	return quality, quality != ""
}

// find returns the positions for a root, suffix, and bass (bass may be "").
func (l *library) find(root, quality, bass string) ([]position, bool) {
	l.once.Do(l.load)
	pc, ok := pitch[root]
	if !ok {
		return nil, false
	}
	suffix, ok := suffixFor(quality)
	if !ok {
		return nil, false
	}
	if bass != "" {
		base := ""
		switch suffix {
		case "major":
		case "minor":
			base = "m"
		default:
			base = suffix
		}
		// chords-db names a bass by one spelling; try them all.
		for spelling, b := range pitch {
			if b == pitch[bass] {
				if p, ok := l.shapes[shapeKey(pc, base+"/"+spelling)]; ok {
					return p, true
				}
			}
		}
	}
	if p, ok := l.shapes[shapeKey(pc, suffix)]; ok {
		return p, true
	}
	if alt, ok := nearest[suffix]; ok {
		p, ok := l.shapes[shapeKey(pc, alt)]
		return p, ok
	}
	return nil, false
}

func toDefinition(name string, p position) ast.ChordDefinition {
	d := ast.ChordDefinition{Name: name, BaseFret: max(p.BaseFret, 1), Frets: append([]int(nil), p.Frets...)}
	if len(p.Fingers) == len(p.Frets) {
		d.Fingers = append([]int(nil), p.Fingers...)
	}
	return d
}

// Lookup returns the most common guitar shape for a chord name such as "Am",
// "C#m7", "Bbmaj7", or "G/B" (a slash chord falls back to the chord without
// its bass when there is no shape for it). Frets count from BaseFret, as in
// {define}; -1 is a muted string.
func Lookup(name string) (ast.ChordDefinition, bool) {
	return LookupFor(Guitar, name)
}

// LookupFor is Lookup for an instrument (Guitar or Ukulele); an unknown
// instrument finds nothing.
func LookupFor(instrument, name string) (ast.ChordDefinition, bool) {
	v := VoicingsFor(instrument, name)
	if len(v) == 0 {
		return ast.ChordDefinition{}, false
	}
	return v[0], true
}

// Voicings returns every guitar shape for a chord name, most common first.
func Voicings(name string) []ast.ChordDefinition {
	return VoicingsFor(Guitar, name)
}

// VoicingsFor is Voicings for an instrument (Guitar or Ukulele).
func VoicingsFor(instrument, name string) []ast.ChordDefinition {
	l, ok := libraries[instrument]
	if !ok {
		return nil
	}
	root, quality, bass, ok := split(name)
	if !ok {
		return nil
	}
	ps, ok := l.find(root, quality, bass)
	if !ok {
		return nil
	}
	out := make([]ast.ChordDefinition, len(ps))
	for i, p := range ps {
		out[i] = toDefinition(strings.TrimSpace(name), p)
	}
	return out
}
