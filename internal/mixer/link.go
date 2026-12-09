package mixer

import (
	"context"

	"github.com/mikeball/venue-remote-control/internal/vnc"
)

// LinkSource makes a *vnc.Link a Source. Put the console profile check
// in the Link's OnConnect.
type LinkSource struct{ Link *vnc.Link }

func (s LinkSource) Session(ctx context.Context) (Session, error) {
	c, err := s.Link.Client(ctx)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s LinkSource) Connects() int { return s.Link.Connects() }

var (
	_ Session = (*vnc.Client)(nil)
	_ Source  = LinkSource{}
)
