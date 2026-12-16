package mixer

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"time"

	"github.com/onkis/venue-remote-control/internal/vnc"
)

// SnapshotStep is the control that recalls the snapshot after or before
// the last recalled one (spec 39). Its value is SnapshotNext or
// SnapshotPrev. A recall replaces the whole mix with the stored one.
const (
	SnapshotStep = "snapshot.step"
	SnapshotNext = "next"
	SnapshotPrev = "prev"
)

// SnapshotCurrent is the read-only control that names the last recalled
// snapshot. From the console it is a picture, not text: a PNG data URL
// of the status bar's row ("012 Key A" as the console draws it). The
// row turns italic once the mix is edited, and italic letters cannot be
// split for the font reader, so the picture is passed on as it is. The
// demo's value is plain text.
const SnapshotCurrent = "snapshot.current"

// PageSnapshots is the console page with the snapshot list.
const PageSnapshots = "snapshots"

// ErrNoSnapshot is returned by a snapshot step that recalled nothing:
// the list has no snapshot in that direction, or the console ignored
// the click.
var ErrNoSnapshot = errors.New("the console did not recall a snapshot")

func noSnapshot(dir string) error {
	word := "next"
	if dir == SnapshotPrev {
		word = "previous"
	}
	return fmt.Errorf("no %s snapshot: %w", word, ErrNoSnapshot)
}

const (
	// snapshotHold is how long a click on (–) or (+) holds the button.
	// 20 of 20 such clicks registered on the console (16 Dec 2026).
	snapshotHold = 20 * time.Millisecond
)

// snapshotMainWait is how long the MAIN sub-tab may take to be drawn
// after the Snapshots tab lights.
var snapshotMainWait = 300 * time.Millisecond

// snapshotWait is how long the status bar may take to show a recall. It
// took 21 to 62 ms on the console, and 783 ms once. Tests shorten it.
var snapshotWait = 2 * time.Second

// stepSnapshot recalls the next or previous snapshot by clicking (+) or
// (–) on the Snapshots page. The Hub puts the operator's page back once
// the queue is quiet.
//
// The command has no Key: two taps are two steps, and neither replaces
// the other.
func (l *Live) stepSnapshot(ctx context.Context, dir string) error {
	s := l.layout.Snapshots
	if s.Next == [2]int{} || s.RecalledRect().Empty() {
		return fmt.Errorf("%s: this console layout has no snapshot buttons: %w", SnapshotStep, ErrNoWrites)
	}
	tr := traceFrom(ctx)
	tr.enqueue()
	return l.Do(ctx, Command{Name: "recall " + dir + " snapshot", Priority: Write, Run: func(t *Turn) error {
		tr.start()
		l.lastWrite = time.Now()
		l.tr = tr
		defer func() { l.tr = nil; tr.finish() }()
		l.letGo(t) // the pointer is needed elsewhere
		reached, err := l.clickSnapshotStep(t, dir)
		var shot image.Image
		if err != nil {
			if img, rerr := t.Refresh(); rerr == nil {
				shot = img // what the console showed when the recall failed
			}
		}
		l.log.RecordWrite(SnapshotStep, dir, reached, err, shot)
		if err != nil {
			return fmt.Errorf("%s: %w", SnapshotStep, err)
		}
		return nil
	}})
}

// clickSnapshotStep visits the Snapshots page, clicks (+) or (–), shows
// the new name, and goes straight back. It asks the console only for
// the small regions it needs: the tabs and the status bar's row.
// Reading a whole page costs about a second.
func (l *Live) clickSnapshotStep(t *Turn, dir string) (reached string, err error) {
	err = t.Visit(PageSnapshots, func() error {
		l.tr.step("page")
		reached, err = l.recallOnPage(t, dir)
		return err
	})
	l.tr.step("back")
	return reached, err
}

// recallOnPage does the recall with the Snapshots page showing.
func (l *Live) recallOnPage(t *Turn, dir string) (string, error) {
	s := l.layout.Snapshots
	// The sub-tab changes only while the page is on screen, so what was
	// last seen still holds. If MAIN was showing there is no need to
	// wait for that corner of the page to be drawn.
	if !l.snapshotsOnMain {
		// The page is drawn in pieces, so MAIN may not be drawn yet.
		// Only after a wait is a dark sub-tab taken to mean RECALL
		// SAFE is showing, which has other controls where the buttons
		// are.
		img, err := t.RefreshRect(s.MainTabRect())
		if err != nil {
			return "", err
		}
		for deadline := time.Now().Add(snapshotMainWait); !s.MainShowing(img) && time.Now().Before(deadline); {
			if img, err = t.RefreshRect(s.MainTabRect()); err != nil {
				return "", err
			}
		}
		if !s.MainShowing(img) {
			if err := t.Screen().ClickAtWith("snapshots main tab", image.Pt(s.MainTabClick[0], s.MainTabClick[1]), vnc.HoldSlow); err != nil {
				return "", err
			}
			for deadline := time.Now().Add(snapshotWait); !s.MainShowing(img); {
				if time.Now().After(deadline) {
					return "", errors.New("the Snapshots page did not show its MAIN tab")
				}
				if img, err = t.RefreshRect(s.MainTabRect()); err != nil {
					return "", err
				}
			}
		}
		l.snapshotsOnMain = true
	}
	l.tr.step("main")
	row := s.RecalledRect()
	pix := func(img *image.RGBA) []byte {
		r := row.Intersect(img.Rect)
		out := make([]byte, 0, r.Dx()*r.Dy()*4)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			out = append(out, img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)]...)
		}
		return out
	}
	// The status bar is on every page and the background poll keeps it
	// current, so the row as last known is the row before the click.
	img := t.Frame()
	if img == nil {
		var err error
		if img, err = t.RefreshRect(row); err != nil {
			return "", err
		}
	}
	before := pix(img)
	p, name := image.Pt(s.Next[0], s.Next[1]), "recall next snapshot"
	if dir == SnapshotPrev {
		p, name = image.Pt(s.Prev[0], s.Prev[1]), "recall previous snapshot"
	}
	// One click only. A second click after a slow recall would step twice.
	if err := t.Screen().ClickAtWith(name, p, snapshotHold); err != nil {
		return "", err
	}
	l.tr.step("click")
	var err error
	for deadline := time.Now().Add(snapshotWait); ; {
		if img, err = t.RefreshRect(row); err != nil {
			return "", err
		}
		if !bytes.Equal(pix(img), before) {
			break
		}
		if err := t.Context().Err(); err != nil {
			return "", err
		}
		if time.Now().After(deadline) {
			return "", noSnapshot(dir)
		}
	}
	l.tr.step("recalled")
	// Tell the browsers now: the next whole-screen read is a second
	// away. One more look, so a half-drawn row is not what they get;
	// onFrame corrects it if it was still drawing.
	if img, err = t.RefreshRect(row); err != nil {
		return "", err
	}
	l.readSnapshot(t, img)
	l.tr.step("name")
	return "recalled", nil
}

// readSnapshot publishes the status bar's last-recalled row as
// SnapshotCurrent whenever its pixels change.
func (l *Live) readSnapshot(t *Turn, img *image.RGBA) {
	row := l.layout.Snapshots.RecalledRect().Intersect(img.Rect)
	if row.Empty() {
		return
	}
	crop := image.NewRGBA(image.Rect(0, 0, row.Dx(), row.Dy()))
	for y := 0; y < row.Dy(); y++ {
		copy(crop.Pix[y*crop.Stride:], img.Pix[img.PixOffset(row.Min.X, row.Min.Y+y):img.PixOffset(row.Max.X, row.Min.Y+y)])
	}
	if bytes.Equal(crop.Pix, l.snapshotPix) {
		return
	}
	l.snapshotPix = crop.Pix
	// Keep only the columns with text, and a little room around them.
	last := -1
	for x := 0; x < crop.Rect.Dx(); x++ {
		for y := 0; y < crop.Rect.Dy(); y++ {
			if c := crop.RGBAAt(x, y); max(c.R, c.G, c.B) >= 0x60 {
				last = x
				break
			}
		}
	}
	if last < 0 {
		t.Set(SnapshotCurrent, "", FromConsole)
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, crop.SubImage(image.Rect(0, 0, min(last+4, crop.Rect.Dx()), crop.Rect.Dy()))); err != nil {
		return
	}
	t.Set(SnapshotCurrent, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(buf.Bytes()), FromConsole)
}
