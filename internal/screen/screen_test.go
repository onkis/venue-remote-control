package screen

import (
	"bytes"
	"context"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// fakeSession plays the console from screenshots. A click inside a
// hotspot switches to that hotspot's screen.
type fakeSession struct {
	mu       sync.Mutex
	current  *image.RGBA
	hotspots map[image.Rectangle]*image.RGBA
	clicks   []image.Point
	captures int
	// after switches the screen once Capture has been called this many times.
	after     int
	afterShow *image.RGBA
}

func (f *fakeSession) Size() image.Point { return f.current.Bounds().Size() }

func (f *fakeSession) Capture(r image.Rectangle) (*image.RGBA, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.captures++
	if f.afterShow != nil && f.captures >= f.after {
		f.current, f.afterShow = f.afterShow, nil
	}
	return cropOf(f.current, r), nil
}

func (f *fakeSession) WaitChange(r image.Rectangle, prev *image.RGBA, timeout time.Duration) (*image.RGBA, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		cur, _ := f.Capture(r)
		if !bytes.Equal(cur.Pix, prev.Pix) {
			return cur, nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil, errors.New("did not change")
}

func (f *fakeSession) Click(p image.Point) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clicks = append(f.clicks, p)
	for r, next := range f.hotspots {
		if p.In(r) {
			f.current = next
		}
	}
	return nil
}

func (f *fakeSession) Type(string) error { return nil }
func (f *fakeSession) Key(vnc.Key) error { return nil }

func (f *fakeSession) ClickWith(p image.Point, _ time.Duration) error { return f.Click(p) }
func (f *fakeSession) PointerDown(image.Point) error                  { return nil }
func (f *fakeSession) PointerMove(image.Point) error                  { return nil }
func (f *fakeSession) PointerUp(image.Point) error                    { return nil }
func (f *fakeSession) KeyDown(vnc.Key) error                          { return nil }
func (f *fakeSession) KeyUp(vnc.Key) error                            { return nil }
func (f *fakeSession) Drag(_, to image.Point, _ int, _ time.Duration) error {
	return f.Click(to)
}

// filingTab is the inactive Filing tab on the Inputs page, measured by
// hand from inputs.png.
var filingTab = image.Rect(275, 8, 375, 46)

func consoleFixture(t *testing.T) (*fakeSession, Template, Template) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	sess := &fakeSession{current: inputs, hotspots: map[image.Rectangle]*image.RGBA{filingTab: filing}}
	tab := Template{Name: "tab-filing", Img: cropOf(inputs, filingTab)}
	load := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton)}
	return sess, tab, load
}

func TestWaitForReturnsVisibleTemplate(t *testing.T) {
	sess, tab, _ := consoleFixture(t)
	got, err := New(sess).WaitFor(context.Background(), tab, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got != filingTab {
		t.Errorf("WaitFor = %v, want %v", got, filingTab)
	}
}

func TestWaitForFindsTemplateThatAppearsLater(t *testing.T) {
	sess, _, load := consoleFixture(t)
	sess.after, sess.afterShow = 3, loadPNG(t, screens+"filing-load.png")
	got, err := New(sess).WaitFor(context.Background(), load, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got != loadButton {
		t.Errorf("WaitFor = %v, want %v", got, loadButton)
	}
}

func TestWaitForTimesOutNamingTemplate(t *testing.T) {
	sess, _, load := consoleFixture(t)
	_, err := New(sess).WaitFor(context.Background(), load, 200*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "filing-load-button") {
		t.Fatalf("err = %v, want timeout naming filing-load-button", err)
	}
}

func TestClickOnClicksCentreAndWaitsForExpected(t *testing.T) {
	sess, tab, load := consoleFixture(t)
	if err := New(sess).ClickOn(context.Background(), tab, load, time.Second); err != nil {
		t.Fatal(err)
	}
	if len(sess.clicks) != 1 || sess.clicks[0] != image.Pt(325, 27) {
		t.Errorf("clicks = %v, want one click at the tab centre (325,27)", sess.clicks)
	}
}

func TestClickOnDoesNotClickWhenTargetMissing(t *testing.T) {
	sess, _, load := consoleFixture(t)
	err := New(sess).ClickOn(context.Background(), load, load, 200*time.Millisecond)
	if err == nil {
		t.Fatal("ClickOn succeeded on a missing target")
	}
	if len(sess.clicks) != 0 {
		t.Errorf("clicked %v although the target was not on screen", sess.clicks)
	}
}

func TestClickOnFailsWhenExpectedNeverAppears(t *testing.T) {
	sess, tab, _ := consoleFixture(t)
	sess.hotspots = nil // the click does nothing
	never := Template{Name: "never", Img: cropOf(loadPNG(t, screens+"filing-load.png"), loadButton)}
	err := New(sess).ClickOn(context.Background(), tab, never, 200*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "never") {
		t.Fatalf("err = %v, want failure naming the expected template", err)
	}
}

func TestWaitForAnyReturnsWhichTemplateAppeared(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	tab := Template{Name: "tab-filing", Img: cropOf(inputs, filingTab), Area: filingTab}
	load := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton)}

	i, r, err := New(NewDryRun(filing)).WaitForAny(context.Background(), []Template{tab, load}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if i != 1 || r != loadButton {
		t.Errorf("WaitForAny = %d, %v; want 1, %v", i, r, loadButton)
	}
}

func TestWaitForAnyTimesOutNamingAll(t *testing.T) {
	filing := loadPNG(t, screens+"filing-load.png")
	inputs := loadPNG(t, screens+"inputs.png")
	tab := Template{Name: "tab-filing", Img: cropOf(inputs, filingTab), Area: filingTab}
	_, _, err := New(NewDryRun(filing)).WaitForAny(context.Background(), []Template{tab}, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "tab-filing") {
		t.Fatalf("err = %v, want timeout naming tab-filing", err)
	}
}

func TestClickAtClicksAndLogs(t *testing.T) {
	d := NewDryRun(loadPNG(t, screens+"inputs.png"))
	var buf bytes.Buffer
	sc := New(d)
	sc.Log = NewActionLog(&buf, t.TempDir())
	if err := sc.ClickAt("folder-row Services", image.Pt(143, 232)); err != nil {
		t.Fatal(err)
	}
	if got := d.Clicks(); len(got) != 1 || got[0] != image.Pt(143, 232) {
		t.Errorf("clicks = %v", got)
	}
	if !strings.Contains(buf.String(), `"target":"folder-row Services"`) {
		t.Errorf("log = %s", buf.String())
	}
}

func TestClickAndWaitRetriesIgnoredClick(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	load := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton)}
	d := NewDryRun(inputs, filing)
	d.IgnoreClicks(1) // e.g. someone touched a fader

	sc := New(d)
	done := func(img *image.RGBA) bool { _, ok := Find(img, load, 4); return ok }
	if err := sc.ClickAndWait(context.Background(), "tab-filing", image.Pt(325, 27), done, 3, 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if n := len(d.Clicks()); n != 2 {
		t.Errorf("clicked %d times, want 2", n)
	}
}

func TestClickAndWaitGivesUpAfterAttempts(t *testing.T) {
	d := NewDryRun(loadPNG(t, screens+"inputs.png"))
	never := func(*image.RGBA) bool { return false }
	err := New(d).ClickAndWait(context.Background(), "tab-filing", image.Pt(325, 27), never, 3, 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "3 clicks") {
		t.Fatalf("err = %v, want failure after 3 clicks", err)
	}
	if n := len(d.Clicks()); n != 3 {
		t.Errorf("clicked %d times, want 3", n)
	}
}

func TestClickAndWaitDoesNotRepeatAnAnsweredClick(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	load := Template{Name: "filing-load-button", Img: cropOf(filing, loadButton)}
	d := NewDryRun(inputs, filing)
	done := func(img *image.RGBA) bool { _, ok := Find(img, load, 4); return ok }
	if err := New(d).ClickAndWait(context.Background(), "tab-filing", image.Pt(325, 27), done, 3, 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if n := len(d.Clicks()); n != 1 {
		t.Errorf("clicked %d times, want 1", n)
	}
}
