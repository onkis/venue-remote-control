package console

import (
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/internal/screen"
)

const screens = "../../testdata/screens/3.1.1.286/"

func loadPNG(t *testing.T, name string) *image.RGBA {
	t.Helper()
	f, err := os.Open(screens + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

func newConsole(t *testing.T, d *screen.DryRun) *Console {
	t.Helper()
	c, err := New(screen.New(d), "3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOpenFilingLoadFromInputs(t *testing.T) {
	// Filing opens on the sub-tab used last; here that is Save.
	d := screen.NewDryRun(loadPNG(t, "inputs.png"), loadPNG(t, "filing-save.png"), loadPNG(t, "filing-load.png"))
	if err := newConsole(t, d).OpenFilingLoad(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []image.Point{{325, 27}, {39, 82}} // Filing tab, then LOAD sub-tab
	if got := d.Clicks(); !equalPoints(got, want) {
		t.Errorf("clicks = %v, want %v", got, want)
	}
}

func TestOpenFilingLoadFromSaveTab(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "filing-save.png"), loadPNG(t, "filing-load.png"))
	if err := newConsole(t, d).OpenFilingLoad(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, want := d.Clicks(), []image.Point{{39, 82}}; !equalPoints(got, want) {
		t.Errorf("clicks = %v, want %v", got, want)
	}
}

func TestOpenFilingLoadWhenAlreadyThere(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "filing-load.png"))
	if err := newConsole(t, d).OpenFilingLoad(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := d.Clicks(); len(got) != 0 {
		t.Errorf("clicked %v although Filing > Load was already open", got)
	}
}

func TestReadsFolderAndShowLists(t *testing.T) {
	c := newConsole(t, screen.NewDryRun(loadPNG(t, "filing-load.png")))
	folders, err := c.Folders()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(folders, "|"); got != "Andy Ortiz Setup|Baseline|Demo Shows|Nate Stuff|Services|Stephen Stay Out|Stephen's Mixes|You can come in and do whatever" {
		t.Errorf("Folders = %q", folders)
	}
	shows, err := c.Shows()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(shows, "|"); got != "Baseline 10.16.26|Baseline 10.18.26|Baseline 6.5.25|Baseline 6.8.25|Member Meeting" {
		t.Errorf("Shows = %q", shows)
	}
}

func TestSelectFolderAlreadySelectedDoesNotClick(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "filing-load.png"))
	if err := newConsole(t, d).SelectFolder(context.Background(), "Baseline"); err != nil {
		t.Fatal(err)
	}
	if got := d.Clicks(); len(got) != 0 {
		t.Errorf("clicked %v although Baseline was already selected", got)
	}
}

func TestSelectFolderClicksItsRow(t *testing.T) {
	before := loadPNG(t, "filing-load.png")
	// After the click the Services row (row 4) is green. No screenshot of
	// that exists yet, so paint row 4 with the selected Baseline row
	// (row 1); only the highlight is checked.
	after := loadPNG(t, "filing-load.png")
	draw.Draw(after, image.Rect(10, 222, 276, 242), before, image.Pt(10, 162), draw.Src)

	d := screen.NewDryRun(before, after)
	if err := newConsole(t, d).SelectFolder(context.Background(), "Services"); err != nil {
		t.Fatal(err)
	}
	if got, want := d.Clicks(), []image.Point{{143, 232}}; !equalPoints(got, want) {
		t.Errorf("clicks = %v, want %v (centre of row 4)", got, want)
	}
}

func TestSelectMissingFolderListsWhatIsThere(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "filing-load.png"))
	err := newConsole(t, d).SelectFolder(context.Background(), "Sunday")
	if err == nil || !strings.Contains(err.Error(), "Nate Stuff") {
		t.Fatalf("err = %v, want error listing the folders", err)
	}
	if got := d.Clicks(); len(got) != 0 {
		t.Errorf("clicked %v for a folder that is not there", got)
	}
}

func equalPoints(a, b []image.Point) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestOpenFilingLoadRetriesSwallowedClick(t *testing.T) {
	d := screen.NewDryRun(loadPNG(t, "inputs.png"), loadPNG(t, "filing-save.png"), loadPNG(t, "filing-load.png"))
	d.IgnoreClicks(1)
	c := newConsole(t, d)
	c.ClickWait = 200 * time.Millisecond
	if err := c.OpenFilingLoad(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []image.Point{{325, 27}, {325, 27}, {39, 82}}
	if got := d.Clicks(); !equalPoints(got, want) {
		t.Errorf("clicks = %v, want %v", got, want)
	}
}

func TestSelectFolderRetriesSwallowedClick(t *testing.T) {
	before := loadPNG(t, "filing-load.png")
	after := loadPNG(t, "filing-load.png")
	draw.Draw(after, image.Rect(10, 222, 276, 242), before, image.Pt(10, 162), draw.Src)
	d := screen.NewDryRun(before, after)
	d.IgnoreClicks(1)
	c := newConsole(t, d)
	c.ClickWait = 200 * time.Millisecond
	if err := c.SelectFolder(context.Background(), "Services"); err != nil {
		t.Fatal(err)
	}
	if n := len(d.Clicks()); n != 2 {
		t.Errorf("clicked %d times, want 2", n)
	}
}

func TestSelectShowMatchesNameWithLookAlikeLetters(t *testing.T) {
	// The font cannot tell "I" from "l"; the reader shows "Plug-lns".
	before := loadPNG(t, "folder-2.png")
	after := loadPNG(t, "folder-2.png")
	green := loadPNG(t, "filing-load.png") // selected show row at y 162
	draw.Draw(after, image.Rect(328, 302, 590, 322), green, image.Pt(328, 162), draw.Src)
	d := screen.NewDryRun(before, after)
	if err := newConsole(t, d).SelectShow(context.Background(), "SC48 Console with Plug-Ins"); err != nil {
		t.Fatal(err)
	}
	if got, want := d.Clicks(), []image.Point{{458, 312}}; !equalPoints(got, want) {
		t.Errorf("clicks = %v, want %v (row 8)", got, want)
	}
}

func TestFindRowRejectsNamesThatDifferOnlyByLookAlikes(t *testing.T) {
	c := newConsole(t, screen.NewDryRun(loadPNG(t, "filing-load.png")))
	_, err := c.findRow([]string{"Plug-Ins", "Plug-lns", "Other"}, "Plug-Ins")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("err = %v, want ambiguous", err)
	}
	if i, err := c.findRow([]string{"Other", "Plug-lns"}, "Plug-Ins"); err != nil || i != 1 {
		t.Errorf("findRow = %d, %v; want 1, nil", i, err)
	}
}
