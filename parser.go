package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Field struct {
	Key string
	Label string
	Precision int
	Text bool
	Required bool
	Core bool
	Topocentric bool
}

var observerFields = []Field{
	{Key: "ra_deg", Label: "RA deg", Precision: 6, Required: true, Core: true},
	{Key: "dec_deg", Label: "Dec deg", Precision: 6, Required: true, Core: true},
	{Key: "azimuth_deg", Label: "Az deg", Precision: 4, Required: true, Core: true, Topocentric: true},
	{Key: "elevation_deg", Label: "El deg", Precision: 4, Required: true, Core: true, Topocentric: true},
	{Key: "visual_magnitude", Label: "V mag", Precision: 2, Core: true},
	{Key: "surface_brightness_mag_arcsec2", Label: "S-brt", Precision: 3},
	{Key: "illumination_percent", Label: "Illum %", Precision: 3},
	{Key: "angular_diameter_arcsec", Label: "Diam arcsec", Precision: 3, Core: true},
	{Key: "sun_range_au", Label: "Sun AU", Precision: 6, Required: true, Core: true},
	{Key: "sun_range_rate_km_s", Label: "Sun rate km/s", Precision: 6},
	{Key: "observer_range_au", Label: "Obs AU", Precision: 6, Required: true, Core: true},
	{Key: "observer_range_rate_km_s", Label: "Obs rate km/s", Precision: 6},
	{Key: "light_time_min", Label: "Light min", Precision: 3, Core: true},
	{Key: "solar_elongation_deg", Label: "Elong deg", Precision: 3, Core: true},
	{Key: "elongation_flag", Label: "Elong flag", Text: true},
	{Key: "sun_target_observer_angle_deg", Label: "S-T-O deg", Precision: 4},
	{Key: "constellation", Label: "Const", Text: true},
}

var elementFields = []Field{
	{Key: "julian_day_tdb", Label: "JD TDB", Precision: 6, Required: true},
	{Key: "eccentricity", Label: "Ecc", Precision: 8, Required: true, Core: true},
	{Key: "periapsis_au", Label: "Peri AU", Precision: 8},
	{Key: "inclination_deg", Label: "Incl deg", Precision: 6, Required: true, Core: true},
	{Key: "ascending_node_deg", Label: "Node deg", Precision: 6, Core: true},
	{Key: "argument_of_periapsis_deg", Label: "Arg peri deg", Precision: 6},
	{Key: "periapsis_jd_tdb", Label: "Peri JD TDB", Precision: 6},
	{Key: "mean_motion_deg_day", Label: "Mean mot deg/d", Precision: 8},
	{Key: "mean_anomaly_deg", Label: "Mean anom deg", Precision: 6},
	{Key: "true_anomaly_deg", Label: "True anom deg", Precision: 6, Core: true},
	{Key: "semimajor_axis_au", Label: "a AU", Precision: 9, Required: true, Core: true},
	{Key: "apoapsis_au", Label: "Apo AU", Precision: 8},
	{Key: "orbital_period_days", Label: "Period d", Precision: 6, Required: true, Core: true},
}

func fieldsFor(opts Options) []Field {
	if opts.Mode == "elements" {
		return elementFields
	}
	out := make([]Field, 0, len(observerFields))
	for _, field := range observerFields {
		if !field.Topocentric || opts.Site != nil {
			out = append(out, field)
		}
	}
	return out
}

type Point struct {
	Epoch string `json:"epoch"`
	SourceEpoch string `json:"source_epoch"`
	Values map[string]*float64 `json:"values"`
	Text map[string]*string `json:"text,omitempty"`
}

type TargetResult struct {
	Target Body `json:"target"`
	Center Center `json:"center"`
	Signature Signature `json:"api_signature"`
	HorizonsTarget string `json:"horizons_target,omitempty"`
	HorizonsCenter string `json:"horizons_center,omitempty"`
	HorizonsSite string `json:"horizons_site,omitempty"`
	Rows []Point `json:"rows"`
	Raw string `json:"-"`
}

var headerReplacer = strings.NewReplacer(" ", "", "\t", "", "_", "", ".", "")

func headerKey(text, mode string) string {
	key := headerReplacer.Replace(strings.ToLower(strings.TrimSpace(text)))
	if mode == "elements" {
		switch key {
		case "jdtdb": return "julian_day_tdb"
		case "calendardate(tdb)", "calendardate": return "epoch"
		case "ec": return "eccentricity"
		case "qr": return "periapsis_au"
		case "in": return "inclination_deg"
		case "om": return "ascending_node_deg"
		case "w": return "argument_of_periapsis_deg"
		case "tp": return "periapsis_jd_tdb"
		case "n": return "mean_motion_deg_day"
		case "ma": return "mean_anomaly_deg"
		case "ta": return "true_anomaly_deg"
		case "a": return "semimajor_axis_au"
		case "ad": return "apoapsis_au"
		case "pr": return "orbital_period_days"
		}
		return ""
	}
	switch key {
	case "ra": return "ra_deg"
	case "dec": return "dec_deg"
	case "apmag", "vmag": return "visual_magnitude"
	case "s-brt": return "surface_brightness_mag_arcsec2"
	case "illu%": return "illumination_percent"
	case "ang-diam": return "angular_diameter_arcsec"
	case "r": return "sun_range_au"
	case "rdot": return "sun_range_rate_km_s"
	case "delta": return "observer_range_au"
	case "deldot": return "observer_range_rate_km_s"
	case "1-waylt", "1-waydownlt": return "light_time_min"
	case "s-o-t": return "solar_elongation_deg"
	case "/r": return "elongation_flag"
	case "s-t-o": return "sun_target_observer_angle_deg"
	case "cnst": return "constellation"
	}
	switch {
	case strings.HasPrefix(key, "date(ut)"):
		return "epoch"
	case strings.HasPrefix(key, "ra(icrf"):
		return "ra_deg"
	case strings.HasPrefix(key, "dec(icrf"):
		return "dec_deg"
	case strings.HasPrefix(key, "azi"):
		return "azimuth_deg"
	case strings.HasPrefix(key, "elev"):
		return "elevation_deg"
	}
	return ""
}

func csvLine(line string) ([]string, error) {
	reader := csv.NewReader(strings.NewReader(line))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	columns, err := reader.Read()
	if err != nil {
		return nil, err
	}
	for i := range columns {
		columns[i] = strings.TrimSpace(columns[i])
	}
	return columns, nil
}

func tableSections(raw string) ([]string, []string, error) {
	lines := strings.Split(raw, "\n")
	start, end := -1, -1
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case "$$SOE":
			if start < 0 {
				start = i
			}
		case "$$EOE":
			if start >= 0 && end < 0 {
				end = i
			}
		}
	}
	if start < 0 || end <= start {
		return nil, nil, fmt.Errorf("Horizons did not return a complete ephemeris table: %s", excerpt(raw))
	}
	return lines[:start], lines[start+1:end], nil
}

func identifyHeader(lines []string, opts Options) (map[string]int, int, error) {
	for i := len(lines)-1; i >= 0; i-- {
		if !strings.Contains(lines[i], ",") {
			continue
		}
		columns, err := csvLine(lines[i])
		if err != nil {
			continue
		}
		// Horizons commonly terminates each CSV record with a comma.
		for len(columns) > 0 && columns[len(columns)-1] == "" {
			columns = columns[:len(columns)-1]
		}
		hasEpoch := false
		for _, column := range columns {
			if headerKey(column, opts.Mode) == "epoch" {
				hasEpoch = true
				break
			}
		}
		if !hasEpoch {
			continue
		}
		indexes := make(map[string]int)
		for index, column := range columns {
			key := headerKey(column, opts.Mode)
			if key == "" {
				continue
			}
			if _, found := indexes[key]; found {
				return nil, 0, fmt.Errorf("duplicate Horizons column %q", column)
			}
			indexes[key] = index
		}
		if _, found := indexes["epoch"]; !found {
			continue
		}
		for _, field := range fieldsFor(opts) {
			if _, found := indexes[field.Key]; !found && field.Required {
				return nil, 0, fmt.Errorf("required Horizons column %q missing", field.Key)
			}
		}
		return indexes, len(columns), nil
	}
	return nil, 0, errors.New("Horizons CSV column header not found")
}

func missing(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "n.a.", "n/a", "na", "--":
		return true
	default:
		return false
	}
}

func parseNumber(text string) (*float64, error) {
	if missing(text) {
		return nil, nil
	}
	value, err := strconv.ParseFloat(strings.NewReplacer("D", "E", "d", "e").Replace(text), 64)
	if err != nil || !finite(value) {
		return nil, fmt.Errorf("invalid numeric cell %q", text)
	}
	return &value, nil
}

var epochPattern = regexp.MustCompile(`^\d{1,4}-(?:[A-Za-z]{3}|[0-9]{2})-[0-9]{1,2} [0-9]{2}:[0-9]{2}(?::[0-9]{2}(?:\.[0-9]+)?)?$`)

func normalizeEpoch(raw string) (string, error) {
	// Preserve the original calendar label and never convert TDB to UTC.
	text := strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(raw), "A.D.")), " ")
	for _, layout := range []string{
		"2006-Jan-02 15:04:05", "2006-Jan-02 15:04",
		"2006-01-02 15:04:05", "2006-01-02 15:04",
	} {
		if t, err := time.Parse(layout, text); err == nil {
			return t.Format("2006-01-02T15:04:05.999999999"), nil
		}
	}
	// A leap-second label or a newer calendar print convention may not fit
	// Go's time parser. Retain the source label if the shape is recognizable.
	if epochPattern.MatchString(text) {
		return text, nil
	}
	return "", fmt.Errorf("invalid ephemeris epoch %q", raw)
}

func parsePoint(line string, indexes map[string]int, width int, opts Options) (Point, error) {
	columns, err := csvLine(line)
	if err != nil {
		return Point{}, err
	}
	for len(columns) > width && columns[len(columns)-1] == "" {
		columns = columns[:len(columns)-1]
	}
	if len(columns) != width {
		return Point{}, fmt.Errorf("CSV has %d fields; expected %d", len(columns), width)
	}
	point := Point{SourceEpoch: columns[indexes["epoch"]], Values: make(map[string]*float64),
		Text: make(map[string]*string)}
	point.Epoch, err = normalizeEpoch(point.SourceEpoch)
	if err != nil {
		return point, err
	}
	for _, field := range fieldsFor(opts) {
		value := ""
		if index, found := indexes[field.Key]; found {
			value = columns[index]
		}
		if field.Text {
			if missing(value) {
				point.Text[field.Key] = nil
			} else {
				text := value
				point.Text[field.Key] = &text
			}
		} else {
			number, err := parseNumber(value)
			if err != nil {
				return point, fmt.Errorf("%s: %w", field.Key, err)
			}
			point.Values[field.Key] = number
		}
	}
	return point, nil
}

var identityPattern = regexp.MustCompile(`\(([0-9]+)\)`)

func headerValue(lines []string, prefix string) string {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), strings.ToLower(prefix)) {
			return strings.TrimSpace(line[len(prefix):])
		}
	}
	return ""
}

func verifyIdentity(value string, expected int) error {
	match := identityPattern.FindStringSubmatch(value)
	if match == nil {
		return nil // Some Horizons versions omit the numeric ID from labels.
	}
	id, err := strconv.Atoi(match[1])
	if err != nil || id != expected {
		return fmt.Errorf("unexpected Horizons body %q; expected ID %d", value, expected)
	}
	return nil
}

func parseResult(response apiResponse, opts Options, body Body) (TargetResult, error) {
	result := TargetResult{Target: body, Center: centerFor(opts, body),
		Signature: response.Signature, Raw: response.Result, Rows: make([]Point, 0)}
	head, rows, err := tableSections(response.Result)
	if err != nil {
		return result, err
	}
	result.HorizonsTarget = headerValue(head, "Target body name:")
	result.HorizonsCenter = headerValue(head, "Center body name:")
	result.HorizonsSite = headerValue(head, "Center-site name:")
	if err := verifyIdentity(result.HorizonsTarget, result.Target.ID); err != nil {
		return result, err
	}
	if err := verifyIdentity(result.HorizonsCenter, result.Center.ID); err != nil {
		return result, err
	}
	if opts.Format == "raw" {
		return result, nil
	}
	indexes, width, err := identifyHeader(head, opts)
	if err != nil {
		return result, err
	}
	for i, line := range rows {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(result.Rows) >= maxRows {
			return result, fmt.Errorf("ephemeris exceeded %d rows", maxRows)
		}
		point, err := parsePoint(line, indexes, width, opts)
		if err != nil {
			return result, fmt.Errorf("ephemeris row %d: %w", i+1, err)
		}
		result.Rows = append(result.Rows, point)
	}
	if len(result.Rows) == 0 {
		return result, errors.New("Horizons returned no data rows")
	}
	return result, nil
}
