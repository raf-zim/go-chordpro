package html

import (
	"regexp"
	"strings"
	"testing"

	"github.com/chris-skud/go-chordpro/render"
)

// A chord inside a word ("Su[F]sa[G7]nna") is drawn over a piece of the
// word that can be narrower than the chord name. As a plain pair, the pair
// widens to the chord and leaves a gap inside the word. Such a pair is
// marked "in-word", so a stylesheet can keep the word whole.

var pairRe = regexp.MustCompile(`<span class="(pair[^"]*)"><span class="(?:chord|annotation)"[^>]*>([^<]*)</span><span class="lyric">([^<]*)</span></span>`)

// pairs: each pair's chord, lyric, and whether it is marked in-word.
func pairs(t *testing.T, src string) []string {
	t.Helper()
	out := renderString(t, src, render.Options{NoStyle: true})
	var got []string
	for _, m := range pairRe.FindAllStringSubmatch(out, -1) {
		mark := ""
		if m[1] == "pair in-word" {
			mark = " in-word"
		} else if m[1] != "pair" {
			t.Errorf("pair class %q", m[1])
		}
		got = append(got, m[2]+"|"+m[3]+mark)
	}
	return got
}

func wantPairs(t *testing.T, src string, want ...string) {
	t.Helper()
	got := pairs(t, src)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q:\n got %q\nwant %q", src, got, want)
	}
}

func TestChordsInsideAWordAreMarked(t *testing.T) {
	// Left to right.
	wantPairs(t, "[C]Su[F]sa[G7]nna don't you cry\n",
		"C|Su in-word", "F|sa in-word", "G7|nna don&#39;t you cry")
	wantPairs(t, "I'm [C]going to Louisi[F]ana\n",
		"C|going to Louisi in-word", "F|ana")
	// Right to left (traditional, מעוז צור): ל[C]ש[G7]ב[C]ח splits לשבח three times.
	wantPairs(t, "[Em]לך [A7]נ[Dm]אה ל[C]ש[G7]ב[C]ח,\n",
		"Em|לך ", "A7|נ in-word", "Dm|אה ל in-word", "C|ש in-word", "G7|ב in-word", "C|ח,")
}

func TestChordsBetweenWordsAreNotMarked(t *testing.T) {
	wantPairs(t, "[C]I come [G]from [Am]Alabama [F]\n",
		"C|I come ", "G|from ", "Am|Alabama ", "F|&nbsp;")
	wantPairs(t, "[Am]שלום [Dm]עליכם\n", "Am|שלום ", "Dm|עליכם")
	// A chord-only line: nothing to join.
	wantPairs(t, "[Am] [G] [C]\n", "Am| ", "G| ", "C|&nbsp;")
}

// Two chords on one letter ("מ[C][G7]ע"): the first has no lyric of its
// own. Inside a word it gets a zero-width space, not the non-breaking space
// that holds a chord's place elsewhere, which would split the word too.
func TestTwoChordsTogetherInsideAWord(t *testing.T) {
	wantPairs(t, "מ[C][G7]עוז\n", "C|\u200b in-word", "G7|עוז")
	wantPairs(t, "Su[C][G7]sanna\n", "C|\u200b in-word", "G7|sanna")
	// At a word's end the place-holder stays.
	wantPairs(t, "[C][G7]Go\n", "C|&nbsp;", "G7|Go")
}
