package mixer

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/screen"
)

// namer is a Live over recorded screens that reads names.
func namer(t *testing.T, cache string, restoreAfter time.Duration, frames ...string) (*Live, *screen.DryRun) {
	t.Helper()
	layout, err := assets.Layout("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	font, err := assets.NameFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	var imgs []*image.RGBA
	for _, f := range frames {
		imgs = append(imgs, loadPNG(t, f))
	}
	d := screen.NewDryRun(imgs...)
	l, err := NewLive(dryRunSource{d}, layout, Options{PollWait: 2 * time.Millisecond, RestoreAfter: restoreAfter, NameFont: font, NameCache: cache, NoNameSweep: true})
	if err != nil {
		t.Fatal(err)
	}
	l.settle = 0
	l.nameTimes = nameTimes{settle: 30 * time.Millisecond, wait: 500 * time.Millisecond, quiet: 0}
	t.Cleanup(l.Close)
	return l, d
}

func nameOf(l *Live, strip string) (Control, bool) {
	c, ok := l.State().Controls[strip+".name"]
	return c, ok
}

func TestNameFontReadsTheRecordedNames(t *testing.T) {
	layout, _ := assets.Layout("3.1.1.286")
	font, err := assets.NameFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	box := layout.Panel.NameRect()
	for file, want := range map[string]string{
		"inputs.png": "Hat", "inputs-ch28-clear.png": "Ipod", "inputs-ch28-muted.png": "Ipod", "outputs.png": "Strings",
		"first.png": "Acoustic", "filing.png": "Vox 1", "name-aco2.png": "Aco2", "name-ch25.png": "Ch 25",
		"name-subs.png": "Subs", "name-ipod.png": "ipod", "name-vox.png": "vox", "name-guitar.png": "Guitar",
	} {
		if got := font.ReadRow(loadPNG(t, file), box); got != want {
			t.Errorf("%s: read %q, want %q", file, got, want)
		}
	}
}

func TestSelectedStripNameIsReadForFree(t *testing.T) {
	// Channel 6 is selected in inputs.png, and the box says Hat.
	l, d := namer(t, "", time.Hour, "inputs.png")
	eventually(t, "the name", func() bool { c, _ := nameOf(l, "in.6"); return c.Value == "Hat" })
	if c, _ := nameOf(l, "in.6"); c.From != FromConsole {
		t.Errorf("name = %+v", c)
	}
	if _, ok := nameOf(l, "in.28"); ok {
		t.Error("a strip that was never selected has a name")
	}
	if n := len(d.Actions()); n != 0 {
		t.Errorf("reading the selected strip's name sent %d actions", n)
	}
	// On the Outputs page the selected strip is a VCA.
	l2, _ := namer(t, "", time.Hour, "outputs.png")
	eventually(t, "the output name", func() bool {
		for id, c := range l2.State().Controls {
			if strings.HasSuffix(id, ".name") && c.Value == "Strings" {
				return strings.HasPrefix(id, "vca.")
			}
		}
		return false
	})
}

func TestSweepReadsNamesAndRestoresTheSelection(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "var", "names.json")
	// The operator has channel 6 selected. The sweep selects 28; later
	// the Hub puts 6 back.
	l, d := namer(t, cache, 150*time.Millisecond, "inputs.png", "inputs-ch28-clear.png", "inputs.png")
	var progress []Status
	var mu sync.Mutex
	events, stop := l.Subscribe()
	defer stop()
	go func() {
		for e := range events {
			if e.Status != nil && e.Status.NamesTotal > 0 {
				mu.Lock()
				progress = append(progress, *e.Status)
				mu.Unlock()
			}
		}
	}()
	only := map[string]bool{"in.6": true, "in.28": true}
	if err := l.sweepNames(bg, func(id string) bool { return only[id] }); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"in.6": "Hat", "in.28": "Ipod"} {
		if c, _ := nameOf(l, id); c.Value != want || c.From != FromConsole {
			t.Errorf("%s name = %+v, want %q", id, c, want)
		}
	}
	// The sweep's one click selects channel 28; the Hub's restore may
	// already have followed it.
	if c := d.Clicks(); len(c) < 1 || len(c) > 2 || c[0] != image.Pt(452, 540) {
		t.Fatalf("clicks = %v, want the first to select channel 28", c)
	}
	eventually(t, "the selection put back", func() bool { return len(d.Clicks()) == 2 })
	if c := d.Clicks()[1]; c.Y != 540 || c == image.Pt(452, 540) {
		t.Errorf("restore click at %v, want channel 6's strip", c)
	}
	if st := l.State().Status; st.NamesTotal != 0 || st.NamesDone != 0 {
		t.Errorf("progress left at %d/%d after the sweep", st.NamesDone, st.NamesTotal)
	}
	mu.Lock()
	last := Status{}
	if len(progress) > 0 {
		last = progress[len(progress)-1]
	}
	mu.Unlock()
	if last.NamesDone != 2 || last.NamesTotal != 2 {
		t.Errorf("last progress = %d/%d, want 2/2", last.NamesDone, last.NamesTotal)
	}

	// The cache holds both, and a new run shows them at once, unconfirmed.
	data, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	var f namesFile
	if json.Unmarshal(data, &f) != nil || f.Shows[""]["in.6"] != "Hat" || f.Shows[""]["in.28"] != "Ipod" {
		t.Errorf("cache = %s", data)
	}
	l2, _ := namer(t, cache, time.Hour, "inputs-ch28-clear.png")
	if c, _ := nameOf(l2, "in.6"); c.Value != "Hat" || c.From != FromCache {
		t.Errorf("cached in.6 = %+v, want Hat from the cache", c)
	}
	// Channel 28 is selected in that screen, so it is confirmed again.
	eventually(t, "the cached name confirmed", func() bool { c, _ := nameOf(l2, "in.28"); return c.From == FromConsole })
}

func TestAWriteQueuedDuringASweepRunsBeforeTheNextStrip(t *testing.T) {
	l, _ := namer(t, "", time.Hour, "inputs.png", "inputs-ch28-clear.png")
	var mu sync.Mutex
	var order []string
	note := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }
	queued := make(chan struct{})
	if err := l.Do(bg, Command{Name: "hook", Priority: Write, Run: func(*Turn) error {
		l.sweepStep = func(id string) {
			note("strip " + id)
			if id == "in.6" {
				go l.Do(bg, Command{Name: "a write", Priority: Write, Run: func(*Turn) error { note("write"); return nil }})
				time.Sleep(50 * time.Millisecond) // long enough to be queued
				close(queued)
			}
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	only := map[string]bool{"in.6": true, "in.28": true}
	if err := l.sweepNames(bg, func(id string) bool { return only[id] }); err != nil {
		t.Fatal(err)
	}
	<-queued
	mu.Lock()
	defer mu.Unlock()
	if got := strings.Join(order, ", "); got != "strip in.6, write, strip in.28" {
		t.Errorf("order = %s", got)
	}
}

func TestSweepNeedsAStripPageAndAFont(t *testing.T) {
	l, d := namer(t, "", time.Hour, "options.png")
	if err := l.SweepNames(bg); err == nil || !strings.Contains(err.Error(), "not on the Inputs or Outputs page") {
		t.Errorf("err = %v", err)
	}
	if n := len(d.Actions()); n != 0 {
		t.Errorf("%d actions sent", n)
	}
	plain, _ := newLive(t, "inputs.png")
	if err := plain.SweepNames(bg); err == nil {
		t.Error("a Live with no name font swept")
	}
	if _, err := CheckValue(NamesSweep, true); err != nil {
		t.Error(err)
	}
	if _, err := CheckValue(NamesSweep, "yes"); err == nil {
		t.Error("names.sweep accepted a value other than true")
	}
}

// Every name box saved from the console by `venue names capture` reads
// back as the name written beside it in labels.txt.
func TestNameFontReadsEveryCapturedName(t *testing.T) {
	font, err := assets.NameFont("3.1.1.286")
	if err != nil {
		t.Fatal(err)
	}
	dir := "../../testdata/screens/3.1.1.286/names"
	data, err := os.ReadFile(filepath.Join(dir, "labels.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 90 {
		t.Fatalf("labels.txt has %d names, want the two full pages", len(lines))
	}
	for _, line := range lines {
		id, label, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("labels.txt: bad line %q", line)
		}
		want := strings.NewReplacer("[", "", "]", "").Replace(label) // brackets mark touching letters
		img := loadPNG(t, "names/"+id+".png")
		if got := font.ReadRow(img, img.Bounds()); got != want {
			t.Errorf("%s: read %q, want %q", id, got, want)
		}
	}
}
