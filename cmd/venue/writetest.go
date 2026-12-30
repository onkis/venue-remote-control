package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/onkis/venue-remote-control/internal/mixer"
)

// writeTestCmd is spec 30's acceptance run: many mute and fader sets on
// one spare channel of the real console, timed, then put back.
func writeTestCmd() *cobra.Command {
	var channel, count, aux int
	var eq, input, phantom, comp, gate bool
	var only string
	var stripID, also string
	cmd := &cobra.Command{
		Use:   "write-test",
		Short: "Time mute and fader sets on one spare channel of the console, then put it back",
		Long: "Sets the channel's mute and fader many times and checks each on the screen.\n" +
			"The channel's audio is muted, unmuted and moved between -20 and -30 dB while it runs:\n" +
			"use a channel nothing is listening to. The mute and fader are put back at the end\n" +
			"(the fader to within a pixel of the console's small fader, about 0.7 dB).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if channel >= 1 && stripID == "" {
				stripID = mixer.StripID("in", channel)
			}
			if stripID == "" {
				return fmt.Errorf("--channel or --strip is required: the spare strip to test on")
			}
			out := cmd.OutOrStdout()
			live, _, err := liveMixer(cmd)
			if err != nil {
				return err
			}
			defer live.Close()
			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Minute)
			defer cancel()

			muteID, faderID := stripID+".mute", stripID+".fader"
			// A strip is read only once the console shows its page.
			page := mixer.PageOutputs
			if g := strings.SplitN(stripID, ".", 2)[0]; g == "in" || g == "fx" {
				page = mixer.PageInputs
			}
			if err := live.Set(ctx, mixer.PageControl, page); err != nil {
				return err
			}
			var mute0, fader0 mixer.Control
			for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
				st := live.State()
				var ok1, ok2 bool
				mute0, ok1 = st.Controls[muteID]
				fader0, ok2 = st.Controls[faderID]
				if ok1 && ok2 {
					break
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("%s was not read from the console within 20 s (status: %+v)", stripID, st.Status)
				}
			}
			if aux > 0 {
				return sendTest(ctx, cmd, live, channel, aux, count)
			}
			if eq {
				return eqTest(ctx, cmd, live, channel, count)
			}
			if input {
				return inputTest(ctx, cmd, live, channel, phantom, only)
			}
			if comp || gate {
				proc := "comp"
				if gate {
					proc = "gate"
				}
				return dynTest(ctx, cmd, live, channel, proc, only)
			}
			fmt.Fprintf(out, "%s starts with mute %v, fader %v\n", stripID, mute0.Value, fader0.Value)
			// Put the channel back whatever happens, on a fresh context.
			defer func() {
				rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer rcancel()
				e1 := live.Set(rctx, faderID, fader0.Value)
				e2 := live.Set(rctx, muteID, mute0.Value)
				fmt.Fprintf(out, "put back: fader %v (%v), mute %v (%v)\n", fader0.Value, errText(e1), mute0.Value, errText(e2))
			}()

			run := func(what, id string, value func(i int) any) {
				var took []time.Duration
				failed := 0
				for i := 0; i < count; i++ {
					start := time.Now()
					if err := live.Set(ctx, id, value(i)); err != nil {
						failed++
						fmt.Fprintf(out, "  %s set %d (%v) failed: %v\n", what, i+1, value(i), err)
						continue
					}
					took = append(took, time.Since(start))
				}
				if len(took) == 0 {
					fmt.Fprintf(out, "%s: 0/%d reached the requested state\n", what, count)
					return
				}
				sort.Slice(took, func(a, b int) bool { return took[a] < took[b] })
				ms := func(d time.Duration) int64 { return d.Milliseconds() }
				fmt.Fprintf(out, "%s: %d/%d reached the requested state; p50 %d ms, p90 %d ms, max %d ms\n", what, count-failed, count,
					ms(took[len(took)/2]), ms(took[len(took)*9/10]), ms(took[len(took)-1]))
			}
			start := mute0.Value == true
			run("mute", muteID, func(i int) any { return (i%2 == 0) != start }) // every set is a real change
			run("fader", faderID, func(i int) any { return -20.0 - float64(i%11) })
			if also == "" {
				return nil
			}
			// Hop between two faders: the case where dragging the large
			// fader pays for a select on every set.
			alsoID := also + ".fader"
			also0, ok := live.State().Controls[alsoID]
			if !ok {
				return fmt.Errorf("%s was not read from the console; it must be on the same page as %s", also, stripID)
			}
			defer func() {
				rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer rcancel()
				fmt.Fprintf(out, "put back: %s fader %v (%v)\n", also, also0.Value, errText(live.Set(rctx, alsoID, also0.Value)))
			}()
			fmt.Fprintf(out, "%s starts with fader %v\n", also, also0.Value)
			var took []time.Duration
			failed := 0
			for i := 0; i < count; i++ {
				id := faderID
				if i%2 == 1 {
					id = alsoID
				}
				v := -20.0 - float64(i%11)
				start := time.Now()
				if err := live.Set(ctx, id, v); err != nil {
					failed++
					fmt.Fprintf(out, "  hop set %d (%s to %v) failed: %v\n", i+1, id, v, err)
					continue
				}
				took = append(took, time.Since(start))
			}
			if len(took) == 0 {
				fmt.Fprintf(out, "fader hop: 0/%d reached the requested state\n", count)
				return nil
			}
			sort.Slice(took, func(a, b int) bool { return took[a] < took[b] })
			fmt.Fprintf(out, "fader hop (%s and %s in turn): %d/%d reached the requested state; p50 %d ms, p90 %d ms, max %d ms\n", stripID, also, count-failed, count,
				took[len(took)/2].Milliseconds(), took[len(took)*9/10].Milliseconds(), took[len(took)-1].Milliseconds())
			return nil
		},
	}
	cmd.Flags().IntVar(&channel, "channel", 0, "input channel to test on (a spare one)")
	cmd.Flags().StringVar(&stripID, "strip", "", "a strip other than an input channel, such as aux.12 or vca.8")
	cmd.Flags().Bool("hold-faders", true, "keep the mouse button down on the fader between sets; --hold-faders=false to compare")
	cmd.Flags().Bool("mini-faders", true, "drag the strip's small fader in the band; --mini-faders=false selects it and drags its large one")
	cmd.Flags().StringVar(&also, "also", "", "a second spare strip on the same page, such as in.26: after the usual runs, set the two faders in turn")
	cmd.Flags().Bool("type-faders", false, "set faders by typing the value instead of dragging")
	cmd.Flags().IntVar(&count, "count", 50, "sets of each kind")
	cmd.Flags().Duration("field-rest", 0, "with --eq: how long the pointer rests on a number field before the click that opens it")
	cmd.Flags().BoolVar(&input, "input", false, "with --channel: test the channel's input section (gain, delay, switches, bus assign) instead (the channel stays selected)")
	cmd.Flags().StringVar(&only, "only", "", "with --input, --comp or --gate: test only these controls, comma-separated ids after the channel (input.gain,pan,comp.threshold)")
	cmd.Flags().BoolVar(&comp, "comp", false, "with --channel: test the channel's Comp/Lim and its side-chain instead (the channel stays selected)")
	cmd.Flags().BoolVar(&gate, "gate", false, "with --channel: test the channel's Exp/Gate and its side-chain instead (the channel stays selected)")
	cmd.Flags().BoolVar(&phantom, "phantom", false, "with --input: also switch 48V (only on a channel with nothing plugged in)")
	cmd.Flags().BoolVar(&eq, "eq", false, "with --channel: test the channel's EQ and high-pass filter instead of its mute and fader (the channel stays selected)")
	cmd.Flags().IntVar(&aux, "aux", 0, "with --channel: test the channel's send to this aux instead of its mute and fader")
	return cmd
}

func errText(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

// sendTest is spec 32's acceptance run: ON, PRE and level sets of one
// send of a spare channel, timed, then put back.
func sendTest(ctx context.Context, cmd *cobra.Command, live *mixer.Live, channel, aux, count int) error {
	out := cmd.OutOrStdout()
	if channel < 1 {
		return fmt.Errorf("--aux needs --channel")
	}
	onID, preID, levelID := mixer.SendID(channel, aux, "on"), mixer.SendID(channel, aux, "pre"), mixer.SendID(channel, aux, "level")
	if err := live.ReadSends(ctx, channel); err != nil {
		return err
	}
	st := live.State()
	on0, pre0, level0 := st.Controls[onID], st.Controls[preID], st.Controls[levelID]
	fmt.Fprintf(out, "send %d of channel %d starts on %v, pre %v, level %v (approx %v)\n", aux, channel, on0.Value, pre0.Value, level0.Value, level0.Approx)
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer rcancel()
		e1 := live.Set(rctx, levelID, level0.Value)
		e2 := live.Set(rctx, onID, on0.Value)
		e3 := live.Set(rctx, preID, pre0.Value)
		fmt.Fprintf(out, "put back: level %v (%v), on %v (%v), pre %v (%v)\n", level0.Value, errText(e1), on0.Value, errText(e2), pre0.Value, errText(e3))
	}()
	run := func(what, id string, value func(i int) any) {
		var took []time.Duration
		failed := 0
		for i := 0; i < count; i++ {
			start := time.Now()
			if err := live.Set(ctx, id, value(i)); err != nil {
				failed++
				fmt.Fprintf(out, "  %s set %d (%v) failed: %v\n", what, i+1, value(i), err)
				continue
			}
			took = append(took, time.Since(start))
		}
		if len(took) == 0 {
			fmt.Fprintf(out, "%s: 0/%d reached the requested state\n", what, count)
			return
		}
		sort.Slice(took, func(a, b int) bool { return took[a] < took[b] })
		fmt.Fprintf(out, "%s: %d/%d reached the requested state; p50 %d ms, p90 %d ms, max %d ms\n", what, count-failed, count,
			took[len(took)/2].Milliseconds(), took[len(took)*9/10].Milliseconds(), took[len(took)-1].Milliseconds())
	}
	run("level", levelID, func(i int) any { return []float64{-20, -10, -3.6, 0, 6, -30, -60, mixer.FaderOff, 12, -5}[i%10] })
	fmt.Fprintf(out, "level now reads %v\n", live.State().Controls[levelID].Value)
	run("on", onID, func(i int) any { return (i%2 == 0) != (on0.Value == true) })
	run("pre", preID, func(i int) any { return (i%2 == 0) != (pre0.Value == true) })
	return nil
}

// eqTest is spec 46's acceptance run: switch and number sets on the EQ
// and high-pass filter of a spare channel, timed, then put back. The
// channel is left selected.
func eqTest(ctx context.Context, cmd *cobra.Command, live *mixer.Live, channel, count int) error {
	out := cmd.OutOrStdout()
	if channel < 1 {
		return fmt.Errorf("--eq needs --channel")
	}
	if err := live.Set(ctx, mixer.SelectedControl, mixer.StripID("in", channel)); err != nil {
		return err
	}
	gainID, freqID, qID := mixer.EQID(channel, "himid", "gain"), mixer.EQID(channel, "himid", "freq"), mixer.EQID(channel, "himid", "q")
	ids := []string{gainID, freqID, qID, mixer.HPFID(channel, "freq"),
		mixer.EQID(channel, "", "on"), mixer.EQID(channel, "lomid", "on"), mixer.EQID(channel, "hi", "shelf"), mixer.HPFID(channel, "on")}
	start := map[string]any{}
	for deadline := time.Now().Add(20 * time.Second); len(start) < len(ids); time.Sleep(100 * time.Millisecond) {
		st := live.State()
		for _, id := range ids {
			if c, ok := st.Controls[id]; ok {
				start[id] = c.Value
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the EQ of channel %d was not read within 20 s (got %d of %d controls; is ANALOG on?)", channel, len(start), len(ids))
		}
	}
	fmt.Fprintf(out, "channel %d starts with:\n", channel)
	for _, id := range ids {
		fmt.Fprintf(out, "  %s = %v\n", id, start[id])
	}
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer rcancel()
		for _, id := range ids {
			fmt.Fprintf(out, "put back: %s = %v (%v)\n", id, start[id], errText(live.Set(rctx, id, start[id])))
		}
	}()

	// One set of each kind first, reported in full: the first run on a
	// console shows whether its fields take numbers typed this way.
	one := func(id string, v any) bool {
		t0 := time.Now()
		err := live.Set(ctx, id, v)
		fmt.Fprintf(out, "set %s to %v: %s in %d ms; the console shows %v\n", id, v, errText(err), time.Since(t0).Milliseconds(), live.State().Controls[id].Value)
		return err == nil
	}
	ok := one(gainID, 3.0)
	ok = one(freqID, 2000.0) && ok
	ok = one(qID, 1.5) && ok
	ok = one(mixer.HPFID(channel, "freq"), 100.0) && ok
	for _, id := range ids[4:] {
		ok = one(id, start[id] != true) && ok
		ok = one(id, start[id]) && ok
	}
	if !ok {
		return fmt.Errorf("a first set failed; the timed runs were skipped")
	}

	run := func(what, id string, value func(i int) any) {
		var took []time.Duration
		failed := 0
		for i := 0; i < count; i++ {
			t0 := time.Now()
			if err := live.Set(ctx, id, value(i)); err != nil {
				failed++
				fmt.Fprintf(out, "  %s set %d (%v) failed: %v\n", what, i+1, value(i), err)
				continue
			}
			took = append(took, time.Since(t0))
		}
		if len(took) == 0 {
			fmt.Fprintf(out, "%s: 0/%d reached the requested state\n", what, count)
			return
		}
		sort.Slice(took, func(a, b int) bool { return took[a] < took[b] })
		fmt.Fprintf(out, "%s: %d/%d reached the requested state; p50 %d ms, p90 %d ms, max %d ms\n", what, count-failed, count,
			took[len(took)/2].Milliseconds(), took[len(took)*9/10].Milliseconds(), took[len(took)-1].Milliseconds())
	}
	inID := mixer.EQID(channel, "lomid", "on")
	run("band IN", inID, func(i int) any { return (i%2 == 0) != (start[inID] == true) })
	run("gain", gainID, func(i int) any { return float64(i%13) - 6 })
	run("frequency", freqID, func(i int) any { return 500.0 + 350*float64(i%12) })
	run("Q", qID, func(i int) any { return 0.5 + 0.4*float64(i%10) })
	return nil
}

// inputTest is spec 48's first console run: one set of each input
// control of a spare channel, reported in full, then everything put
// back. 48V is left alone unless asked for. The channel stays selected.
func inputTest(ctx context.Context, cmd *cobra.Command, live *mixer.Live, channel int, phantom bool, only string) error {
	out := cmd.OutOrStdout()
	if channel < 1 {
		return fmt.Errorf("--input needs --channel")
	}
	if err := live.Set(ctx, mixer.SelectedControl, mixer.StripID("in", channel)); err != nil {
		return err
	}
	id := func(section, param string) string { return mixer.InputID(channel, section, param) }
	stereoID := id("input", "stereo")
	var stereo bool
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		c, ok := live.State().Controls[id("input", "gain")]
		if s, ok2 := live.State().Controls[stereoID]; ok && ok2 && c.From == mixer.FromConsole {
			stereo = s.Value == true
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the input section of channel %d was not read within 20 s", channel)
		}
	}
	type change struct {
		id string
		to func(start any) any
	}
	flip := func(start any) any { return start != true }
	changes := []change{
		{id("input", "gain"), func(start any) any {
			if stereo {
				return 6.0 // a line input runs -20 to +18 dB
			}
			return 30.0
		}},
		{id("delay", "ms"), func(any) any { return 10.0 }},
		{id("input", "phase"), flip},
		{id("delay", "on"), flip},
		{id("direct", "on"), flip},
		{id("bus", "lr"), flip},
		{id("bus", "cmono"), flip},
		{id("bus", "1"), flip},
		{id("bus", "8"), flip},
		{id("bus", "stereo"), flip},
		{mixer.ID("in", channel, "pan"), func(start any) any {
			if start == -35.0 {
				return 35.0
			}
			return -35.0
		}},
		// On the Patchbay page: each set is a hop there and back (spec 51).
		{id("direct", "level"), func(start any) any {
			if start == -10.0 {
				return -4.5
			}
			return -10.0
		}},
	}
	st := live.State()
	if stereo {
		changes = append(changes, change{id("input", "offset"), func(any) any { return -3.0 }},
			change{id("input", "width"), func(start any) any {
				if start == 50.0 {
					return -50.0
				}
				return 50.0
			}})
	} else if _, ok := st.Controls[id("input", "pad")]; ok {
		changes = append(changes, change{id("input", "pad"), flip})
		if phantom {
			changes = append(changes, change{id("input", "phantom"), flip})
		}
	}
	if only != "" {
		keep := map[string]bool{}
		for _, part := range strings.Split(only, ",") {
			keep[fmt.Sprintf("in.%d.%s", channel, strings.TrimSpace(part))] = true
		}
		var kept []change
		for _, c := range changes {
			if keep[c.id] {
				kept = append(kept, c)
			}
		}
		changes = kept
	}
	for _, c := range changes {
		if c.id == id("direct", "level") {
			// Read only on the Patchbay page: fetch it.
			if err := live.Set(ctx, id("direct", "read"), true); err != nil {
				return fmt.Errorf("reading the direct out level: %w", err)
			}
			st = live.State()
		}
	}
	start := map[string]any{}
	fmt.Fprintf(out, "channel %d (stereo %v) starts with:\n", channel, stereo)
	for _, c := range changes {
		v, ok := st.Controls[c.id]
		if !ok {
			return fmt.Errorf("%s was not read", c.id)
		}
		start[c.id] = v.Value
		fmt.Fprintf(out, "  %s = %v\n", c.id, v.Value)
	}
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer rcancel()
		for i := len(changes) - 1; i >= 0; i-- {
			c := changes[i]
			fmt.Fprintf(out, "put back: %s = %v (%v)\n", c.id, start[c.id], errText(live.Set(rctx, c.id, start[c.id])))
		}
	}()
	failed := 0
	for _, c := range changes {
		v := c.to(start[c.id])
		t0 := time.Now()
		err := live.Set(ctx, c.id, v)
		if err != nil {
			failed++
		}
		fmt.Fprintf(out, "set %s to %v: %s in %d ms; the console shows %v\n", c.id, v, errText(err), time.Since(t0).Milliseconds(), live.State().Controls[c.id].Value)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d sets failed", failed, len(changes))
	}
	return nil
}

// dynTest is specs 49 and 50's console run: one set of each control of
// a spare channel's Comp/Lim or Exp/Gate and its side-chain, reported
// in full, then everything put back. The channel stays selected.
func dynTest(ctx context.Context, cmd *cobra.Command, live *mixer.Live, channel int, proc, only string) error {
	out := cmd.OutOrStdout()
	if channel < 1 {
		return fmt.Errorf("--%s needs --channel", proc)
	}
	if err := live.Set(ctx, mixer.SelectedControl, mixer.StripID("in", channel)); err != nil {
		return err
	}
	id := func(param string) string { return mixer.DynID(channel, proc, param) }
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if c, ok := live.State().Controls[mixer.KeyTabID(channel)]; ok && c.From == mixer.FromConsole {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the side-chain of channel %d was not read within 20 s", channel)
		}
	}
	// Only the side-chain tab in front is read: show this processor's.
	if err := live.Set(ctx, mixer.KeyTabID(channel), proc); err != nil {
		return err
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if _, ok := live.State().Controls[id("key.on")]; ok {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the %s of channel %d was not read within 20 s", proc, channel)
		}
	}
	type change struct {
		id string
		to func(start any) any
	}
	flip := func(start any) any { return start != true }
	// either is a, or b if the control is at a already.
	either := func(a, b float64) func(any) any {
		return func(start any) any {
			if start == a {
				return b
			}
			return a
		}
	}
	changes := []change{
		{id("on"), flip},
		{id("threshold"), either(-20, -10)},
		{id("attack"), either(1.33, 20)},
		{id("release"), either(308, 1500)},
		{id("ratio"), either(4, 12.6)},
	}
	if proc == "comp" {
		changes = append(changes,
			change{id("knee"), either(47, 10)},
			change{id("gain"), either(-3, 3)})
	} else {
		changes = append(changes,
			change{id("hold"), either(250, 40)},
			change{id("range"), either(-40, -10)})
	}
	// The side-chain: its tab is brought to the front, and left there.
	changes = append(changes,
		change{id("key.on"), flip},
		change{id("key.lpf.on"), flip},
		change{id("key.hpf.on"), flip},
		change{id("key.lpf.freq"), either(4970, 8000)},
		change{id("key.hpf.freq"), either(961, 200)})
	if only != "" {
		keep := map[string]bool{}
		for _, part := range strings.Split(only, ",") {
			keep[fmt.Sprintf("in.%d.%s", channel, strings.TrimSpace(part))] = true
		}
		var kept []change
		for _, c := range changes {
			if keep[c.id] {
				kept = append(kept, c)
			}
		}
		changes = kept
	}
	st := live.State()
	start := map[string]any{}
	fmt.Fprintf(out, "channel %d's %s starts with:\n", channel, proc)
	for _, c := range changes {
		v, ok := st.Controls[c.id]
		if !ok {
			return fmt.Errorf("%s was not read", c.id)
		}
		start[c.id] = v.Value
		fmt.Fprintf(out, "  %s = %v\n", c.id, v.Value)
	}
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer rcancel()
		for i := len(changes) - 1; i >= 0; i-- {
			c := changes[i]
			fmt.Fprintf(out, "put back: %s = %v (%v)\n", c.id, start[c.id], errText(live.Set(rctx, c.id, start[c.id])))
		}
	}()
	failed := 0
	for _, c := range changes {
		v := c.to(start[c.id])
		t0 := time.Now()
		err := live.Set(ctx, c.id, v)
		if err != nil {
			failed++
		}
		fmt.Fprintf(out, "set %s to %v: %s in %d ms; the console shows %v\n", c.id, v, errText(err), time.Since(t0).Milliseconds(), live.State().Controls[c.id].Value)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d sets failed", failed, len(changes))
	}
	return nil
}
