package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/onkis/venue-remote-control/internal/mixer"
	"github.com/spf13/cobra"
)

// setCmd changes one control on the console, as a browser would: a
// strip's fader or mute, or a selected channel's panel control (which
// selects the channel and leaves it selected).
func setCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set ID VALUE",
		Short: "Change one control on the console: venue set in.25.comp.attack 200",
		Long: "Changes one control on the console and prints what it shows afterwards.\n" +
			"VALUE is true, false, a number or text. The console moves to the Inputs page\n" +
			"for an input or FX strip and to the Outputs page for any other.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			var value any = args[1]
			switch args[1] {
			case "true":
				value = true
			case "false":
				value = false
			default:
				if v, err := strconv.ParseFloat(args[1], 64); err == nil {
					value = v
				}
			}
			live, _, err := liveMixer(cmd)
			if err != nil {
				return err
			}
			defer live.Close()
			ctx, cancel := context.WithTimeout(cmd.Context(), time.Minute)
			defer cancel()
			page := mixer.PageOutputs
			if g := strings.SplitN(id, ".", 2)[0]; g == "in" || g == "fx" {
				page = mixer.PageInputs
			}
			if err := live.Set(ctx, mixer.PageControl, page); err != nil {
				return err
			}
			// A panel control is read once its channel is selected.
			if strings.Count(id, ".") > 2 {
				parts := strings.SplitN(id, ".", 3)
				if err := live.Set(ctx, mixer.SelectedControl, parts[0]+"."+parts[1]); err != nil {
					return err
				}
			}
			// Wait for the control to be read, but not forever: a field
			// under the mouse pointer is read only once the set moves
			// the pointer away.
			var before mixer.Control
			for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
				if c, ok := live.State().Controls[id]; ok && c.From == mixer.FromConsole {
					before = c
					break
				}
			}
			t0 := time.Now()
			err = live.Set(ctx, id, value)
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %v -> %v: %s in %d ms; the console shows %v\n",
				id, before.Value, value, errText(err), time.Since(t0).Milliseconds(), live.State().Controls[id].Value)
			return err
		},
	}
}
