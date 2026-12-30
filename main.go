package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"time"
)

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, time.Now(), stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "neptune-cli: %v\n", err)
		return 2
	}
	if opts.Version {
		fmt.Fprintf(stdout, "neptune-cli %s\n", version)
		return 0
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	client := &http.Client{Timeout: opts.Timeout}
	report := Report{
		Version: version,
		Source: "NASA/JPL Horizons",
		Mode: opts.Mode,
		TimeScale: timeScale(opts.Mode),
		Start: calendar(opts.Start),
		Stop: calendar(opts.Stop),
		Step: opts.StepAPI,
		Observer: opts.Site,
		Results: make([]TargetResult, 0, len(opts.Targets)),
	}

	// Query targets sequentially and publish only a complete report.
	for _, body := range opts.Targets {
		address, err := requestURL(horizonsEndpoint, opts, body)
		if err != nil {
			fmt.Fprintf(stderr, "neptune-cli: %v\n", err)
			return 1
		}
		if opts.DryRun {
			if _, err := fmt.Fprintln(stdout, address); err != nil {
				fmt.Fprintf(stderr, "neptune-cli: %v\n", err)
				return 1
			}
			continue
		}
		started := time.Now()
		if opts.Verbose {
			fmt.Fprintf(stderr, "Requesting %s (%d) %s ephemeris...\n", body.Name, body.ID, opts.Mode)
		}
		response, err := fetch(ctx, client, address)
		if err != nil {
			if ctx.Err() != nil {
				return 130
			}
			fmt.Fprintf(stderr, "neptune-cli: %s: %v\n", body.Name, err)
			return 1
		}
		result, err := parseResult(response, opts, body)
		if err != nil {
			fmt.Fprintf(stderr, "neptune-cli: %s: %v\nUse --format raw to inspect the Horizons response.\n", body.Name, err)
			return 1
		}
		report.Results = append(report.Results, result)
		if opts.Verbose {
			fmt.Fprintf(stderr, "Received %s in %s\n", body.Name, time.Since(started).Round(time.Millisecond))
		}
	}
	if opts.DryRun {
		return 0
	}
	report.RetrievedAtUTC = time.Now().UTC().Format(time.RFC3339)
	if err := writeReport(stdout, opts, report); err != nil {
		fmt.Fprintf(stderr, "neptune-cli: output: %v\n", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
