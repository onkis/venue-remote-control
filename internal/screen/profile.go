package screen

import (
	"fmt"
	"image"
)

// Profile describes the console the templates were captured from. The
// driver refuses to act on a screen that does not match, because every
// template and coordinate depends on the VENUE version and resolution.
type Profile struct {
	Version string
	Size    image.Point
	// Fingerprint templates appear on every page of this version.
	Fingerprint []Template
}

// Check returns an error if img is not a screen from this profile.
func (p Profile) Check(img *image.RGBA) error {
	if got := img.Bounds().Size(); got != p.Size {
		return fmt.Errorf("console screen is %dx%d, templates are for %dx%d", got.X, got.Y, p.Size.X, p.Size.Y)
	}
	for _, t := range p.Fingerprint {
		if _, ok := Find(img, t, 4); !ok {
			return fmt.Errorf("console screen does not look like VENUE %s (%s not found); refusing to run", p.Version, t.Name)
		}
	}
	return nil
}

// Open checks that the console behind s matches p and returns a Screen
// for it. Every caller that acts on the console goes through Open.
func Open(s Session, p Profile) (*Screen, error) {
	img, err := s.Capture(image.Rectangle{Max: s.Size()})
	if err != nil {
		return nil, fmt.Errorf("capture console screen: %w", err)
	}
	if err := p.Check(img); err != nil {
		return nil, err
	}
	return New(s), nil
}
