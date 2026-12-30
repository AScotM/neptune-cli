package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	version = "1.0.0"
	horizonsEndpoint = "https://ssd.jpl.nasa.gov/api/horizons.api"
	maxRows = 2000
)

type Body struct {
	Name string `json:"name"`
	ID int `json:"id"`
}

var neptune = Body{Name: "Neptune", ID: 899}
var triton = Body{Name: "Triton", ID: 801}

type Site struct {
	Latitude float64 `json:"latitude_deg"`
	Longitude float64 `json:"longitude_east_deg"`
	ElevationM float64 `json:"ellipsoidal_elevation_m"`
}

type Options struct {
	Targets []Body
	Mode string
	Format string
	Start time.Time
	Stop time.Time
	Step time.Duration
	StepAPI string
	Site *Site
	Timeout time.Duration
	Verbose bool
	DryRun bool
	Version bool
}

var stepPattern = regexp.MustCompile(`^([1-9][0-9]{0,5})([mhd])$`)

func parseStep(text string) (time.Duration, string, error) {
	match := stepPattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(text)))
	if match == nil {
		return 0, "", errors.New("step must be a positive integer followed by m, h, or d (e.g. 30m, 6h, 1d)")
	}
	n, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, "", err
	}
	units := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24*time.Hour}
	unit := units[match[2]]
	if time.Duration(n) > (30*24*time.Hour)/unit {
		return 0, "", errors.New("step may not exceed 30 days")
	}
	return time.Duration(n)*unit, match[1]+" "+match[2], nil
}

func parseDate(text, mode string) (time.Time, error) {
	text = strings.TrimSpace(text)
	if mode == "observer" {
		if t, err := time.Parse(time.RFC3339, text); err == nil && t.UTC().Year() >= 1 && t.UTC().Year() <= 9999 {
			if t.Nanosecond() != 0 {
				return time.Time{}, errors.New("timestamps must have whole-second precision")
			}
			return t.UTC(), nil
		}
	}
	text = strings.ReplaceAll(text, " ", "T")
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, text); err == nil && t.Year() >= 1 && t.Nanosecond() == 0 {
			return t, nil
		}
	}
	if mode == "elements" {
		return time.Time{}, fmt.Errorf("invalid TDB date %q; use a date or unzoned ISO calendar time", text)
	}
	return time.Time{}, fmt.Errorf("invalid UT date %q; use an ISO date/time or RFC3339 time", text)
}

func selectedTargets(text string) ([]Body, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "neptune", "899":
		return []Body{neptune}, nil
	case "triton", "801":
		return []Body{triton}, nil
	case "both":
		return []Body{neptune, triton}, nil
	default:
		return nil, errors.New("target must be neptune, triton, or both")
	}
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func parseOptions(args []string, now time.Time, stderr io.Writer) (Options, error) {
	var opts Options
	flags := flag.NewFlagSet("neptune-cli", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var target, mode, start, stop, step string
	var latitude, longitude, elevation float64
	flags.StringVar(&target, "target", "neptune", "neptune, triton, or both")
	flags.StringVar(&mode, "mode", "observer", "observer or elements (osculating orbital elements)")
	flags.StringVar(&opts.Format, "format", "table", "table, json, csv, or raw")
	flags.StringVar(&start, "start", "", "start ISO date/time; default current calendar hour")
	flags.StringVar(&stop, "stop", "", "stop ISO date/time; default start + 24 hours")
	flags.StringVar(&step, "step", "6h", "fixed time step: e.g. 15m, 6h, 1d")
	flags.Float64Var(&latitude, "lat", 0, "observer latitude in degrees (-90 to 90)")
	flags.Float64Var(&longitude, "lon", 0, "observer east longitude in degrees (-180 to 180)")
	flags.Float64Var(&elevation, "elevation-m", 0, "observer elevation above reference ellipsoid in metres")
	flags.DurationVar(&opts.Timeout, "timeout", 30*time.Second, "HTTP timeout per target (e.g. 30s)")
	flags.BoolVar(&opts.Verbose, "verbose", false, "show diagnostic messages on stderr")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "print request URL(s) without contacting Horizons")
	flags.BoolVar(&opts.Version, "version", false, "print version")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if opts.Version {
		return opts, nil
	}
	if flags.NArg() != 0 {
		return opts, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	var err error
	opts.Targets, err = selectedTargets(target)
	if err != nil {
		return opts, err
	}
	opts.Mode = strings.ToLower(mode)
	if opts.Mode == "orbit" {
		opts.Mode = "elements"
	}
	if opts.Mode != "observer" && opts.Mode != "elements" {
		return opts, errors.New("mode must be observer or elements")
	}
	opts.Format = strings.ToLower(opts.Format)
	switch opts.Format {
	case "table", "json", "csv", "raw":
	default:
		return opts, errors.New("format must be table, json, csv, or raw")
	}
	if opts.Timeout < time.Second || opts.Timeout > 2*time.Minute {
		return opts, errors.New("timeout must be between 1s and 2m")
	}
	opts.Step, opts.StepAPI, err = parseStep(step)
	if err != nil {
		return opts, err
	}
	if start == "" {
		opts.Start = now.UTC().Truncate(time.Hour)
		if opts.Mode == "elements" {
			// A TDB calendar date is not a UTC instant. The UTC date is
			// used only as a convenient default calendar label.
			opts.Start = now.UTC().Truncate(24*time.Hour)
		}
	} else {
		opts.Start, err = parseDate(start, opts.Mode)
		if err != nil {
			return opts, err
		}
	}
	if stop == "" {
		opts.Stop = opts.Start.Add(24*time.Hour)
	} else {
		opts.Stop, err = parseDate(stop, opts.Mode)
		if err != nil {
			return opts, err
		}
	}
	span := opts.Stop.Sub(opts.Start)
	if span <= 0 || span > 366*24*time.Hour {
		return opts, errors.New("stop must be after start, with a range of at most 366 days")
	}
	if opts.Step > span {
		return opts, errors.New("step may not exceed the requested interval")
	}
	if span/opts.Step + 1 > maxRows {
		return opts, fmt.Errorf("request exceeds %d rows per target; use a larger step", maxRows)
	}
	supplied := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { supplied[f.Name] = true })
	if supplied["lat"] != supplied["lon"] {
		return opts, errors.New("--lat and --lon must be supplied together")
	}
	if supplied["elevation-m"] && !supplied["lat"] {
		return opts, errors.New("--elevation-m requires --lat and --lon")
	}
	if supplied["lat"] {
		if opts.Mode != "observer" {
			return opts, errors.New("observer coordinates apply only to observer mode")
		}
		if !finite(latitude) || !finite(longitude) || !finite(elevation) ||
			latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 ||
			elevation < -1000 || elevation > 100000 {
			return opts, errors.New("invalid observer coordinates or elevation")
		}
		opts.Site = &Site{Latitude: latitude, Longitude: longitude, ElevationM: elevation}
	}
	return opts, nil
}

func timeScale(mode string) string {
	if mode == "elements" {
		return "TDB"
	}
	return "UT"
}

func calendar(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}
