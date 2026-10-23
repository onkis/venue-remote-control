// Package console performs VENUE operations (load a show, load or save a
// channel preset, ...) on top of the screen driver.
package console

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/screen"
	"github.com/mikeball/venue-remote-control/internal/text"
)

// stepTimeout bounds each wait for the screen to respond to a click.
const stepTimeout = 5 * time.Second

// clickAttempts is how many times a click that is safe to repeat is tried
// before giving up; the console occasionally swallows remote clicks.
const clickAttempts = 3

// rowHeight is the pitch of VENUE's list rows.
const rowHeight = 20

// List areas on the Filing > Load page (VENUE 3.1.1, 1024x768). Text
// starts 2 px inside the row to skip the selected-row border.
var (
	folderList = image.Rect(15, 142, 272, 622)
	showList   = image.Rect(330, 142, 587, 622)
)

// Console drives one VENUE console through its screen.
type Console struct {
	// LoadTimeout bounds how long a show load may take.
	LoadTimeout time.Duration
	// ClickWait is how long to wait for the screen to respond to a click
	// before clicking again.
	ClickWait time.Duration

	sc   *screen.Screen
	font *text.Font
	tmpl map[string]screen.Template
}

// New loads the templates and font for a VENUE version.
func New(sc *screen.Screen, version string) (*Console, error) {
	font, err := assets.Font(version)
	if err != nil {
		return nil, err
	}
	c := &Console{LoadTimeout: 60 * time.Second, ClickWait: 2 * time.Second, sc: sc, font: font, tmpl: map[string]screen.Template{}}
	for _, name := range []string{"tab-filing-inactive", "subtab-load-active", "subtab-load-inactive", "load-button", "status-busy"} {
		t, err := assets.Template(version, name)
		if err != nil {
			return nil, err
		}
		c.tmpl[name] = t
	}
	return c, nil
}

// OpenFilingLoad goes to the Filing page's Load tab from any page.
func (c *Console) OpenFilingLoad(ctx context.Context) error {
	active, inactive, filingTab := c.tmpl["subtab-load-active"], c.tmpl["subtab-load-inactive"], c.tmpl["tab-filing-inactive"]
	i, r, err := c.sc.WaitForAny(ctx, []screen.Template{active, inactive, filingTab}, stepTimeout)
	if err != nil {
		return fmt.Errorf("find the Filing page: %w", err)
	}
	if i == 0 {
		return nil
	}
	if i == 2 {
		// Filing opens on the sub-tab used last: Load or another one.
		onFiling := func(img *image.RGBA) bool { return c.visible(img, active) || c.visible(img, inactive) }
		if err := c.sc.ClickAndWait(ctx, filingTab.Name, centre(r), onFiling, clickAttempts, c.ClickWait); err != nil {
			return err
		}
		img, err := c.sc.Capture()
		if err != nil {
			return err
		}
		if c.visible(img, active) {
			return nil
		}
		if r, _ = screen.Find(img, inactive, c.sc.Tolerance); r.Empty() {
			return fmt.Errorf("Filing page opened without a LOAD sub-tab")
		}
	}
	onLoad := func(img *image.RGBA) bool { return c.visible(img, active) }
	return c.sc.ClickAndWait(ctx, inactive.Name, centre(r), onLoad, clickAttempts, c.ClickWait)
}

func (c *Console) visible(img *image.RGBA, t screen.Template) bool {
	_, ok := screen.Find(img, t, c.sc.Tolerance)
	return ok
}

// Folders returns the show folders listed on Filing > Load.
func (c *Console) Folders() ([]string, error) { return c.readList(folderList) }

// Shows returns the shows in the selected folder on Filing > Load.
func (c *Console) Shows() ([]string, error) { return c.readList(showList) }

func (c *Console) readList(area image.Rectangle) ([]string, error) {
	img, err := c.sc.Capture()
	if err != nil {
		return nil, err
	}
	return c.font.ReadRows(img, area, rowHeight), nil
}

// SelectFolder selects a show folder by exact name.
func (c *Console) SelectFolder(ctx context.Context, name string) error {
	return c.selectRow(ctx, folderList, "folder", name)
}

// SelectShow selects a show in the current folder by exact name.
func (c *Console) SelectShow(ctx context.Context, name string) error {
	return c.selectRow(ctx, showList, "show", name)
}

func (c *Console) selectRow(ctx context.Context, area image.Rectangle, kind, name string) error {
	img, err := c.sc.Capture()
	if err != nil {
		return err
	}
	rows := c.font.ReadRows(img, area, rowHeight)
	idx, err := c.findRow(rows, name)
	if err != nil {
		return err
	}
	if idx < 0 {
		return notFound(kind, name, rows)
	}
	row := image.Rect(area.Min.X, area.Min.Y+idx*rowHeight, area.Max.X, area.Min.Y+(idx+1)*rowHeight)
	if selected(img, row) {
		return nil
	}
	isSelected := func(img *image.RGBA) bool { return selected(img, row) }
	if err := c.sc.ClickAndWait(ctx, kind+"-row "+name, centre(row), isSelected, clickAttempts, c.ClickWait); err != nil {
		return fmt.Errorf("select %s %q: %w", kind, name, err)
	}
	return nil
}

// findRow returns the index of name in rows, treating characters the
// font cannot tell apart (such as I and l) as equal. Two matching rows
// are an error rather than a guess.
func (c *Console) findRow(rows []string, name string) (int, error) {
	idx := -1
	for i, r := range rows {
		if !c.font.Equal(r, name) {
			continue
		}
		if idx >= 0 {
			return -1, fmt.Errorf("%q is ambiguous: %q and %q differ only in letters that look identical on screen", name, rows[idx], r)
		}
		idx = i
	}
	return idx, nil
}

func notFound(kind, name string, rows []string) error {
	msg := fmt.Sprintf("%s %q is not in the list (%s)", kind, name, strings.Join(rows, ", "))
	for _, r := range rows {
		if strings.Contains(r, "?") {
			msg += "; some names have characters the font does not know yet (shown as ?), see docs/specs/01b-text-reader.md"
			break
		}
	}
	if len(rows) >= folderList.Dy()/rowHeight {
		msg += "; the list is full and may scroll, which is not supported yet"
	}
	return fmt.Errorf("%s", msg)
}

// selected reports whether a list row has VENUE's green selected-row
// background, judged by the row's median colour.
func selected(img *image.RGBA, row image.Rectangle) bool {
	var rs, gs, bs []int
	for y := row.Min.Y; y < row.Max.Y; y++ {
		for x := row.Min.X; x < row.Max.X; x++ {
			c := img.RGBAAt(x, y)
			rs, gs, bs = append(rs, int(c.R)), append(gs, int(c.G)), append(bs, int(c.B))
		}
	}
	r, g, b := median(rs), median(gs), median(bs)
	return g-r > 40 && g-b > 40
}

func median(v []int) int {
	var hist [256]int
	for _, x := range v {
		hist[x]++
	}
	seen := 0
	for i, n := range hist {
		seen += n
		if seen*2 >= len(v) {
			return i
		}
	}
	return 0
}

func centre(r image.Rectangle) image.Point {
	return image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
}
