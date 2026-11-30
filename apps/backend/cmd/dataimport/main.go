package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

type paths []string

func (p *paths) String() string { return fmt.Sprint([]string(*p)) }
func (p *paths) Set(s string) error {
	if s == "" {
		return errors.New("calendar path is empty")
	}
	*p = append(*p, s)
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, output, diagnostics io.Writer) error {
	if len(args) == 0 {
		return errors.New("choose validate, fetch-images, publish-images, seed, or seed-calendars")
	}
	command := args[0]
	switch command {
	case "validate", "fetch-images", "publish-images", "seed", "seed-calendars":
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	root := flags.String("root", "", "checked-data root directory")
	version := flags.String("version", "", "checked release version")
	review := flags.String("review", "", "directory with price-evidence.json and holiday-hours.json")
	images := flags.String("images", "", "local image staging directory")
	preview := flags.Bool("local-preview", false, "allow missing images in loopback review services")
	var calendarFiles paths
	flags.Var(&calendarFiles, "calendar", "verified holiday JSON path, repeatable")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("unexpected positional arguments")
	}
	if *preview && command != "publish-images" && command != "seed" {
		return errors.New("local-preview applies only to publish-images and seed")
	}
	calendars := make([]dataimport.Calendar, 0, len(calendarFiles))
	for _, file := range calendarFiles {
		c, err := dataimport.LoadCalendar(file)
		if err != nil {
			return err
		}
		calendars = append(calendars, c)
	}
	if command == "seed-calendars" {
		if len(calendars) == 0 {
			return errors.New("provide at least one -calendar")
		}
		get, err := config.Environment()
		if err != nil {
			return err
		}
		database, err := get.PostgreSQL()
		if err != nil {
			return err
		}
		return importer.Publish(ctx, database, calendars, nil, nil)
	}
	if *root == "" || *version == "" || *review == "" {
		return errors.New("provide -root, -version and -review")
	}
	r, err := dataimport.LoadChecked(*root, *version, filepath.Join(*review, "price-evidence.json"), filepath.Join(*review, "holiday-hours.json"))
	if err != nil {
		return err
	}
	if command == "validate" || command == "seed" {
		if err := r.CheckHolidayDates(calendars); err != nil {
			return err
		}
	}
	entries := dataimport.ImageEntries(r.Version, r.Places)
	if command == "validate" {
		_, err := fmt.Fprintf(output, "%s: %d places, %d options, %d holiday overrides, %d image entries\n", r.Version, len(r.Places), len(r.Options), len(r.Holidays.Overrides), len(entries))
		return err
	}
	selected := media.Eligible(entries)
	if len(selected) != len(entries) {
		if _, err := fmt.Fprintf(output, "Skipped %d images without a supported publication license\n", len(entries)-len(selected)); err != nil {
			return err
		}
	}
	entries = selected
	if len(entries) > 0 && *images == "" {
		return errors.New("provide -images")
	}
	if command == "fetch-images" {
		return media.Fetch(ctx, *images, entries)
	}
	get, err := config.Environment()
	if err != nil {
		return err
	}
	var verified []dataimport.StoredImage
	if len(entries) > 0 {
		storage, err := get.R2()
		if err != nil {
			return err
		}
		if *preview {
			if !media.LocalPreview(storage) {
				return errors.New("local-preview requires loopback storage")
			}
			if command == "seed" && !importer.LocalDatabase(get("DATABASE_URL")) {
				return errors.New("local-preview requires loopback PostgreSQL")
			}
			available := entries[:0]
			for _, entry := range entries {
				_, err := os.Stat(filepath.Join(*images, filepath.FromSlash(entry.Key)))
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return err
				}
				available = append(available, entry)
			}
			entries = available
		}
		verified, err = media.Verify(ctx, storage, *images, entries, command == "publish-images")
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(output, "Verified %d images in object storage\n", len(verified)); err != nil {
			return err
		}
	}
	if command == "publish-images" {
		return nil
	}
	database, err := get.PostgreSQL()
	if err != nil {
		return err
	}
	return importer.Publish(ctx, database, calendars, &r, verified)
}
