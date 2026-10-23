package text

import (
	"bytes"
	"image"
	"strings"
	"testing"
)

type sample struct {
	file  string
	row   image.Rectangle
	label string // touching letters in [brackets]
	green bool   // selected row
}

func rowAt(x0, x1, y0, i int) image.Rectangle {
	return image.Rect(x0, y0+20*i, x1, y0+20+20*i)
}

// Every list row with known text in the reference screenshots.
func samples() []sample {
	var s []sample
	folders := []string{"Andy O[rt]iz Setup", "Baseline", "Demo Sh[ow]s", "Nate Stu[ff]", "Se[rv]ices", "Stephen Stay Out", "Stephen's Mixes", "You can come in and do whatever"}
	for i, l := range folders {
		s = append(s, sample{"filing-load.png", rowAt(15, 272, 142, i), l, i == 1})
	}
	shows := []string{"Baseline 10.16.26", "Baseline 10.18.26", "Baseline 6.5.25", "Baseline 6.8.25", "Member Meeting"}
	for i, l := range shows {
		s = append(s, sample{"filing-load.png", rowAt(330, 587, 142, i), l, i == 1})
	}
	presets := []string{"Acoustic", "Acoustic_1", "Bass", "E Guitar", "Godwin", "HandHeld", "josh", "Justin", "Justin_1", "Kick test"}
	for i, l := range presets {
		s = append(s, sample{"channel-presets.png", rowAt(26, 250, 176, i), l, false})
	}
	return s
}

func plain(label string) string {
	return strings.NewReplacer("[", "", "]", "").Replace(label)
}

func learnAll(t *testing.T, f *Font, keep func(sample) bool) {
	t.Helper()
	imgs := map[string]*image.RGBA{}
	for _, s := range samples() {
		if !keep(s) {
			continue
		}
		if imgs[s.file] == nil {
			imgs[s.file] = loadPNG(t, s.file)
		}
		if err := f.Learn(imgs[s.file], s.row, s.label); err != nil {
			t.Fatalf("Learn(%q): %v", s.label, err)
		}
	}
}

func TestReadRowReturnsLearnedText(t *testing.T) {
	f := &Font{}
	learnAll(t, f, func(sample) bool { return true })
	imgs := map[string]*image.RGBA{}
	for _, s := range samples() {
		if imgs[s.file] == nil {
			imgs[s.file] = loadPNG(t, s.file)
		}
		if got := f.ReadRow(imgs[s.file], s.row); got != plain(s.label) {
			t.Errorf("ReadRow = %q, want %q", got, plain(s.label))
		}
	}
}

func TestReadsSelectedRowsWithFontLearnedFromNormalRows(t *testing.T) {
	f := &Font{}
	learnAll(t, f, func(s sample) bool { return !s.green })
	img := loadPNG(t, "filing-load.png")
	for _, s := range samples() {
		if !s.green {
			continue
		}
		if got := f.ReadRow(img, s.row); got != plain(s.label) {
			t.Errorf("green row: ReadRow = %q, want %q", got, plain(s.label))
		}
	}
}

func TestUnknownGlyphsReadAsQuestionMarks(t *testing.T) {
	f := &Font{}
	img := loadPNG(t, "channel-presets.png")
	if err := f.Learn(img, rowAt(26, 250, 176, 2), "Bass"); err != nil {
		t.Fatal(err)
	}
	got := f.ReadRow(img, rowAt(26, 250, 176, 4)) // "Godwin": no letter in common
	if got != "??????" {
		t.Errorf("ReadRow = %q, want ??????", got)
	}
}

func TestLearnRejectsLabelThatDoesNotFitSegments(t *testing.T) {
	f := &Font{}
	img := loadPNG(t, "filing-load.png")
	err := f.Learn(img, rowAt(15, 272, 142, 0), "Andy Ortiz Setup") // "rt" touches
	if err == nil {
		t.Fatal("Learn accepted 14 letters for 13 segments")
	}
	if !strings.Contains(err.Error(), "13 segments") {
		t.Errorf("error %q should give the segment count", err)
	}
	if len(f.Glyphs) != 0 {
		t.Errorf("failed Learn added %d glyphs", len(f.Glyphs))
	}
}

func TestFontSurvivesSaveAndLoad(t *testing.T) {
	f := &Font{}
	learnAll(t, f, func(sample) bool { return true })
	var buf bytes.Buffer
	if err := f.Save(&buf); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadFont(&buf)
	if err != nil {
		t.Fatal(err)
	}
	img := loadPNG(t, "filing-load.png")
	if got := loaded.ReadRow(img, rowAt(15, 272, 142, 7)); got != "You can come in and do whatever" {
		t.Errorf("loaded font reads %q", got)
	}
}

func TestReadRowsStopsAtEmptyRows(t *testing.T) {
	f := &Font{}
	learnAll(t, f, func(sample) bool { return true })
	img := loadPNG(t, "filing-load.png")
	got := f.ReadRows(img, image.Rect(330, 142, 587, 620), 20)
	want := []string{"Baseline 10.16.26", "Baseline 10.18.26", "Baseline 6.5.25", "Baseline 6.8.25", "Member Meeting"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("ReadRows = %q, want %q", got, want)
	}
}

func folderShow(i int) image.Rectangle { return rowAt(330, 587, 142, i) }

// learnIl teaches a font both "I" and "l", whose bitmaps are identical in
// VENUE's list font.
func learnIl(t *testing.T) *Font {
	t.Helper()
	f := &Font{}
	learnAll(t, f, func(sample) bool { return true })
	if err := f.Learn(loadPNG(t, "folder-6.png"), folderShow(0), "I told you n[ot] to open Hinders"); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestIAndLowercaseLShareOneBitmap(t *testing.T) {
	f := learnIl(t)
	got := f.ReadRow(loadPNG(t, "folder-1.png"), folderShow(5)) // "last"
	if !f.Equal(got, "last") {
		t.Errorf("ReadRow = %q, want it to equal last", got)
	}
	if got != "last" {
		t.Errorf("ReadRow = %q, want a word-initial l before lowercase shown as l", got)
	}
}

func TestStandaloneIIsShownAsCapital(t *testing.T) {
	f := learnIl(t)
	got := f.ReadRow(loadPNG(t, "folder-6.png"), folderShow(0))
	if got != "I told you not to open Hinders" {
		t.Errorf("ReadRow = %q", got)
	}
}

func TestEqualTreatsOnlyLookAlikesAsSame(t *testing.T) {
	f := learnIl(t)
	tests := []struct {
		a, b string
		want bool
	}{
		{"Plug-Ins", "Plug-lns", true},
		{"Clear", "CIear", true},
		{"Baseline", "Basel1ne", false},
		{"Baseline", "Baseline 2", false},
	}
	for _, tt := range tests {
		if got := f.Equal(tt.a, tt.b); got != tt.want {
			t.Errorf("Equal(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestDoubleLowercaseLStaysLowercase(t *testing.T) {
	f := learnIl(t)
	demo := loadPNG(t, "folder-2.png")
	if err := f.Learn(demo, folderShow(11), "VCA Spill Example"); err != nil {
		t.Fatal(err)
	}
	if got := f.ReadRow(demo, folderShow(11)); got != "VCA Spill Example" {
		t.Errorf("ReadRow = %q, want VCA Spill Example", got)
	}
}
