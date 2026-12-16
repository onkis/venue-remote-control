package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/config"
	"github.com/onkis/venue-remote-control/internal/vnc"
)

// Where the Snapshots page's controls are on the 3.1.1.286 screen
// (testdata/screens/3.1.1.286/snapshots.png). The mixer takes the same
// points from the layout manifest; this test keeps its own so it can
// time both methods on a console the manifest does not cover yet.
var (
	snapPrevButton = image.Pt(63, 128)  // (–): recall previous
	snapNextButton = image.Pt(114, 128) // (+): recall next
	// The status bar's two snapshot rows, on every page: the targeted
	// snapshot above the last recalled one.
	snapTargetRow   = image.Rect(603, 726, 860, 744)
	snapRecalledRow = image.Rect(512, 745, 860, 766)
)

// snapshotTestCmd is spec 39's measurement: two ways to recall the next
// snapshot from the Inputs page, timed on the console.
func snapshotTestCmd() *cobra.Command {
	var runs int
	var probe bool
	var hold, wait time.Duration
	var shots string
	cmd := &cobra.Command{
		Use:   "snapshot-test",
		Short: "Time two ways of recalling the next snapshot from the Inputs page",
		Long: "Each run starts on the Inputs page, shows the Snapshots page, recalls the next\n" +
			"snapshot, recalls the previous one to get back, and returns to Inputs.\n" +
			"Method A clicks the (+) and (–) buttons. Method B presses Down or Up, then Ctrl+R.\n\n" +
			"A recall replaces the live mix with the stored one: changes made since the last\n" +
			"store are lost. Run it with someone at the console, outside a service.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			envFile, _ := cmd.Flags().GetString("env-file")
			cfg, err := config.Load(envFile)
			if err != nil {
				return err
			}
			layout, err := assets.Layout(cfg.Version)
			if err != nil {
				return err
			}
			profile, err := assets.Profile(cfg.Version)
			if err != nil {
				return err
			}
			tab, ok := layout.TabPoint("snapshots")
			if !ok {
				return fmt.Errorf("the layout for VENUE %s has no Snapshots tab", cfg.Version)
			}
			if err := os.MkdirAll(shots, 0o755); err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 20*time.Second)
			c, err := dialConsole(ctx, cfg)
			cancel()
			if err != nil {
				return fmt.Errorf("connect to %s: %w", cfg.Addr, err)
			}
			defer c.Close()
			full := image.Rectangle{Max: c.Size()}
			if _, err := c.Poll(full, 2*time.Second); err != nil {
				return err
			}
			if err := profile.Check(c.Mirror(full)); err != nil {
				return err
			}

			page := func() string { return layout.Page(c.Mirror(full)) }
			// until polls the screen until done or the wait runs out, and
			// reports how long it took.
			until := func(done func() bool) (time.Duration, bool, error) {
				start := time.Now()
				for {
					if done() {
						return time.Since(start), true, nil
					}
					if time.Since(start) > wait {
						return time.Since(start), false, nil
					}
					if _, err := c.Poll(full, 50*time.Millisecond); err != nil {
						return 0, false, err
					}
					if err := cmd.Context().Err(); err != nil {
						return 0, false, err
					}
				}
			}
			row := func(r image.Rectangle) []byte { return c.Mirror(r).Pix }
			toInputs := func() error {
				if page() == "inputs" {
					return nil
				}
				if err := c.Key(vnc.KeyF1); err != nil {
					return err
				}
				_, ok, err := until(func() bool { return page() == "inputs" })
				if err == nil && !ok {
					err = fmt.Errorf("F1 did not show the Inputs page (it shows %q)", page())
				}
				return err
			}
			save := func(name string) {
				p := filepath.Join(shots, name+".png")
				if err := savePNG(p, c.Mirror(full)); err != nil {
					fmt.Fprintln(out, "  could not save", p+":", err)
				}
			}
			defer func() {
				if err := toInputs(); err != nil {
					fmt.Fprintln(out, "could not return to the Inputs page:", err)
				}
			}()

			fmt.Fprintf(out, "starts on the %q page\n", page())
			save("start")

			// How to show the Snapshots page: its tab, and a key if one is found.
			type opener struct {
				name string
				open func() error
			}
			openers := []opener{{"tab click", func() error { return c.ClickWith(tab, vnc.HoldSlow) }}}
			if probe {
				if err := toInputs(); err != nil {
					return err
				}
				for i, k := range []vnc.Key{vnc.KeyF3, vnc.KeyF4, vnc.KeyF5, vnc.KeyF6, vnc.KeyF7} {
					name := fmt.Sprintf("F%d", i+3)
					before := page()
					if err := c.Key(k); err != nil {
						return err
					}
					took, changed, err := until(func() bool { p := page(); return p != before && p != "" })
					if err != nil {
						return err
					}
					if !changed {
						fmt.Fprintf(out, "%s: the page stayed %q\n", name, page())
						continue
					}
					fmt.Fprintf(out, "%s: shows the %q page after %d ms\n", name, page(), took.Milliseconds())
					if page() == "snapshots" {
						k := k
						openers = append(openers, opener{name + " key", func() error { return c.Key(k) }})
					}
				}
			}

			type method struct {
				name       string
				next, prev func() error
			}
			ctrlR := func(arrow vnc.Key) func() error {
				return func() error {
					if err := c.Key(arrow); err != nil {
						return err
					}
					if err := c.KeyDown(vnc.KeyCtrl); err != nil {
						return err
					}
					err := c.Type("r")
					if uerr := c.KeyUp(vnc.KeyCtrl); err == nil {
						err = uerr
					}
					return err
				}
			}
			methods := []method{
				{"A: click (+) / (–)", func() error { return c.ClickWith(snapNextButton, hold) }, func() error { return c.ClickWith(snapPrevButton, hold) }},
				{"B: arrow, Ctrl+R", ctrlR(vnc.KeyDown), ctrlR(vnc.KeyUp)},
			}

			// recall does one recall and waits for the status bar's
			// last-recalled row to change and then hold still.
			recall := func(do func() error) (time.Duration, bool, error) {
				before := row(snapRecalledRow)
				if err := do(); err != nil {
					return 0, false, err
				}
				took, ok, err := until(func() bool { return !bytes.Equal(row(snapRecalledRow), before) })
				if err != nil || !ok {
					return took, ok, err
				}
				// Let the row finish drawing before the next step reads it.
				for still := 0; still < 2; {
					last := row(snapRecalledRow)
					if _, err := c.Poll(full, 50*time.Millisecond); err != nil {
						return 0, false, err
					}
					if bytes.Equal(row(snapRecalledRow), last) {
						still++
					} else {
						still = 0
					}
				}
				return took, true, nil
			}

			stat := func(d []time.Duration) string {
				if len(d) == 0 {
					return "none"
				}
				s := append([]time.Duration(nil), d...)
				sort.Slice(s, func(a, b int) bool { return s[a] < s[b] })
				return fmt.Sprintf("p50 %d ms, max %d ms", s[len(s)/2].Milliseconds(), s[len(s)-1].Milliseconds())
			}

			for _, o := range openers {
				for mi, m := range methods {
					fmt.Fprintf(out, "\n%s, page by %s\n", m.name, o.name)
					var pages, recalls, totals, backs []time.Duration
					for i := 0; i < runs; i++ {
						if err := toInputs(); err != nil {
							return err
						}
						tag := fmt.Sprintf("%c-%s-%d", 'a'+mi, o.name[:2], i+1)
						if err := o.open(); err != nil {
							return err
						}
						pageTook, ok, err := until(func() bool { return page() == "snapshots" })
						if err != nil {
							return err
						}
						if !ok {
							fmt.Fprintf(out, "  run %d: the Snapshots page did not show (page %q)\n", i+1, page())
							save(tag + "-nopage")
							continue
						}
						if i == 0 {
							save(tag + "-page")
						}
						target := row(snapTargetRow)
						nextTook, ok, err := recall(m.next)
						if err != nil {
							return err
						}
						if !ok {
							moved := !bytes.Equal(row(snapTargetRow), target)
							fmt.Fprintf(out, "  run %d: page %d ms; no recall seen within %v (target row changed: %v)\n", i+1, pageTook.Milliseconds(), wait, moved)
							save(tag + "-norecall")
							if moved {
								return fmt.Errorf("the targeted snapshot moved but nothing was recalled; stopping so the target is not moved further. Check the console's targeted snapshot")
							}
							continue
						}
						save(tag + "-next")
						prevTook, ok, err := recall(m.prev)
						if err != nil {
							return err
						}
						if !ok {
							save(tag + "-noprev")
							return fmt.Errorf("run %d: the next snapshot was recalled but recalling the previous one was not seen; the console is one snapshot ahead of where it started", i+1)
						}
						save(tag + "-prev")
						pages, recalls, backs = append(pages, pageTook), append(recalls, nextTook), append(backs, prevTook)
						totals = append(totals, pageTook+nextTook)
						fmt.Fprintf(out, "  run %d: page %d ms, recall next %d ms, total %d ms; recall previous %d ms\n", i+1,
							pageTook.Milliseconds(), nextTook.Milliseconds(), (pageTook + nextTook).Milliseconds(), prevTook.Milliseconds())
					}
					fmt.Fprintf(out, "  %d/%d runs. page: %s. recall next: %s. total: %s. recall previous (page already shown): %s\n",
						len(totals), runs, stat(pages), stat(recalls), stat(totals), stat(backs))
				}
			}
			fmt.Fprintln(out, "\nscreenshots are in", shots)
			return nil
		},
	}
	cmd.Flags().IntVar(&runs, "runs", 5, "runs of each method")
	cmd.Flags().BoolVar(&probe, "probe-keys", false, "first press F3 to F7 once each to see which page each shows, and time any that shows Snapshots")
	cmd.Flags().DurationVar(&hold, "hold", 20*time.Millisecond, "how long the (+) and (–) clicks hold the button")
	cmd.Flags().DurationVar(&wait, "wait", 3*time.Second, "how long to wait for a page or a recall to show")
	cmd.Flags().StringVar(&shots, "shots", "var/snapshot-test", "folder for screenshots (the status bar font is learned from them)")
	return cmd
}
