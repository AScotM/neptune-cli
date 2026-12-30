package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const maxResponseBytes = 8*1024*1024

type Signature struct {
	Source string `json:"source"`
	Version string `json:"version"`
}

type apiResponse struct {
	Signature Signature `json:"signature"`
	Result string `json:"result"`
	Error json.RawMessage `json:"error"`
}

type Center struct {
	Name string `json:"name"`
	ID int `json:"body_id"`
	Frame string `json:"reference_frame"`
}

func centerFor(opts Options, body Body) Center {
	if opts.Mode == "elements" {
		if body.ID == triton.ID {
			return Center{Name: "Neptune center", ID: 899, Frame: "Neptune body equator (of date)"}
		}
		return Center{Name: "Sun center", ID: 10, Frame: "ICRF ecliptic"}
	}
	if opts.Site != nil {
		return Center{Name: "Earth surface observer", ID: 399, Frame: "ICRF astrometric; airless local horizon"}
	}
	return Center{Name: "Earth geocenter", ID: 399, Frame: "ICRF astrometric"}
}

func requestURL(endpoint string, opts Options, body Body) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	params := u.Query()
	params.Set("format", "json")
	set := func(key, value string) {
		params.Set(key, "'"+value+"'")
	}
	set("COMMAND", strconv.Itoa(body.ID))
	set("OBJ_DATA", "NO")
	set("MAKE_EPHEM", "YES")
	set("START_TIME", calendar(opts.Start))
	set("STOP_TIME", calendar(opts.Stop))
	set("STEP_SIZE", opts.StepAPI)
	set("CSV_FORMAT", "YES")
	set("CAL_TYPE", "GREGORIAN")
	set("REF_SYSTEM", "ICRF")
	set("TIME_DIGITS", "SECONDS")
	set("TIME_TYPE", timeScale(opts.Mode))

	if opts.Mode == "observer" {
		set("EPHEM_TYPE", "OBSERVER")
		set("CAL_FORMAT", "CAL")
		set("ANG_FORMAT", "DEG")
		set("RANGE_UNITS", "AU")
		set("SUPPRESS_RANGE_RATE", "NO")
		set("APPARENT", "AIRLESS")
		set("EXTRA_PREC", "YES")
		set("SKIP_DAYLT", "NO")
		set("ELEV_CUT", "-90")
		quantities := "1,9,10,13,19,20,21,23,24,29"
		if opts.Site == nil {
			set("CENTER", "500@399")
		} else {
			set("CENTER", "coord@399")
			set("COORD_TYPE", "GEODETIC")
			set("SITE_COORD", coordinateString(opts.Site))
			quantities = "1,4,9,10,13,19,20,21,23,24,29"
		}
		set("QUANTITIES", quantities)
	} else {
		set("EPHEM_TYPE", "ELEMENTS")
		set("OUT_UNITS", "AU-D")
		set("ELM_LABELS", "YES")
		set("TP_TYPE", "ABSOLUTE")
		if body.ID == triton.ID {
			set("CENTER", "500@899")
			set("REF_PLANE", "BODY EQUATOR")
		} else {
			set("CENTER", "500@10")
			set("REF_PLANE", "ECLIPTIC")
		}
	}
	// Horizons documentation uses URL-encoded spaces. Literal plus signs
	// are already escaped by url.Values.Encode.
	u.RawQuery = strings.ReplaceAll(params.Encode(), "+", "%20")
	return u.String(), nil
}

func coordinateString(site *Site) string {
	// Horizons expects east longitude, latitude, and elevation in kilometres.
	return strings.Join([]string{
		strconv.FormatFloat(site.Longitude, 'f', -1, 64),
		strconv.FormatFloat(site.Latitude, 'f', -1, 64),
		strconv.FormatFloat(site.ElevationM/1000, 'f', -1, 64),
	}, ",")
}

func fetch(ctx context.Context, client *http.Client, address string) (apiResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return apiResponse{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "neptune-cli/"+version)
	response, err := client.Do(request)
	if err != nil {
		return apiResponse{}, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return apiResponse{}, fmt.Errorf("read Horizons response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return apiResponse{}, errors.New("Horizons response exceeded size limit")
	}
	if response.StatusCode != http.StatusOK {
		return apiResponse{}, fmt.Errorf("Horizons HTTP %d: %s", response.StatusCode, excerpt(string(data)))
	}
	return decodeAPI(data)
}

func decodeAPI(data []byte) (apiResponse, error) {
	var response apiResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return response, fmt.Errorf("invalid Horizons JSON: %w", err)
	}
	if len(response.Error) > 0 && !bytes.Equal(bytes.TrimSpace(response.Error), []byte("null")) {
		var message string
		if err := json.Unmarshal(response.Error, &message); err != nil {
			message = string(response.Error)
		}
		if strings.TrimSpace(message) != "" {
			return response, fmt.Errorf("Horizons error: %s", excerpt(message))
		}
	}
	if strings.TrimSpace(response.Result) == "" {
		return response, errors.New("Horizons returned no ephemeris result")
	}
	return response, nil
}

func excerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 400 {
		return text[:400]+"..."
	}
	return text
}
