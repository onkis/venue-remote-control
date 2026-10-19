// Command venue remote-controls an Avid VENUE console over ECx (VNC).
package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/mikeball/venue-remote-control/assets"
	"github.com/mikeball/venue-remote-control/internal/config"
	"github.com/mikeball/venue-remote-control/internal/screen"
	"github.com/mikeball/venue-remote-control/internal/vnc"
)

func main() {
	root := &cobra.Command{
		Use:           "venue",
		Short:         "Remote-control an Avid VENUE console over ECx",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().String("env-file", ".env", "file with VENUE_* settings")

	screenCmd := &cobra.Command{Use: "screen", Short: "Look at the console screen"}
	screenCmd.AddCommand(grabCmd(), cropCmd())
	root.AddCommand(screenCmd)

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "venue:", err)
		os.Exit(1)
	}
}

func grabCmd() *cobra.Command {
	var out string
	var skipCheck bool
	cmd := &cobra.Command{
		Use:   "grab",
		Short: "Save a screenshot of the console (read-only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			envFile, _ := cmd.Flags().GetString("env-file")
			cfg, err := config.Load(envFile)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 20*time.Second)
			defer cancel()
			c, err := vnc.Dial(ctx, cfg.Addr, cfg.Password)
			if err != nil {
				return fmt.Errorf("connect to %s: %w", cfg.Addr, err)
			}
			defer c.Close()

			if !skipCheck {
				profile, err := assets.Profile(cfg.Version)
				if err != nil {
					return err
				}
				if _, err := screen.Open(c, profile); err != nil {
					return err
				}
			}
			img, err := c.Capture(image.Rectangle{Max: c.Size()})
			if err != nil {
				return err
			}
			if err := savePNG(out, img); err != nil {
				return err
			}
			fmt.Println("saved", out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "out", "o", "screen.png", "PNG file to write")
	cmd.Flags().BoolVar(&skipCheck, "skip-profile-check", false, "do not check the VENUE version (for capturing reference screens of a new version)")
	return cmd
}

func cropCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "crop IN.png X0 Y0 X1 Y1 OUT.png",
		Short: "Cut a template out of a screenshot",
		Args:  cobra.ExactArgs(6),
		RunE: func(cmd *cobra.Command, args []string) error {
			var n [4]int
			for i := range n {
				v, err := strconv.Atoi(args[i+1])
				if err != nil {
					return fmt.Errorf("coordinate %q: %w", args[i+1], err)
				}
				n[i] = v
			}
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			src, err := png.Decode(f)
			if err != nil {
				return err
			}
			r := image.Rect(n[0], n[1], n[2], n[3])
			if !r.In(src.Bounds()) {
				return fmt.Errorf("%v is outside the %v screenshot", r, src.Bounds())
			}
			out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			draw.Draw(out, out.Bounds(), src, r.Min, draw.Src)
			return savePNG(args[5], out)
		},
	}
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
