// Package assets embeds the UI templates for each supported VENUE
// version. Each version has a directory under templates/ with a
// manifest.json and one PNG per template, cropped from a reference
// screenshot in testdata/screens/<version>/.
package assets

import (
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"path"

	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/strip"
	"github.com/onkis/venue-remote-control/internal/text"
)

//go:embed templates
var files embed.FS

type manifest struct {
	Version     string   `json:"version"`
	Size        [2]int   `json:"size"`
	Fingerprint []string `json:"fingerprint"`
	Templates   map[string]struct {
		From string `json:"from"`
		Rect [4]int `json:"rect"`
		// Anywhere searches the whole screen instead of only Rect.
		Anywhere bool `json:"anywhere"`
	} `json:"templates"`
	Layout strip.Layout `json:"layout"`
}

func loadManifest(version string) (*manifest, error) {
	data, err := files.ReadFile(path.Join("templates", version, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("no templates for VENUE %s", version)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("templates for VENUE %s: %w", version, err)
	}
	return &m, nil
}

// Profile returns the screen profile for a VENUE version.
func Profile(version string) (screen.Profile, error) {
	m, err := loadManifest(version)
	if err != nil {
		return screen.Profile{}, err
	}
	p := screen.Profile{Version: m.Version, Size: image.Pt(m.Size[0], m.Size[1])}
	for _, name := range m.Fingerprint {
		t, err := Template(version, name)
		if err != nil {
			return screen.Profile{}, err
		}
		p.Fingerprint = append(p.Fingerprint, t)
	}
	return p, nil
}

// Template returns a named template for a VENUE version.
func Template(version, name string) (screen.Template, error) {
	m, err := loadManifest(version)
	if err != nil {
		return screen.Template{}, err
	}
	entry, ok := m.Templates[name]
	if !ok {
		return screen.Template{}, fmt.Errorf("VENUE %s has no template %q", version, name)
	}
	f, err := files.Open(path.Join("templates", version, name+".png"))
	if err != nil {
		return screen.Template{}, fmt.Errorf("template %q: %w", name, err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return screen.Template{}, fmt.Errorf("template %q: %w", name, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	t := screen.Template{Name: name, Img: img}
	if !entry.Anywhere {
		t.Area = image.Rect(entry.Rect[0], entry.Rect[1], entry.Rect[2], entry.Rect[3])
	}
	return t, nil
}

// Font returns the list font for a VENUE version, learned from its
// reference screenshots (see docs/specs/01b-text-reader.md).
func Font(version string) (*text.Font, error) {
	f, err := files.Open(path.Join("templates", version, "font-list.json"))
	if err != nil {
		return nil, fmt.Errorf("no font for VENUE %s", version)
	}
	defer f.Close()
	return text.LoadFont(f)
}

// NameFont returns the font of the selected channel's name box. It is
// learned from the few names in the reference screenshots, so letters
// it has not seen read as "?".
func NameFont(version string) (*text.Font, error) {
	f, err := files.Open(path.Join("templates", version, "font-name.json"))
	if err != nil {
		return nil, fmt.Errorf("no name font for VENUE %s", version)
	}
	defer f.Close()
	return text.LoadFont(f)
}

// ValueFont returns the font of the level an aux send's name field
// shows while its knob is held.
func ValueFont(version string) (*text.Font, error) {
	f, err := files.Open(path.Join("templates", version, "font-value.json"))
	if err != nil {
		return nil, fmt.Errorf("no value font for VENUE %s", version)
	}
	defer f.Close()
	return text.LoadFont(f)
}

// Layout returns the strip-band geometry for a VENUE version, measured
// in spike 20 (docs/spikes/20-mixer-report.md).
func Layout(version string) (strip.Layout, error) {
	m, err := loadManifest(version)
	if err != nil {
		return strip.Layout{}, err
	}
	if len(m.Layout.Bands) == 0 {
		return strip.Layout{}, fmt.Errorf("VENUE %s has no strip layout", version)
	}
	return m.Layout, nil
}

// FieldFont returns the font of the number fields of the EQ block and
// the high-pass filter on the selected channel's panel.
func FieldFont(version string) (*text.Font, error) {
	f, err := files.Open(path.Join("templates", version, "font-field.json"))
	if err != nil {
		return nil, fmt.Errorf("no field font for VENUE %s", version)
	}
	defer f.Close()
	return text.LoadFont(f)
}
