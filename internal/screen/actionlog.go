package screen

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ActionLog writes one JSON line per action. When an action fails, it
// saves a screenshot to dir and records its path.
type ActionLog struct {
	mu  sync.Mutex
	w   io.Writer
	dir string
	n   int
}

// Entry is one line of the action log.
type Entry struct {
	Time       time.Time `json:"time"`
	Action     string    `json:"action"`
	Target     string    `json:"target,omitempty"`
	X          *int      `json:"x,omitempty"`
	Y          *int      `json:"y,omitempty"`
	Result     string    `json:"result"`
	Error      string    `json:"error,omitempty"`
	Screenshot string    `json:"screenshot,omitempty"`
}

func NewActionLog(w io.Writer, dir string) *ActionLog { return &ActionLog{w: w, dir: dir} }

// record writes an entry. If err is set and shot is not nil, the
// screenshot is saved alongside the log.
func (l *ActionLog) record(action, target string, at *image.Point, err error, shot image.Image) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e := Entry{Time: time.Now(), Action: action, Target: target, Result: "ok"}
	if at != nil {
		x, y := at.X, at.Y
		e.X, e.Y = &x, &y
	}
	if err != nil {
		e.Result, e.Error = "error", err.Error()
		if shot != nil {
			l.n++
			path := filepath.Join(l.dir, fmt.Sprintf("%s-%03d-%s.png", e.Time.Format("20060102-150405"), l.n, action))
			if f, ferr := os.Create(path); ferr == nil {
				if png.Encode(f, shot) == nil {
					e.Screenshot = path
				}
				f.Close()
			}
		}
	}
	line, _ := json.Marshal(e)
	l.w.Write(append(line, '\n'))
}
