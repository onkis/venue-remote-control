// Command venue remote-controls an Avid VENUE console over ECx (VNC).
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/onkis/venue-remote-control/assets"
	"github.com/onkis/venue-remote-control/internal/config"
	"github.com/onkis/venue-remote-control/internal/console"
	"github.com/onkis/venue-remote-control/internal/screen"
	"github.com/onkis/venue-remote-control/internal/text"
	"github.com/onkis/venue-remote-control/internal/vnc"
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

	showCmd := &cobra.Command{Use: "show", Short: "Find and select show files on Filing > Load"}
	showCmd.AddCommand(showListCmd(), showLatestCmd(), showSelectCmd(), showLoadCmd())
	root.AddCommand(showCmd)

	fontCmd := &cobra.Command{Use: "font", Short: "Teach and test the list-text reader"}
	fontCmd.AddCommand(fontLearnCmd(), fontReadCmd())
	root.AddCommand(fontCmd)

	root.AddCommand(serveCmd())
	root.AddCommand(writeTestCmd())
	root.AddCommand(setCmd())
	root.AddCommand(snapshotTestCmd())
	root.AddCommand(namesCmd())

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
			c, err := dialConsole(ctx, cfg)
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

// dialConsole connects to the console, leaving through the interface in
// VENUE_VNC_BIND when it is set.
func dialConsole(ctx context.Context, cfg config.Config) (*vnc.Client, error) {
	d, err := vnc.BindDialer(cfg.Bind)
	if err != nil {
		return nil, err
	}
	return vnc.DialWith(ctx, d, cfg.Addr, cfg.Password)
}

// connect opens the console from the settings in --env-file, checks its
// profile, and logs actions to var/actions.jsonl (screenshots of
// failures in var/shots). The returned function closes everything.
func connect(cmd *cobra.Command) (*console.Console, func(), error) {
	envFile, _ := cmd.Flags().GetString("env-file")
	cfg, err := config.Load(envFile)
	if err != nil {
		return nil, nil, err
	}
	profile, err := assets.Profile(cfg.Version)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 20*time.Second)
	defer cancel()
	c, err := dialConsole(ctx, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to %s: %w", cfg.Addr, err)
	}
	sc, err := screen.Open(c, profile)
	if err != nil {
		c.Close()
		return nil, nil, err
	}
	if err := os.MkdirAll("var/shots", 0o755); err != nil {
		c.Close()
		return nil, nil, err
	}
	logFile, err := os.OpenFile("var/actions.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		c.Close()
		return nil, nil, err
	}
	sc.Log = screen.NewActionLog(logFile, "var/shots")
	con, err := console.New(sc, cfg.Version)
	if err != nil {
		logFile.Close()
		c.Close()
		return nil, nil, err
	}
	return con, func() { logFile.Close(); c.Close() }, nil
}

func showListCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Print the show folders and the shows in a folder (selects only; loads nothing)",
		RunE: func(cmd *cobra.Command, args []string) error {
			con, done, err := connect(cmd)
			if err != nil {
				return err
			}
			defer done()
			if err := con.OpenFilingLoad(cmd.Context()); err != nil {
				return err
			}
			if folder != "" {
				if err := con.SelectFolder(cmd.Context(), folder); err != nil {
					return err
				}
			}
			folders, err := con.Folders()
			if err != nil {
				return err
			}
			shows, err := con.Shows()
			if err != nil {
				return err
			}
			fmt.Println("Folders:")
			for _, f := range folders {
				fmt.Println("  " + f)
			}
			fmt.Println("Shows:")
			for _, s := range shows {
				fmt.Println("  " + s)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "select this folder first")
	return cmd
}

func showLatestCmd() *cobra.Command {
	var folder, prefix string
	cmd := &cobra.Command{
		Use:   "latest",
		Short: "Print the newest dated show, e.g. \"Baseline 10.18.26\" (selects only; loads nothing)",
		RunE: func(cmd *cobra.Command, args []string) error {
			con, done, err := connect(cmd)
			if err != nil {
				return err
			}
			defer done()
			name, err := latestShow(cmd, con, folder, prefix)
			if err != nil {
				return err
			}
			fmt.Println(name)
			return nil
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "Baseline", "show folder")
	cmd.Flags().StringVar(&prefix, "prefix", "Baseline", "show name before the date")
	return cmd
}

func latestShow(cmd *cobra.Command, con *console.Console, folder, prefix string) (string, error) {
	if err := con.OpenFilingLoad(cmd.Context()); err != nil {
		return "", err
	}
	if err := con.SelectFolder(cmd.Context(), folder); err != nil {
		return "", err
	}
	shows, err := con.Shows()
	if err != nil {
		return "", err
	}
	return console.LatestDated(shows, prefix)
}

func showSelectCmd() *cobra.Command {
	var latest bool
	var prefix string
	cmd := &cobra.Command{
		Use:   "select FOLDER [SHOW]",
		Short: "Select a show on Filing > Load, ready to load (does not press LOAD)",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if latest == (len(args) == 2) {
				return errors.New("give either SHOW or --latest")
			}
			con, done, err := connect(cmd)
			if err != nil {
				return err
			}
			defer done()
			show := ""
			if latest {
				if show, err = latestShow(cmd, con, args[0], prefix); err != nil {
					return err
				}
			} else {
				show = args[1]
				if err := con.OpenFilingLoad(cmd.Context()); err != nil {
					return err
				}
				if err := con.SelectFolder(cmd.Context(), args[0]); err != nil {
					return err
				}
			}
			if err := con.SelectShow(cmd.Context(), show); err != nil {
				return err
			}
			fmt.Printf("selected %s / %s (not loaded)\n", args[0], show)
			return nil
		},
	}
	cmd.Flags().BoolVar(&latest, "latest", false, "select the newest dated show")
	cmd.Flags().StringVar(&prefix, "prefix", "Baseline", "show name before the date, with --latest")
	return cmd
}

func showLoadCmd() *cobra.Command {
	var latest bool
	var prefix string
	cmd := &cobra.Command{
		Use:   "load FOLDER [SHOW]",
		Short: "Load a show file (replaces the console's current show)",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if latest == (len(args) == 2) {
				return errors.New("give either SHOW or --latest")
			}
			con, done, err := connect(cmd)
			if err != nil {
				return err
			}
			defer done()
			show := ""
			if latest {
				if show, err = latestShow(cmd, con, args[0], prefix); err != nil {
					return err
				}
			} else {
				show = args[1]
			}
			start := time.Now()
			if err := con.LoadShow(cmd.Context(), args[0], show); err != nil {
				return err
			}
			fmt.Printf("loaded %s / %s in %v\n", args[0], show, time.Since(start).Round(100*time.Millisecond))
			return nil
		},
	}
	cmd.Flags().BoolVar(&latest, "latest", false, "load the newest dated show")
	cmd.Flags().StringVar(&prefix, "prefix", "Baseline", "show name before the date, with --latest")
	return cmd
}

func fontLearnCmd() *cobra.Command {
	var fontPath string
	cmd := &cobra.Command{
		Use:   "learn IN.png X0 Y0 X1 Y1 LABEL",
		Short: "Add the glyphs of one list row with known text (bracket touching letters: O[rt]iz)",
		Args:  cobra.ExactArgs(6),
		RunE: func(cmd *cobra.Command, args []string) error {
			img, r, err := imageAndRect(args[0], args[1:5])
			if err != nil {
				return err
			}
			f := &text.Font{}
			if data, err := os.Open(fontPath); err == nil {
				f, err = text.LoadFont(data)
				data.Close()
				if err != nil {
					return err
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			before := len(f.Glyphs)
			if err := f.Learn(img, r, args[5]); err != nil {
				return err
			}
			out, err := os.Create(fontPath)
			if err != nil {
				return err
			}
			if err := f.Save(out); err != nil {
				out.Close()
				return err
			}
			fmt.Printf("%q: %d new glyphs, %d total\n", args[5], len(f.Glyphs)-before, len(f.Glyphs))
			return out.Close()
		},
	}
	cmd.Flags().StringVar(&fontPath, "font", "font-list.json", "font file to update")
	return cmd
}

func fontReadCmd() *cobra.Command {
	var fontPath string
	var rowHeight int
	cmd := &cobra.Command{
		Use:   "read IN.png X0 Y0 X1 Y1",
		Short: "Print the rows of a list area",
		Args:  cobra.ExactArgs(5),
		RunE: func(cmd *cobra.Command, args []string) error {
			img, r, err := imageAndRect(args[0], args[1:5])
			if err != nil {
				return err
			}
			data, err := os.Open(fontPath)
			if err != nil {
				return err
			}
			defer data.Close()
			f, err := text.LoadFont(data)
			if err != nil {
				return err
			}
			for _, row := range f.ReadRows(img, r, rowHeight) {
				fmt.Println(row)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&fontPath, "font", "font-list.json", "font file to use")
	cmd.Flags().IntVar(&rowHeight, "row", 20, "row height in pixels")
	return cmd
}

// imageAndRect loads a PNG and parses four coordinates.
func imageAndRect(path string, coords []string) (*image.RGBA, image.Rectangle, error) {
	var n [4]int
	for i := range n {
		v, err := strconv.Atoi(coords[i])
		if err != nil {
			return nil, image.Rectangle{}, fmt.Errorf("coordinate %q: %w", coords[i], err)
		}
		n[i] = v
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img, image.Rect(n[0], n[1], n[2], n[3]), nil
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
