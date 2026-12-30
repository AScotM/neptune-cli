# neptune-cli

A small command-line tool for retrieving real Neptune and Triton ephemerides
and osculating orbital elements from NASA JPL Horizons.

- Go standard library only; no API key or third-party dependencies.
- Linux-friendly terminal output, JSON, CSV, and raw Horizons response.
- GPL-3.0-or-later.

## Build

Go 1.20 or newer. On Fedora:

```sh
sudo dnf install golang make
go build -o neptune-cli .
go test ./...
```

Alternatively run `make`, `make test`, or `make vet`.

## Examples

```sh
# Neptune from Earth's center, for the next 24 hours
./neptune-cli

# Both targets, one hour apart
./neptune-cli --target both --step 1h

# Explicit dates, machine-readable output
./neptune-cli --start 2026-12-30 --stop 2027-01-06 --step 1d --format json

# Explicit example observing site (east longitude, latitude, ellipsoidal height)
./neptune-cli --lat 54.7 --lon 25.3 --elevation-m 100 --step 1h --format csv

# Neptune's heliocentric orbital elements
./neptune-cli --mode elements --step 1d

# Triton's orbital elements relative to Neptune
./neptune-cli --target triton --mode elements --start 2026-12-30 --stop 2027-01-06 --step 1d

# See the exact request without making a network connection
./neptune-cli --dry-run

# Inspect the original ephemeris result
./neptune-cli --format raw

./neptune-cli --help
./neptune-cli --version
```

## Options

| Option | Default | Description |
|---|---|---|
| `--target` | neptune | neptune (899), triton (801), or both |
| `--mode` | observer | observer or elements (orbit is an alias) |
| `--start` | current UTC hour | ISO calendar date/time; for elements, today's calendar date at midnight TDB |
| `--stop` | start + 24 hours | End of requested interval |
| `--step` | 6h | Fixed positive integer minutes, hours, or days |
| `--format` | table | table, json, csv, raw |
| `--lat`, `--lon` | Earth geocenter | Latitude and east longitude in degrees, supplied together |
| `--elevation-m` | 0 | Height above reference ellipsoid in metres |
| `--timeout` | 30s | HTTP timeout per target (1s to 2m) |
| `--verbose` | false | Request diagnostics on stderr |
| `--dry-run` | false | Request URL(s), no network call |
| `--version` | false | Version |
| `--help` | false | Usage |

The tool accepts date-only values or ISO calendar times. Observer-mode
RFC3339 timestamps with offsets are converted to UTC calendar labels for the
Horizons UT request. Orbital-element times are TDB calendar labels, not UTC:
use an unzoned value such as `2026-12-30T12:00:00`. The output labels the
time scale alongside all epochs. A default TDB date is a calendar-label
convenience, not a conversion from UTC to TDB.

## Data

### Observer ephemerides

Uses Horizons observer tables, target 899 (Neptune) or 801 (Triton), centered
on Earth (399). With both site coordinates supplied, requests a geodetic
observer instead of the geocenter. No location is inferred automatically.

- Astrometric right ascension and declination: ICRF, decimal degrees.
- Apparent local azimuth and elevation, when a site is supplied: airless
  horizon coordinates, degrees.
- Apparent visual magnitude, surface brightness, illumination percentage
  and angular diameter (arcseconds), when provided.
- Sun and observer range in astronomical units (AU), and range rates in km/s.
- One-way down-leg light time (minutes), solar elongation (degrees),
  leading/trailing flag, Sun-target-observer angle (degrees), and constellation.

Distances refer to the Horizons observer-table definitions, not a common
simultaneous geometric position. One astronomical unit is 149,597,870.7 km.
Sun-target-observer angle follows the Horizons quantity definition.

### Orbital elements

Neptune: Sun-centered, ICRF ecliptic reference plane.
Triton: Neptune-centered, Neptune body equator of date.
Units are AU, degrees, and days (AU-D). Fields include eccentricity,
inclination, node longitude, argument of periapsis, periapsis distance and
epoch, semimajor axis, apoapsis, mean motion, anomalies, and orbital period.
Epochs and periapsis Julian dates are TDB.

These are time-dependent osculating elements computed by Horizons, not
fixed planetary constants or permanent predictions of an unperturbed orbit.

## Output and reliability

Terminal output shows the main fields, with units in the headers. JSON
and CSV include the complete set of parsed fields, target and center identity,
reference frame, time scale, and original epoch label. JSON also preserves
the API signature and available source header information. Missing or
unavailable quantities become null in JSON, empty cells in CSV, and dashes
in the terminal table; zero is never substituted for missing data.

The client uses a standard HTTPS endpoint, sequential requests, a configurable
timeout, an 8 MiB response limit, up to 366 days and 2,000 rows per target.
It checks response errors, complete ephemeris markers, identity when numeric
IDs are present, required CSV columns, and numeric values. In parsed modes
it fails explicitly for unsupported or malformed responses. Raw output is
useful if Horizons changes the format. No locally simulated ephemerides or
cached sample data are returned by the tool.

Exit codes: 0 success, 1 request/parser/output failure, 2 invalid arguments,
130 interrupted request. Diagnostics go to stderr; reports go to stdout.

## Source layout

- `main.go`: execution, request orchestration
- `options.go`: argument parsing and validation
- `horizons.go`: request construction and HTTP/JSON handling
- `parser.go`: header-driven ephemeris parsing
- `output.go`: terminal, JSON, CSV, raw output
- `neptune_test.go`: synthetic offline fixtures and local HTTP mock tests

The included test fixtures are synthetic and are not intended as astronomical
reference values. Run the tests and a live request on the target Linux host.

## Data sources

- [NASA JPL Horizons API documentation](https://ssd-api.jpl.nasa.gov/doc/horizons.html)
- [JPL Horizons system manual](https://ssd.jpl.nasa.gov/horizons/manual.html)

A network connection to JPL is necessary for live ephemerides.

## License

GNU General Public License, version 3 or later. See LICENSE.
