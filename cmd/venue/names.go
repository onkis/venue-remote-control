package main

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mikeball/venue-remote-control/internal/mixer"
)

// namesCmd holds the commands for strip names.
func namesCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "names", Short: "Read the strip names from the console"}
	cmd.AddCommand(namesCaptureCmd())
	return cmd
}

// namesCaptureCmd sweeps one page and keeps a picture of every name
// box, so letters the name font does not know (read as ?) can be taught
// with learn-name-font.sh.
func namesCaptureCmd() *cobra.Command {
	var page, dir string
	cmd := &cobra.Command{
		Use:   "capture",
		Short: "Sweep a page's strip names and save a picture of each name box",
		Long: "Shows the page on the console, selects each of its strips in turn and saves the\n" +
			"name box of each as DIR/<strip>.png. Nothing that changes the sound is touched,\n" +
			"but the operator sees the page and the selection move.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if page != mixer.PageInputs && page != mixer.PageOutputs {
				return fmt.Errorf("--page must be %s or %s", mixer.PageInputs, mixer.PageOutputs)
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			var mu sync.Mutex
			var order []string
			names := map[string]string{}
			live, _, err := liveMixer(cmd, func(o *mixer.Options) {
				o.OnName = func(id, name string, box *image.RGBA) {
					mu.Lock()
					defer mu.Unlock()
					if _, seen := names[id]; !seen {
						order = append(order, id)
					}
					names[id] = name
					if f, err := os.Create(filepath.Join(dir, id+".png")); err == nil {
						png.Encode(f, box)
						f.Close()
					}
				}
			})
			if err != nil {
				return err
			}
			defer live.Close()
			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Minute)
			defer cancel()
			if err := live.Set(ctx, mixer.PageControl, page); err != nil {
				return err
			}
			start := time.Now()
			err = live.SweepNames(ctx)
			took := time.Since(start)
			mu.Lock()
			for _, id := range order {
				fmt.Fprintf(out, "%-12s %q\n", id, names[id])
			}
			fmt.Fprintf(out, "%d names in %.1f s\n", len(order), took.Seconds())
			mu.Unlock()
			if err != nil {
				return err
			}
			// Let the Hub put the operator's selection back before leaving.
			time.Sleep(3 * time.Second)
			return nil
		},
	}
	cmd.Flags().StringVar(&page, "page", mixer.PageInputs, "page to sweep: inputs or outputs")
	cmd.Flags().StringVar(&dir, "dir", "var/names", "directory for the name box pictures")
	return cmd
}
