package text

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"strings"
	"unicode"
)

const (
	// maxMismatch is the largest fraction of differing pixels at which a
	// segment still matches a glyph.
	maxMismatch = 0.15
	// defaultTrail is the widest gap expected after a glyph inside a word
	// when learning has not seen one.
	defaultTrail = 2
	// spaceExtra is how much wider than a glyph's trail a gap must be to
	// count as a space.
	spaceExtra = 2
)

// Glyph is the bitmap of one segment: a letter, or letters that touch.
type Glyph struct {
	Text string
	W, H int
	Bits []bool
	// Trail is the widest gap seen after this glyph inside a word. Some
	// glyphs, such as "1", are followed by wide gaps that are not spaces.
	Trail int
}

func (g Glyph) at(x, y int) bool {
	if x < 0 || x >= g.W {
		return false
	}
	return g.Bits[y*g.W+x]
}

func (g Glyph) ink() int {
	n := 0
	for _, b := range g.Bits {
		if b {
			n++
		}
	}
	return n
}

func (g Glyph) sameBitmap(o Glyph) bool {
	if g.W != o.W || g.H != o.H {
		return false
	}
	for i := range g.Bits {
		if g.Bits[i] != o.Bits[i] {
			return false
		}
	}
	return true
}

// Font is a set of glyphs learned from one VENUE version's lists.
type Font struct {
	Glyphs []Glyph
}

func glyphOf(m *Mask, s Segment) Glyph {
	g := Glyph{W: s.Width(), H: m.Rect.Dy(), Bits: make([]bool, s.Width()*m.Rect.Dy())}
	for y := 0; y < g.H; y++ {
		for x := 0; x < g.W; x++ {
			g.Bits[y*g.W+x] = m.At(s.X0+x, m.Rect.Min.Y+y)
		}
	}
	return g
}

// tokens splits a label into glyph texts and spaces. Letters that touch
// on screen are written in [brackets] and form one token.
func tokens(label string) ([]string, error) {
	var out []string
	for i := 0; i < len(label); i++ {
		if label[i] != '[' {
			out = append(out, string(label[i]))
			continue
		}
		j := strings.IndexByte(label[i:], ']')
		if j < 2 {
			return nil, fmt.Errorf("label %q: unclosed or empty [", label)
		}
		out = append(out, label[i+1:i+j])
		i += j
	}
	return out, nil
}

// Learn adds the glyphs of a row whose text is known. Letters that touch
// on screen must be bracketed, for example "Andy O[rt]iz Setup".
func (f *Font) Learn(img *image.RGBA, row image.Rectangle, label string) error {
	toks, err := tokens(label)
	if err != nil {
		return err
	}
	var glyphToks []string
	spaceBefore := make([]bool, 0, len(toks))
	space := false
	for _, t := range toks {
		if t == " " {
			space = true
			continue
		}
		glyphToks = append(glyphToks, t)
		spaceBefore = append(spaceBefore, space)
		space = false
	}
	m := NewMask(img, row)
	segs := Segments(m)
	if len(segs) != len(glyphToks) {
		widths := make([]string, len(segs))
		for i, s := range segs {
			widths[i] = fmt.Sprint(s.Width())
		}
		return fmt.Errorf("label %q has %d glyphs but the row has %d segments (widths %s); bracket letters that touch",
			label, len(glyphToks), len(segs), strings.Join(widths, " "))
	}
	for i, s := range segs {
		g := glyphOf(m, s)
		g.Text = glyphToks[i]
		idx := f.add(g)
		if i+1 < len(segs) && !spaceBefore[i+1] {
			gap := segs[i+1].X0 - s.X1 - 1
			f.Glyphs[idx].Trail = max(f.Glyphs[idx].Trail, gap)
		}
	}
	return nil
}

// add stores g unless an identical bitmap with the same text exists, and
// returns its index.
func (f *Font) add(g Glyph) int {
	for i, have := range f.Glyphs {
		if have.Text == g.Text && have.sameBitmap(g) {
			return i
		}
	}
	f.Glyphs = append(f.Glyphs, g)
	return len(f.Glyphs) - 1
}

// classify returns the best-matching glyph for g, or nil.
func (f *Font) classify(g Glyph) *Glyph {
	var best *Glyph
	bestScore := maxMismatch
	for i := range f.Glyphs {
		c := &f.Glyphs[i]
		if c.H != g.H || c.W < g.W-1 || c.W > g.W+1 {
			continue
		}
		denom := max(g.ink(), c.ink(), 1)
		for dx := -1; dx <= 1; dx++ {
			miss := 0
			for y := 0; y < g.H; y++ {
				for x := min(0, dx); x < max(g.W, c.W+dx); x++ {
					if g.at(x, y) != c.at(x-dx, y) {
						miss++
					}
				}
			}
			if score := float64(miss) / float64(denom); score <= bestScore {
				best, bestScore = c, score
			}
		}
	}
	return best
}

// ReadRow returns the text of one list row. Unknown glyphs read as one
// "?" per segment.
func (f *Font) ReadRow(img *image.RGBA, row image.Rectangle) string {
	m := NewMask(img, row)
	var sb strings.Builder
	trail := defaultTrail
	segs := Segments(m)
	for i, s := range segs {
		if i > 0 && s.X0-segs[i-1].X1-1 >= trail+spaceExtra {
			sb.WriteByte(' ')
		}
		g := f.classify(glyphOf(m, s))
		if g == nil {
			sb.WriteByte('?')
			trail = defaultTrail
			continue
		}
		sb.WriteString(g.Text)
		trail = g.Trail
		if trail == 0 {
			trail = defaultTrail
		}
	}
	return f.resolveLookAlikes(sb.String())
}

// ReadRows reads consecutive rows of a list, stopping at the first empty
// row.
func (f *Font) ReadRows(img *image.RGBA, area image.Rectangle, rowHeight int) []string {
	var out []string
	for y := area.Min.Y; y+rowHeight <= area.Max.Y; y += rowHeight {
		text := f.ReadRow(img, image.Rect(area.Min.X, y, area.Max.X, y+rowHeight))
		if text == "" {
			break
		}
		out = append(out, text)
	}
	return out
}

// fontFile is the JSON form: bitmaps as rows of '#' and '.', so diffs of
// the font file stay readable.
type fontFile struct {
	Glyphs []struct {
		Text  string   `json:"text"`
		Trail int      `json:"trail,omitempty"`
		Rows  []string `json:"rows"`
	} `json:"glyphs"`
}

func (f *Font) Save(w io.Writer) error {
	var ff fontFile
	for _, g := range f.Glyphs {
		rows := make([]string, g.H)
		for y := range rows {
			var sb strings.Builder
			for x := 0; x < g.W; x++ {
				if g.at(x, y) {
					sb.WriteByte('#')
				} else {
					sb.WriteByte('.')
				}
			}
			rows[y] = sb.String()
		}
		ff.Glyphs = append(ff.Glyphs, struct {
			Text  string   `json:"text"`
			Trail int      `json:"trail,omitempty"`
			Rows  []string `json:"rows"`
		}{g.Text, g.Trail, rows})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(ff)
}

func LoadFont(r io.Reader) (*Font, error) {
	var ff fontFile
	if err := json.NewDecoder(r).Decode(&ff); err != nil {
		return nil, fmt.Errorf("read font: %w", err)
	}
	f := &Font{}
	for i, fg := range ff.Glyphs {
		if len(fg.Rows) == 0 {
			return nil, fmt.Errorf("font glyph %d (%q) has no rows", i, fg.Text)
		}
		g := Glyph{Text: fg.Text, Trail: fg.Trail, W: len(fg.Rows[0]), H: len(fg.Rows)}
		for _, row := range fg.Rows {
			if len(row) != g.W {
				return nil, fmt.Errorf("font glyph %d (%q) has ragged rows", i, fg.Text)
			}
			for _, c := range row {
				g.Bits = append(g.Bits, c == '#')
			}
		}
		f.Glyphs = append(f.Glyphs, g)
	}
	return f, nil
}

// lookAlikes maps each single character to the set of characters whose
// glyph has an identical bitmap, for example "I" and "l" in VENUE's list
// font. No reader can tell these apart by shape.
func (f *Font) lookAlikes() map[rune]string {
	m := map[rune]string{}
	for i, a := range f.Glyphs {
		for _, b := range f.Glyphs[i+1:] {
			ra, rb := []rune(a.Text), []rune(b.Text)
			if len(ra) != 1 || len(rb) != 1 || ra[0] == rb[0] || !a.sameBitmap(b) {
				continue
			}
			for _, r := range []rune{ra[0], rb[0]} {
				if !strings.ContainsRune(m[r], ra[0]) {
					m[r] += string(ra[0])
				}
				if !strings.ContainsRune(m[r], rb[0]) {
					m[r] += string(rb[0])
				}
			}
		}
	}
	return m
}

// Equal reports whether two names are the same, treating look-alike
// characters (see lookAlikes) as equal. Use it to find a name on screen.
func (f *Font) Equal(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) != len(rb) {
		return false
	}
	alike := f.lookAlikes()
	for i := range ra {
		if ra[i] != rb[i] && !strings.ContainsRune(alike[ra[i]], rb[i]) {
			return false
		}
	}
	return true
}

// resolveLookAlikes picks a display form for characters that have a
// look-alike. It is a guess from the neighbours; matching uses Equal.
// The capital is chosen when the character is a word by itself ("I"),
// is followed by a capital that is not itself a look-alike ("IO", "IEM"),
// ends a word after a capital ("DI"), or starts a word before a
// lowercase consonant ("Ipod", "In"). Otherwise the lowercase: "last",
// "Click", "Channel", "ll".
func (f *Font) resolveLookAlikes(s string) string {
	alike := f.lookAlikes()
	rs := []rune(s)
	for i, r := range rs {
		set := alike[r]
		if set == "" {
			continue
		}
		var upper, lower rune
		for _, c := range set {
			switch {
			case unicode.IsUpper(c):
				upper = c
			case unicode.IsLower(c):
				lower = c
			}
		}
		if upper == 0 || lower == 0 {
			continue
		}
		startsWord := i == 0 || rs[i-1] == ' '
		endsWord := i == len(rs)-1 || rs[i+1] == ' '
		beforeCapital := i+1 < len(rs) && unicode.IsUpper(rs[i+1]) && alike[rs[i+1]] == ""
		afterCapital := i > 0 && unicode.IsUpper(rs[i-1])
		beforeConsonant := i+1 < len(rs) && unicode.IsLower(rs[i+1]) && alike[rs[i+1]] == "" && !strings.ContainsRune("aeiouy", rs[i+1])
		if (startsWord && endsWord) || beforeCapital || (endsWord && afterCapital) || (startsWord && beforeConsonant) {
			rs[i] = upper
		} else {
			rs[i] = lower
		}
	}
	return string(rs)
}

// ReadTight reads a row as ReadRow does, and also reads a segment the
// font does not know as two or more glyphs it does know, set with no
// gap between them: in the small field font a 4 touches whatever
// follows it. A segment that splits in no way, or in ways that give
// different text, still reads as "?".
func (f *Font) ReadTight(img *image.RGBA, row image.Rectangle) string {
	m := NewMask(img, row)
	var sb strings.Builder
	trail := defaultTrail
	segs := Segments(m)
	for i, s := range segs {
		if i > 0 && s.X0-segs[i-1].X1-1 >= trail+spaceExtra {
			sb.WriteByte(' ')
		}
		trail = defaultTrail
		if g := f.classify(glyphOf(m, s)); g != nil {
			sb.WriteString(g.Text)
			if g.Trail != 0 {
				trail = g.Trail
			}
			continue
		}
		if found := f.split(m, s, 3); len(found) == 1 {
			for text := range found {
				sb.WriteString(text)
			}
		} else {
			sb.WriteByte('?')
		}
	}
	return f.resolveLookAlikes(sb.String())
}

// split returns every text that s reads as when cut into at most parts
// known glyphs.
func (f *Font) split(m *Mask, s Segment, parts int) map[string]bool {
	out := map[string]bool{}
	if g := f.classify(glyphOf(m, s)); g != nil {
		out[g.Text] = true
	}
	if parts < 2 {
		return out
	}
	for cut := s.X0 + 1; cut <= s.X1; cut++ {
		head := f.classify(glyphOf(m, Segment{s.X0, cut - 1}))
		if head == nil {
			continue
		}
		for rest := range f.split(m, Segment{cut, s.X1}, parts-1) {
			out[head.Text+rest] = true
		}
	}
	return out
}
