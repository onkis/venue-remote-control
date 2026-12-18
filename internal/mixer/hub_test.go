package mixer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/onkis/venue-remote-control/internal/screen"
)

var bg = context.Background()

func TestWritesRunBeforeReadsBeforeBackground(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	var r recorder
	release := hold(t, h)
	b := enqueue(t, h, r.cmd("sweep", Background))
	rd := enqueue(t, h, r.cmd("read", Read))
	w1 := enqueue(t, h, r.cmd("write 1", Write))
	w2 := enqueue(t, h, r.cmd("write 2", Write))
	release()
	for _, done := range []<-chan error{b, rd, w1, w2} {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if got, want := r.list(), []string{"write 1", "write 2", "read", "sweep"}; !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
}

func TestNewerFaderCommandReplacesQueuedOne(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	var r recorder
	fader := func(v int) Command {
		c := r.cmd(fmt.Sprintf("in.6.fader=%d", v), Write)
		c.Key = "in.6.fader"
		return c
	}
	release := hold(t, h)
	f1 := enqueue(t, h, fader(1))
	other := enqueue(t, h, r.cmd("in.7.mute", Write))
	f2 := enqueue(t, h, fader(2))
	f3 := enqueue(t, h, fader(3))
	release()

	if err := <-f1; !errors.Is(err, ErrSuperseded) {
		t.Errorf("first fader command: err = %v, want ErrSuperseded", err)
	}
	if err := <-f2; !errors.Is(err, ErrSuperseded) {
		t.Errorf("second fader command: err = %v, want ErrSuperseded", err)
	}
	if err := <-f3; err != nil {
		t.Errorf("latest fader command: %v", err)
	}
	if err := <-other; err != nil {
		t.Error(err)
	}
	// The latest value runs in the first one's place in the queue.
	if got, want := r.list(), []string{"in.6.fader=3", "in.7.mute"}; !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
}

func TestSweepYieldsToAWriteBetweenSteps(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	var r recorder
	var write <-chan error
	sweep := Command{Name: "sweep", Priority: Background, Run: func(tn *Turn) error {
		for step := 1; step <= 4; step++ {
			r.add(fmt.Sprintf("step %d", step))
			if step == 2 {
				write = enqueue(t, h, r.cmd("write", Write))
			}
			if err := tn.Yield(); err != nil {
				return err
			}
		}
		return nil
	}}
	if err := h.Do(bg, sweep); err != nil {
		t.Fatal(err)
	}
	if err := <-write; err != nil {
		t.Fatal(err)
	}
	if got, want := r.list(), []string{"step 1", "step 2", "write", "step 3", "step 4"}; !slices.Equal(got, want) {
		t.Errorf("ran %v, want the write to wait for exactly one step: %v", got, want)
	}
}

func TestYieldDoesNotRunWorkOfTheSameOrLowerPriority(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	var r recorder
	var other <-chan error
	err := h.Do(bg, Command{Name: "read", Priority: Read, Run: func(tn *Turn) error {
		other = enqueue(t, h, r.cmd("second read", Read))
		if err := tn.Yield(); err != nil {
			return err
		}
		r.add("first read done")
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	<-other
	if got, want := r.list(), []string{"first read done", "second read"}; !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
}

func selectCmd(n int) Command {
	return Command{Name: fmt.Sprintf("touch %d", n), Priority: Write, Run: func(t *Turn) error { return t.Select(n) }}
}

func TestSelectionIsRestoredOnceTheQueueIsQuiet(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})

	if err := h.Do(bg, selectCmd(28)); err != nil {
		t.Fatal(err)
	}
	if _, sel := sess.at(); sel != 28 {
		t.Fatalf("selected %d after the command, want 28", sel)
	}
	// More commands inside the quiet time keep it where the Hub needs it.
	time.Sleep(quiet / 2)
	if err := h.Do(bg, selectCmd(30)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(quiet / 2)
	if _, sel := sess.at(); sel != 30 {
		t.Fatalf("selected %d before the queue went quiet, want 30", sel)
	}
	eventually(t, "the operator's selection to come back", func() bool { _, sel := sess.at(); return sel == 6 })
	// And it is put back once, not over and over.
	n := sess.clickCount()
	time.Sleep(3 * quiet)
	if sess.clickCount() != n {
		t.Errorf("the Hub kept clicking after restoring: %d more clicks", sess.clickCount()-n)
	}
}

func TestSelectionIsNotRestoredIfTheOperatorChangedIt(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})

	if err := h.Do(bg, selectCmd(28)); err != nil {
		t.Fatal(err)
	}
	sess.operator(PageInputs, 12)
	n := sess.clickCount()
	time.Sleep(4 * quiet)
	if _, sel := sess.at(); sel != 12 || sess.clickCount() != n {
		t.Errorf("selected %d after %d more clicks; want the operator's 12 left alone", sel, sess.clickCount()-n)
	}
}

func TestOperatorChangeMidBurstBecomesTheNewPlaceToRestore(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})

	if err := h.Do(bg, selectCmd(28)); err != nil {
		t.Fatal(err)
	}
	sess.operator(PageInputs, 12)
	if err := h.Do(bg, selectCmd(30)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "restore to the operator's newer selection", func() bool { _, sel := sess.at(); return sel == 12 })
	time.Sleep(2 * quiet)
	if _, sel := sess.at(); sel != 12 {
		t.Errorf("selected %d, want it to stay on 12", sel)
	}
}

func TestUnreadableSelectionNeitherCancelsNorReplacesTheRestore(t *testing.T) {
	// Just after a selection changes, the screen can show two markers
	// and the selection cannot be read. A stream of commands for one
	// channel must not lose the operator's place because of that.
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})

	if err := h.Do(bg, selectCmd(28)); err != nil {
		t.Fatal(err)
	}
	sess.setBlur(true)
	clicks := sess.clickCount()
	for i := 0; i < 3; i++ {
		if err := h.Do(bg, selectCmd(28)); err != nil {
			t.Fatal(err)
		}
	}
	if sess.clickCount() != clicks {
		t.Errorf("%d extra clicks while the Hub's own selection was settling", sess.clickCount()-clicks)
	}
	time.Sleep(3 * quiet)
	if _, sel := sess.at(); sel != 28 {
		t.Fatalf("selection moved to %d while it could not be read", sel)
	}
	sess.setBlur(false)
	eventually(t, "the operator's selection to come back", func() bool { _, sel := sess.at(); return sel == 6 })
}

func TestSelectingTheStripAlreadySelectedClicksNothing(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})
	if err := h.Do(bg, selectCmd(6)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * quiet)
	if n := sess.clickCount(); n != 0 {
		t.Errorf("%d clicks, want none", n)
	}
}

func TestPageAndSelectionAreRestoredAfterAPageChange(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})

	err := h.Do(bg, Command{Name: "main fader", Priority: Write, Run: func(tn *Turn) error {
		if err := tn.ShowPage("outputs"); err != nil {
			return err
		}
		return tn.Select(3)
	}})
	if err != nil {
		t.Fatal(err)
	}
	if page, sel := sess.at(); page != "outputs" || sel != 3 {
		t.Fatalf("at %s/%d after the command, want outputs/3", page, sel)
	}
	if st := h.State().Status; st.Page != "outputs" {
		t.Errorf("status page = %q, want outputs", st.Page)
	}
	eventually(t, "the page to come back", func() bool { page, _ := sess.at(); return page == PageInputs })
}

func TestHubDoesNotSwitchBackAPageTheOperatorChose(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})
	eventually(t, "the first poll", func() bool { return h.State().Status.Page == PageInputs })
	if stale, _ := h.State().Status.Stale(); stale {
		t.Fatal("state is stale while the inputs page is showing")
	}

	sess.operator("outputs", 2)
	eventually(t, "the page change to be seen", func() bool { return h.State().Status.Page == "outputs" })
	time.Sleep(4 * quiet)
	if page, _ := sess.at(); page != "outputs" || sess.clickCount() != 0 {
		t.Errorf("page %s after %d clicks; want the operator's page left alone", page, sess.clickCount())
	}
	if stale, why := h.State().Status.Stale(); stale {
		t.Errorf("Stale() = %v, %q; the outputs page has a strip band too", stale, why)
	}
	if stale, why := (Status{Connected: true, Page: "filing"}).Stale(); !stale || !strings.Contains(why, "filing") {
		t.Errorf("Stale() = %v, %q; want stale because of the filing page", stale, why)
	}
}

func TestCommandsFailAtOnceWhileTheConsoleIsDown(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, src := newHub(t, sess, Options{})
	eventually(t, "connection", func() bool { return h.State().Status.Connected })

	down := errors.New("console unreachable")
	src.down(down)
	ran := false
	start := time.Now()
	err := h.Do(bg, Command{Name: "mute", Priority: Write, Run: func(*Turn) error { ran = true; return nil }})
	if !errors.Is(err, down) || ran {
		t.Fatalf("err = %v, ran = %v; want the connection error and no run", err, ran)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("the command waited %v for the console", d)
	}
	st := h.State().Status
	if stale, _ := st.Stale(); st.Connected || !stale || st.Error == "" {
		t.Errorf("status = %+v, want disconnected, stale, with an error", st)
	}
}

func TestReconnectMarksTheGapAndDropsThePendingRestore(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, src := newHub(t, sess, Options{})
	if err := h.Do(bg, Command{Name: "seed", Priority: Write, Run: func(tn *Turn) error {
		tn.Set("in.6.mute", true, FromConsole)
		return tn.Select(28)
	}}); err != nil {
		t.Fatal(err)
	}
	first := h.State().Status

	src.down(errors.New("gone"))
	eventually(t, "disconnect to show", func() bool { return !h.State().Status.Connected })
	fresh := newFakeSess(PageInputs, 9)
	time.Sleep(5 * time.Millisecond)
	src.reconnect(fresh)
	eventually(t, "reconnect to show", func() bool { return h.State().Status.Connected })

	st := h.State()
	if st.Status.Connects != first.Connects+1 || !st.Status.ConnectedAt.After(first.ConnectedAt) {
		t.Errorf("status after reconnect = %+v, was %+v", st.Status, first)
	}
	// The old value is kept, and its age shows it predates the gap.
	if c := st.Controls["in.6.mute"]; c.Value != true || !c.At.Before(st.Status.ConnectedAt) {
		t.Errorf("control = %+v, want the old value with a timestamp before the reconnect", c)
	}
	// The restore planned on the old connection must not be played on
	// the new one.
	time.Sleep(4 * quiet)
	if n := fresh.clickCount(); n != 0 {
		t.Errorf("%d clicks on the new connection, want none", n)
	}
}

func TestStateAndSubscribe(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	eventually(t, "first poll", func() bool { return h.State().Status.Page == PageInputs })
	events, cancel := h.Subscribe()
	defer cancel()

	set := func(v any, from Origin) {
		if err := h.Do(bg, Command{Name: "set", Priority: Read, Run: func(tn *Turn) error {
			tn.Set("in.6.fader", v, from)
			return nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	set(-5.0, FromClient)
	set(-5.0, FromConsole) // same value: no event, but the origin is updated
	set(-4.5, FromConsole)

	var got []any
	for len(got) < 2 {
		select {
		case ev := <-events:
			for _, c := range ev.Changes {
				got = append(got, c.Value)
			}
		case <-time.After(time.Second):
			t.Fatalf("got changes %v, want two", got)
		}
	}
	if got[0] != -5.0 || got[1] != -4.5 {
		t.Errorf("changes = %v, want -5 then -4.5", got)
	}

	st := h.State()
	if c := st.Controls["in.6.fader"]; c.Value != -4.5 || c.From != FromConsole || c.At.IsZero() {
		t.Errorf("control = %+v", c)
	}
	// State is a copy.
	st.Controls["in.6.fader"] = Control{Value: 99.0}
	if h.State().Controls["in.6.fader"].Value != -4.5 {
		t.Error("changing a State copy changed the Hub")
	}
}

func TestSlowSubscriberIsDropped(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	slow, cancelSlow := h.Subscribe()
	defer cancelSlow()
	if err := h.Do(bg, Command{Name: "flood", Priority: Read, Run: func(tn *Turn) error {
		for i := 0; i < subscriberBuffer+50; i++ {
			tn.Set("in.1.fader", float64(i), FromConsole)
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for range slow { // ends because the Hub closed the channel
		n++
	}
	if n > subscriberBuffer {
		t.Errorf("slow subscriber received %d events, more than its buffer", n)
	}
	// The Hub is unharmed.
	if err := h.Do(bg, Command{Name: "after", Priority: Read, Run: func(*Turn) error { return nil }}); err != nil {
		t.Fatal(err)
	}
}

func TestWritesAreLoggedAndReadsAreNot(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	log := screen.NewActionLog(lockedWriter{&mu, &buf}, t.TempDir())
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{Log: log})

	boom := errors.New("fader box not found")
	h.Do(bg, selectCmd(28))
	h.Do(bg, Command{Name: "in.3.fader", Priority: Write, Run: func(*Turn) error { return boom }})
	h.Do(bg, Command{Name: "peek", Priority: Read, Run: func(*Turn) error { return nil }})

	mu.Lock()
	out := buf.String()
	mu.Unlock()
	for _, want := range []string{
		`"action":"click","target":"select 28"`,
		`"action":"command","target":"touch 28","result":"ok"`,
		`"action":"command","target":"in.3.fader","result":"error","error":"in.3.fader: fader box not found"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log is missing %s\n%s", want, out)
		}
	}
	if strings.Contains(out, "peek") {
		t.Errorf("a read was logged:\n%s", out)
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func TestDoGivesUpOnACommandThatHasNotStarted(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	release := hold(t, h)
	ctx, cancel := context.WithCancel(bg)
	ran := false
	done := make(chan error, 1)
	go func() {
		done <- h.Do(ctx, Command{Name: "late", Priority: Write, Run: func(*Turn) error { ran = true; return nil }})
	}()
	eventually(t, "queued", func() bool { return h.queued() == 1 })
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	release()
	if err := h.Do(bg, Command{Name: "flush", Priority: Background, Run: func(*Turn) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Error("a cancelled command ran")
	}
}

func TestCloseFailsQueuedCommandsAndEndsSubscriptions(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	events, _ := h.Subscribe()
	release := hold(t, h)
	var r recorder
	queued := enqueue(t, h, r.cmd("never", Write))
	closed := make(chan struct{})
	go func() { h.Close(); close(closed) }()
	if err := <-queued; !errors.Is(err, ErrClosed) {
		t.Errorf("queued command: err = %v, want ErrClosed", err)
	}
	release()
	<-closed
	for range events {
	}
	if err := h.Do(bg, r.cmd("after close", Write)); !errors.Is(err, ErrClosed) {
		t.Errorf("Do after Close: err = %v, want ErrClosed", err)
	}
	if len(r.list()) != 0 {
		t.Errorf("ran %v after Close", r.list())
	}
}

func TestOnFrameSeesNewScreensAndCanSetState(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{OnFrame: func(tn *Turn, img *image.RGBA) {
		tn.Set("selected", float64(img.RGBAAt(1, 0).R), FromConsole)
	}})
	eventually(t, "first frame", func() bool { return h.State().Controls["selected"].Value == 6.0 })
	sess.operator(PageInputs, 14)
	eventually(t, "next frame", func() bool { return h.State().Controls["selected"].Value == 14.0 })
}

func TestTwentyConcurrentCallers(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{OnFrame: func(tn *Turn, _ *image.RGBA) { tn.Set("frame", true, FromConsole) }})
	inside := 0 // only the owner goroutine may touch this; the race detector checks
	var wg sync.WaitGroup
	for caller := 0; caller < 20; caller++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			events, cancel := h.Subscribe()
			defer cancel()
			go func() {
				for range events {
				}
			}()
			for i := 0; i < 40; i++ {
				id := fmt.Sprintf("in.%d.fader", caller+1)
				cmd := Command{Name: id, Priority: Priority(i % 3), Run: func(tn *Turn) error {
					inside++
					if inside != 1 {
						return fmt.Errorf("%d commands inside the owner at once", inside)
					}
					defer func() { inside-- }()
					tn.Set(id, float64(i), FromClient)
					if i%7 == 0 {
						return tn.Select(caller + 1)
					}
					return nil
				}}
				if i%5 == 0 {
					cmd.Key = id
				}
				if err := h.Do(bg, cmd); err != nil && !errors.Is(err, ErrSuperseded) {
					t.Errorf("caller %d command %d: %v", caller, i, err)
					return
				}
				h.State()
			}
		}()
	}
	wg.Wait()
	if got := len(h.State().Controls); got != 21 {
		t.Errorf("%d controls in state, want 21", got)
	}
}

func TestBadPriorityIsRejected(t *testing.T) {
	h, _ := newHub(t, newFakeSess(PageInputs, 6), Options{})
	if err := h.Do(bg, Command{Name: "x", Priority: 7, Run: func(*Turn) error { return nil }}); err == nil {
		t.Error("no error for priority 7")
	}
}

func TestVisitGoesStraightBackAndLeavesTheRestoreAlone(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{RestoreAfter: time.Hour})
	if err := h.Do(bg, selectCmd(28)); err != nil { // leaves a restore to strip 6 pending
		t.Fatal(err)
	}
	var during string
	err := h.Do(bg, Command{Name: "visit", Priority: Write, Run: func(tn *Turn) error {
		before := *h.restore
		if err := tn.Visit("outputs", func() error { during, _ = sess.at(); return nil }); err != nil {
			return err
		}
		if h.restore == nil || *h.restore != before || h.lastSet != (place{PageInputs, 28}) {
			t.Errorf("after the visit: restore %+v, lastSet %+v", h.restore, h.lastSet)
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if page, sel := sess.at(); during != "outputs" || page != PageInputs || sel != 28 {
		t.Errorf("visited %q, now at %s/%d; want outputs, then inputs/28", during, page, sel)
	}
	if st := h.State().Status; st.Page == "outputs" {
		t.Error("the status reported the visited page")
	}
}

func TestAKeptSelectionIsNotPutBack(t *testing.T) {
	sess := newFakeSess(PageInputs, 6)
	h, _ := newHub(t, sess, Options{})
	// A person chooses strip 28: it stays.
	keep := Command{Name: "choose 28", Priority: Write, Run: func(t *Turn) error {
		if err := t.Select(28); err != nil {
			return err
		}
		t.Keep()
		return nil
	}}
	if err := h.Do(bg, keep); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * quiet)
	if _, sel := sess.at(); sel != 28 {
		t.Fatalf("selected %d once the queue went quiet, want 28 kept", sel)
	}
	// A select borrowed after that is returned to the kept strip.
	if err := h.Do(bg, selectCmd(30)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the kept selection to come back", func() bool { _, sel := sess.at(); return sel == 28 })
}
