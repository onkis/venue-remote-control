package screen

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDryRunAdvancesScreenOnClick(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	d := NewDryRun(inputs, filing)
	full := image.Rect(0, 0, 1024, 768)

	first, _ := d.Capture(full)
	if !bytes.Equal(first.Pix, inputs.Pix) {
		t.Fatal("dry run did not start on the first screen")
	}
	d.Click(image.Pt(325, 27))
	second, _ := d.Capture(full)
	if !bytes.Equal(second.Pix, filing.Pix) {
		t.Fatal("dry run did not advance to the second screen after a click")
	}
	d.Click(image.Pt(60, 27))
	third, _ := d.Capture(full)
	if !bytes.Equal(third.Pix, filing.Pix) {
		t.Fatal("dry run moved past its last screen")
	}
}

func TestDryRunRunsClickOnFlow(t *testing.T) {
	inputs := loadPNG(t, screens+"inputs.png")
	filing := loadPNG(t, screens+"filing-load.png")
	_, tab, load := consoleFixture(t)

	d := NewDryRun(inputs, filing)
	if err := New(d).ClickOn(context.Background(), tab, load, time.Second); err != nil {
		t.Fatalf("dry-run ClickOn: %v", err)
	}
	if got := d.Clicks(); len(got) != 1 || got[0] != image.Pt(325, 27) {
		t.Errorf("planned clicks = %v, want [(325,27)]", got)
	}
}

func TestClickOnWritesActionLog(t *testing.T) {
	sess, tab, load := consoleFixture(t)
	var buf bytes.Buffer
	sc := New(sess)
	sc.Log = NewActionLog(&buf, t.TempDir())

	if err := sc.ClickOn(context.Background(), tab, load, time.Second); err != nil {
		t.Fatal(err)
	}
	entries := readLog(t, &buf)
	var click map[string]any
	for _, e := range entries {
		if e["action"] == "click" {
			click = e
		}
	}
	if click == nil {
		t.Fatalf("no click entry in log: %v", entries)
	}
	if click["target"] != "tab-filing" || click["x"] != 325.0 || click["y"] != 27.0 || click["result"] != "ok" {
		t.Errorf("click entry = %v, want target tab-filing at (325,27) ok", click)
	}
}

func TestFailedActionLogsScreenshot(t *testing.T) {
	sess, _, load := consoleFixture(t)
	var buf bytes.Buffer
	dir := t.TempDir()
	sc := New(sess)
	sc.Log = NewActionLog(&buf, dir)

	if _, err := sc.WaitFor(context.Background(), load, 100*time.Millisecond); err == nil {
		t.Fatal("WaitFor succeeded on a missing template")
	}
	entries := readLog(t, &buf)
	last := entries[len(entries)-1]
	if last["result"] != "error" {
		t.Fatalf("last entry = %v, want result error", last)
	}
	path, _ := last["screenshot"].(string)
	if !strings.HasPrefix(path, dir) {
		t.Fatalf("screenshot path %q is not in the log dir %q", path, dir)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("screenshot not saved: %v", err)
	}
}

func readLog(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	sc := bufio.NewScanner(buf)
	for sc.Scan() {
		var e map[string]any
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatalf("log line is not JSON: %q", sc.Text())
		}
		out = append(out, e)
	}
	return out
}

func TestDryRunHoldAdvancesWithoutClick(t *testing.T) {
	a := loadPNG(t, screens+"load-before.png")
	busy := loadPNG(t, screens+"load-busy.png")
	after := loadPNG(t, screens+"load-after.png")
	d := NewDryRun(a, busy, after)
	d.Hold(1, 2) // busy shows for two captures, then the load finishes
	full := image.Rect(0, 0, 1024, 768)

	d.Click(image.Pt(467, 693))
	for i, want := range []*image.RGBA{busy, busy, after, after} {
		got, _ := d.Capture(full)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("capture %d after the click shows the wrong screen", i+1)
		}
	}
}

func TestDryRunIgnoreClicksDropsClicks(t *testing.T) {
	a := loadPNG(t, screens+"inputs.png")
	b := loadPNG(t, screens+"filing-load.png")
	d := NewDryRun(a, b)
	d.IgnoreClicks(1)
	full := image.Rect(0, 0, 1024, 768)

	d.Click(image.Pt(325, 27))
	if got, _ := d.Capture(full); !bytes.Equal(got.Pix, a.Pix) {
		t.Fatal("ignored click changed the screen")
	}
	d.Click(image.Pt(325, 27))
	if got, _ := d.Capture(full); !bytes.Equal(got.Pix, b.Pix) {
		t.Fatal("second click did not change the screen")
	}
	if n := len(d.Clicks()); n != 2 {
		t.Errorf("recorded %d clicks, want 2 (ignored clicks are still sent)", n)
	}
}
