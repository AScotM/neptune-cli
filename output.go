package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
)

type Report struct {
	Version        string         `json:"version"`
	Source         string         `json:"source"`
	Mode           string         `json:"mode"`
	TimeScale      string         `json:"time_scale"`
	Start          string         `json:"start"`
	Stop           string         `json:"stop"`
	Step           string         `json:"step"`
	Observer       *Site          `json:"observer,omitempty"`
	RetrievedAtUTC string         `json:"retrieved_at_utc"`
	Results        []TargetResult `json:"results"`
}

func fieldValue(point Point, field Field, table bool) string {
	unavailable := ""
	if table {
		unavailable = "-"
	}
	if field.Text {
		if value := point.Text[field.Key]; value != nil {
			return *value
		}
		return unavailable
	}
	value := point.Values[field.Key]
	if value == nil {
		return unavailable
	}
	if table {
		return strconv.FormatFloat(*value, 'f', field.Precision, 64)
	}
	return strconv.FormatFloat(*value, 'g', -1, 64)
}

func writeReport(out io.Writer, opts Options, report Report) error {
	switch opts.Format {
	case "json":
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	case "csv":
		return writeCSV(out, opts, report)
	case "raw":
		for i, result := range report.Results {
			if i > 0 {
				if _, err := fmt.Fprintln(out); err != nil {
					return err
				}
			}
			if _, err := io.WriteString(out, result.Raw); err != nil {
				return err
			}
			if !strings.HasSuffix(result.Raw, "\n") {
				if _, err := fmt.Fprintln(out); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return writeTable(out, opts, report)
	}
}

func writeCSV(out io.Writer, opts Options, report Report) error {
	writer := csv.NewWriter(out)
	fields := fieldsFor(opts)
	header := []string{"target", "target_id", "center", "center_id", "reference_frame", "mode", "time_scale", "epoch", "source_epoch", "observer_lat_deg", "observer_lon_east_deg", "observer_elevation_m"}
	for _, field := range fields {
		header = append(header, field.Key)
	}
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, result := range report.Results {
		for _, point := range result.Rows {
			row := []string{result.Target.Name, strconv.Itoa(result.Target.ID), result.Center.Name,
				strconv.Itoa(result.Center.ID), result.Center.Frame, report.Mode, report.TimeScale,
				point.Epoch, point.SourceEpoch, "", "", ""}
			if report.Observer != nil {
				row[9] = strconv.FormatFloat(report.Observer.Latitude, 'g', -1, 64)
				row[10] = strconv.FormatFloat(report.Observer.Longitude, 'g', -1, 64)
				row[11] = strconv.FormatFloat(report.Observer.ElevationM, 'g', -1, 64)
			}
			for _, field := range fields {
				row = append(row, fieldValue(point, field, false))
			}
			if err := writer.Write(row); err != nil {
				return err
			}
		}
	}
	writer.Flush()
	return writer.Error()
}

func writeTable(out io.Writer, opts Options, report Report) error {
	// Gather errors from writes, including the final tabwriter flush.
	writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintf(writer, "neptune-cli %s | %s\nMode: %s | Time scale: %s | Step: %s\nInterval: %s to %s\n", report.Version, report.Source, report.Mode, report.TimeScale, report.Step, report.Start, report.Stop); err != nil {
		return err
	}
	if report.Observer != nil {
		if _, err := fmt.Fprintf(writer, "Observer: %.6f deg lat, %.6f deg east lon, %.1f m ellipsoidal elevation\n", report.Observer.Latitude, report.Observer.Longitude, report.Observer.ElevationM); err != nil {
			return err
		}
	}
	fields := fieldsFor(opts)
	for _, result := range report.Results {
		if _, err := fmt.Fprintf(writer, "\n%s (%d) | %s (%d)\nFrame: %s\n", result.Target.Name, result.Target.ID, result.Center.Name, result.Center.ID, result.Center.Frame); err != nil {
			return err
		}
		header := []string{"Epoch (" + report.TimeScale + ")"}
		for _, field := range fields {
			if field.Core {
				header = append(header, field.Label)
			}
		}
		if _, err := fmt.Fprintln(writer, strings.Join(header, "\t")); err != nil {
			return err
		}
		for _, point := range result.Rows {
			row := []string{point.Epoch}
			for _, field := range fields {
				if field.Core {
					row = append(row, fieldValue(point, field, true))
				}
			}
			if _, err := fmt.Fprintln(writer, strings.Join(row, "\t")); err != nil {
				return err
			}
		}
		if err := writer.Flush(); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(writer, "\n- = unavailable | Full fields: --format json or csv"); err != nil {
		return err
	}
	return writer.Flush()
}
