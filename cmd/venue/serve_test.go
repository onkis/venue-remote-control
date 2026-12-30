package main

import (
	"strings"
	"testing"

	"github.com/onkis/venue-remote-control/internal/mixer"
)

// While the console is down, the retries' changing errors print nothing.
func TestStatusLineSaysDownOnce(t *testing.T) {
	var out strings.Builder
	say := statusLine(&out)
	say(mixer.Status{})
	say(mixer.Status{Error: "connect to x: connection refused"})
	say(mixer.Status{Error: "console connection is down (connect to x: connection refused); next attempt in 700ms"})
	say(mixer.Status{Error: "console connection is down (connect to x: connection refused); next attempt in 500ms"})
	say(mixer.Status{Connected: true, Page: "inputs"})
	say(mixer.Status{Connected: true, Page: "inputs"})
	say(mixer.Status{Error: "read: EOF"})
	say(mixer.Status{Error: "next attempt in 200ms"})
	want := "console: console not connected\n" +
		"console: console not connected (connect to x: connection refused)\n" +
		"console: connected, inputs page\n" +
		"console: console not connected (read: EOF)\n"
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}
}
