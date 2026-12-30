package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 30, 7, 42, 0, 0, time.UTC)

func testOptions(t *testing.T, args ...string) Options {
	t.Helper()
	opts, err := parseOptions(args, testNow, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return opts
}

func TestDefaults(t *testing.T) {
	opts := testOptions(t)
	if opts.Mode != "observer" || opts.Format != "table" || opts.Targets[0] != neptune ||
		!opts.Start.Equal(testNow.Truncate(time.Hour)) || opts.Stop.Sub(opts.Start) != 24*time.Hour ||
		opts.Step != 6*time.Hour {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
}

func TestInvalidOptions(t *testing.T) {
	cases := [][]string{
		{"--target", "mars"},
		{"--mode", "invalid"},
		{"--format", "xml"},
		{"--lat", "54.7"},
		{"--lat", "91", "--lon", "25.3"},
		{"--lat", "NaN", "--lon", "0"},
		{"--mode", "elements", "--lat", "0", "--lon", "0"},
		{"--mode", "elements", "--start", "2026-12-30T12:00:00Z"},
		{"--start", "2026-02-30"},
		{"--start", "2026-12-30", "--stop", "2026-12-29"},
		{"--step", "0h"},
		{"--step", "1m", "--start", "2026-12-30", "--stop", "2027-01-03"},
		{"--timeout", "0s"},
		{"--elevation-m", "100"},
	}
	for _, args := range cases {
		if _, err := parseOptions(args, testNow, io.Discard); err == nil {
			t.Errorf("accepted invalid arguments: %v", args)
		}
	}
}

func TestTimeScales(t *testing.T) {
	opts := testOptions(t, "--start", "2026-12-30T09:00:00+02:00", "--step", "1h")
	if calendar(opts.Start) != "2026-12-30 07:00:00" || timeScale(opts.Mode) != "UT" {
		t.Fatalf("unexpected observer epoch: %s", calendar(opts.Start))
	}
	opts = testOptions(t, "--mode", "elements", "--start", "2026-12-30T09:00:00", "--step", "1d")
	if calendar(opts.Start) != "2026-12-30 09:00:00" || timeScale(opts.Mode) != "TDB" {
		t.Fatalf("unexpected TDB epoch: %s", calendar(opts.Start))
	}
}

func queryFor(t *testing.T, opts Options, body Body) url.Values {
	t.Helper()
	address, err := requestURL(horizonsEndpoint, opts, body)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "ssd.jpl.nasa.gov" || u.Path != "/api/horizons.api" {
		t.Fatalf("unexpected endpoint: %s", address)
	}
	return u.Query()
}

func assertParams(t *testing.T, values url.Values, expected map[string]string) {
	t.Helper()
	for key, value := range expected {
		if got := values.Get(key); got != value {
			t.Errorf("%s = %q; want %q", key, got, value)
		}
	}
}

func TestObserverRequest(t *testing.T) {
	assertParams(t, queryFor(t, testOptions(t), neptune), map[string]string{
		"format": "json", "COMMAND": "'899'", "EPHEM_TYPE": "'OBSERVER'",
		"CENTER": "'500@399'", "TIME_TYPE": "'UT'", "CSV_FORMAT": "'YES'",
		"ANG_FORMAT": "'DEG'", "RANGE_UNITS": "'AU'", "STEP_SIZE": "'6 h'",
		"QUANTITIES": "'1,9,10,13,19,20,21,23,24,29'",
	})
}

func TestTopocentricRequest(t *testing.T) {
	opts := testOptions(t, "--lat", "54.7", "--lon", "25.3", "--elevation-m", "100")
	assertParams(t, queryFor(t, opts, triton), map[string]string{
		"COMMAND": "'801'", "CENTER": "'coord@399'", "COORD_TYPE": "'GEODETIC'",
		"SITE_COORD": "'25.3,54.7,0.1'", "QUANTITIES": "'1,4,9,10,13,19,20,21,23,24,29'",
	})
}

func TestElementRequest(t *testing.T) {
	opts := testOptions(t, "--mode", "elements", "--target", "both")
	if len(opts.Targets) != 2 {
		t.Fatal("expected two targets")
	}
	assertParams(t, queryFor(t, opts, triton), map[string]string{
		"COMMAND": "'801'", "CENTER": "'500@899'", "EPHEM_TYPE": "'ELEMENTS'",
		"TIME_TYPE": "'TDB'", "REF_PLANE": "'BODY EQUATOR'", "OUT_UNITS": "'AU-D'",
	})
	assertParams(t, queryFor(t, opts, neptune), map[string]string{
		"COMMAND": "'899'", "CENTER": "'500@10'", "REF_PLANE": "'ECLIPTIC'",
	})
}

// Synthetic parser fixture, deliberately not an actual ephemeris.
const observerFixture = `Target body name: Neptune (899) {source: TEST}
Center body name: Earth (399) {source: TEST}
Center-site name: BODY CENTER
Date__(UT)__HR:MN:SC, , , R.A._(ICRF), DEC_(ICRF), APmag, S-brt, Illu%, Ang-diam, r, rdot, delta, deldot, 1-way_down_LT, S-O-T, /r, S-T-O, Cnst,
****************************************************************
$$SOE
 2026-Dec-30 00:00:00, , , 123.45, -1.5, 7.8, 8.9, 99.9, 2.3, 30.0, 0.1, 29.5, -0.5, 245.0, 150.0, /T, 1.5, Psc,
 2026-Dec-30 06:00:00, , *, 123.46, -1.6, n.a., n.a., 99.9, 2.3, 30.0, 0.1, 29.6, -0.5, 246.0, 151.0, /T, 1.5, Psc,
$$EOE
`

// Synthetic elements fixture: numbers are for parser verification only.
const elementFixture = `Target body name: Triton (801) {source: TEST}
Center body name: Neptune (899) {source: TEST}
JDTDB, Calendar Date (TDB), EC, QR, IN, OM, W, Tp, N, MA, TA, A, AD, PR,
****************************************************************
$$SOE
 2461404.5, A.D. 2026-Dec-30 00:00:00.0000, 1.0E-5, 2.36E-3, 157.0, 2.0, 3.0, 2461400.0, 61.2, 4.0, 5.0, 2.37D-3, 2.38E-3, 5.88,
$$EOE
`

func TestObserverParser(t *testing.T) {
	result, err := parseResult(apiResponse{Result: observerFixture}, testOptions(t), neptune)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("got %d rows", len(result.Rows))
	}
	point := result.Rows[0]
	if point.Epoch != "2026-12-30T00:00:00" || point.Values["ra_deg"] == nil ||
		*point.Values["ra_deg"] != 123.45 || *point.Values["sun_range_au"] != 30 ||
		*point.Values["observer_range_au"] != 29.5 || *point.Values["light_time_min"] != 245 ||
		*point.Text["elongation_flag"] != "/T" || *point.Text["constellation"] != "Psc" {
		t.Fatalf("unexpected parsed point: %+v", point)
	}
	if result.Rows[1].Values["visual_magnitude"] != nil {
		t.Fatal("missing magnitude was not preserved as null")
	}
}

func TestTopocentricParser(t *testing.T) {
	raw := strings.Replace(observerFixture, "Cnst,", "Cnst, Azi_(a-app), Elev_(a-app),", 1)
	raw = strings.ReplaceAll(raw, "Psc,", "Psc, 125.5, 20.25,")
	opts := testOptions(t, "--lat", "54.7", "--lon", "25.3")
	result, err := parseResult(apiResponse{Result: raw}, opts, neptune)
	if err != nil {
		t.Fatal(err)
	}
	point := result.Rows[0]
	if *point.Values["azimuth_deg"] != 125.5 || *point.Values["elevation_deg"] != 20.25 {
		t.Fatal("incorrect local coordinates")
	}
}

func TestElementParser(t *testing.T) {
	result, err := parseResult(apiResponse{Result: elementFixture},
		testOptions(t, "--mode", "elements"), triton)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 1 || result.Center.ID != 899 {
		t.Fatalf("unexpected result: %+v", result)
	}
	point := result.Rows[0]
	if point.Epoch != "2026-12-30T00:00:00" || *point.Values["semimajor_axis_au"] != 0.00237 ||
		*point.Values["orbital_period_days"] != 5.88 {
		t.Fatalf("unexpected element point: %+v", point)
	}
}

func TestParserErrors(t *testing.T) {
	opts := testOptions(t)
	for _, raw := range []string{
		"No ephemeris",
		strings.Replace(observerFixture, "$$EOE", "", 1),
		strings.Replace(observerFixture, "Neptune (899)", "Triton (801)", 1),
		strings.Replace(observerFixture, "123.45", "invalid", 1),
		strings.Replace(observerFixture, "123.45,", "", 1),
		strings.Replace(observerFixture, "DEC_(ICRF)", "Unknown", 1),
	} {
		if _, err := parseResult(apiResponse{Result: raw}, opts, neptune); err == nil {
			t.Errorf("accepted malformed result: %.80s", raw)
		}
	}
}

func TestAPIErrors(t *testing.T) {
	for _, raw := range []string{`{"error":"invalid command"}`, `{}`, `not JSON`} {
		if _, err := decodeAPI([]byte(raw)); err == nil {
			t.Errorf("accepted error response: %s", raw)
		}
	}
}

func TestFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("User-Agent") != "neptune-cli/"+version {
			t.Error("unexpected request")
		}
		if r.URL.Path == "/error" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]interface{}{
			"result": observerFixture, "signature": Signature{Source: "test", Version: "1"},
		}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	client := &http.Client{Timeout: time.Second}
	response, err := fetch(context.Background(), client, server.URL)
	if err != nil || response.Result != observerFixture || response.Signature.Source != "test" {
		t.Fatalf("fetch failed: %v", err)
	}
	if _, err := fetch(context.Background(), client, server.URL+"/error"); err == nil {
		t.Error("accepted HTTP error")
	}
}

func TestOutput(t *testing.T) {
	opts := testOptions(t, "--format", "json")
	result, err := parseResult(apiResponse{Result: observerFixture}, opts, neptune)
	if err != nil {
		t.Fatal(err)
	}
	report := Report{Mode: "observer", TimeScale: "UT", Results: []TargetResult{result}}
	var out bytes.Buffer
	if err := writeReport(&out, opts, report); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"visual_magnitude": null`) {
		t.Fatal("JSON did not preserve missing data")
	}
	opts.Format = "csv"
	out.Reset()
	if err := writeReport(&out, opts, report); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(&out).ReadAll()
	if err != nil || len(records) != 3 || records[1][0] != "Neptune" || records[1][6] != "UT" {
		t.Fatalf("CSV invalid: %v", err)
	}
	opts.Format = "table"
	out.Reset()
	if err := writeReport(&out, opts, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Neptune (899)") || !strings.Contains(out.String(), "Obs AU") {
		t.Fatal("missing table labels")
	}
}

func TestDryRun(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"--target", "both", "--dry-run"}, &out, &stderr); code != 0 {
		t.Fatalf("status %d: %s", code, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "COMMAND=%27899%27") ||
		!strings.Contains(lines[1], "COMMAND=%27801%27") {
		t.Fatalf("unexpected dry run: %s", fmt.Sprint(lines))
	}
}
