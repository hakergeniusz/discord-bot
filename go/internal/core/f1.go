// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

// StatusMap maps raw Jolpica-API finish statuses to display strings.
var StatusMap = map[string]string{
	"Finished":         "Finished",
	"+1 Lap":           "+1 Lap",
	"+2 Laps":          "+2 Laps",
	"+3 Laps":          "+3 Laps",
	"+4 Laps":          "+4 Laps",
	"+5 Laps":          "+5 Laps",
	"+6 Laps":          "+6 Laps",
	"+7 Laps":          "+7 Laps",
	"+8 Laps":          "+8 Laps",
	"+9 Laps":          "+9 Laps",
	"+10 Laps":         "+10 Laps",
	"+11 Laps":         "+11 Laps",
	"+12 Laps":         "+12 Laps",
	"+13 Laps":         "+13 Laps",
	"+14 Laps":         "+14 Laps",
	"+15 Laps":         "+15 Laps",
	"+16 Laps":         "+16 Laps",
	"+17 Laps":         "+17 Laps",
	"+18 Laps":         "+18 Laps",
	"+19 Laps":         "+19 Laps",
	"+22 Laps":         "+22 Laps",
	"+24 Laps":         "+24 Laps",
	"+25 Laps":         "+25 Laps",
	"Lapped":           "Lapped",
	"Accident":         "DNF (Accident)",
	"Alternator":       "DNF (Alternator)",
	"Axle":             "DNF (Axle)",
	"Battery":          "DNF (Battery)",
	"Brakes":           "DNF (Brakes)",
	"Broken wing":      "DNF (Broken wing)",
	"Chassis":          "DNF (Chassis)",
	"Clutch":           "DNF (Clutch)",
	"Collision":        "DNF (Collision)",
	"Collision damage": "DNF (Collision damage)",
	"Differential":     "DNF (Differential)",
	"Distributor":      "DNF (Distributor)",
	"Driver unwell":    "DNF (Driver unwell)",
	"Driveshaft":       "DNF (Driveshaft)",
	"ERS":              "DNF (ERS)",
	"Electrical":       "DNF (Electrical)",
	"Electronics":      "DNF (Electronics)",
	"Engine":           "DNF (Engine)",
	"Exhaust":          "DNF (Exhaust)",
	"Fatal accident":   "DNF (Fatal accident)",
	"Fire":             "DNF (Fire)",
	"Front wing":       "DNF (Front wing)",
	"Fuel":             "DNF (Fuel)",
	"Fuel leak":        "DNF (Fuel leak)",
	"Fuel pipe":        "DNF (Fuel pipe)",
	"Fuel pressure":    "DNF (Fuel pressure)",
	"Fuel pump":        "DNF (Fuel pump)",
	"Fuel system":      "DNF (Fuel system)",
	"Gearbox":          "DNF (Gearbox)",
	"Halfshaft":        "DNF (Halfshaft)",
	"Handling":         "DNF (Handling)",
	"Heat shield fire": "DNF (Heat shield fire)",
	"Hydraulics":       "DNF (Hydraulics)",
	"Ignition":         "DNF (Ignition)",
	"Injection":        "DNF (Injection)",
	"Injured":          "DNF (Injured)",
	"Injury":           "DNF (Injury)",
	"Magneto":          "DNF (Magneto)",
	"Mechanical":       "DNF (Mechanical)",
	"Not classified":   "DNF (Not classified)",
	"Oil leak":         "DNF (Oil leak)",
	"Oil pipe":         "DNF (Oil pipe)",
	"Oil pressure":     "DNF (Oil pressure)",
	"Oil pump":         "DNF (Oil pump)",
	"Out of fuel":      "DNF (Out of fuel)",
	"Overheating":      "DNF (Overheating)",
	"Physical":         "DNF (Physical)",
	"Pneumatics":       "DNF (Pneumatics)",
	"Power Unit":       "DNF (Power Unit)",
	"Power loss":       "DNF (Power loss)",
	"Puncture":         "DNF (Puncture)",
	"Radiator":         "DNF (Radiator)",
	"Rear wing":        "DNF (Rear wing)",
	"Retired":          "DNF (Retired)",
	"Spark plugs":      "DNF (Spark plugs)",
	"Spun off":         "DNF (Spun off)",
	"Steering":         "DNF (Steering)",
	"Supercharger":     "DNF (Supercharger)",
	"Suspension":       "DNF (Suspension)",
	"Technical":        "DNF (Technical)",
	"Throttle":         "DNF (Throttle)",
	"Transmission":     "DNF (Transmission)",
	"Turbo":            "DNF (Turbo)",
	"Tyre":             "DNF (Tyre)",
	"Undertray":        "DNF (Undertray)",
	"Vibrations":       "DNF (Vibrations)",
	"Water leak":       "DNF (Water leak)",
	"Water pressure":   "DNF (Water pressure)",
	"Water pump":       "DNF (Water pump)",
	"Wheel":            "DNF (Wheel)",
	"Wheel bearing":    "DNF (Wheel bearing)",
	"Wheel nut":        "DNF (Wheel nut)",
	"Did not start":    "DNS (Did not start)",
	"Withdrew":         "DNS (Withdrew)",
	"Disqualified":     "DSQ (Disqualified)",
	"Excluded":         "DSQ (Excluded)",
}

// F1Client fetches Formula 1 data from the Jolpica (Ergast-compatible) API.
type F1Client struct {
	BaseURL string
	HTTP    *http.Client
}

// NewF1Client returns a client for the public Jolpica API.
func NewF1Client() *F1Client {
	return &F1Client{
		BaseURL: "https://api.jolpi.ca/ergast/f1",
		HTTP:    http.DefaultClient,
	}
}

func (c *F1Client) baseURL() string {
	return strings.TrimSuffix(c.BaseURL, "/")
}

func (c *F1Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// getJSON GETs url and decodes JSON into out. HTTP 400-498 and any
// network/JSON error are reported as not-found (false), logged via slog.
func (c *F1Client) getJSON(ctx context.Context, url string, out any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("f1 request build failed", "url", url, "error", err)
		return false
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		slog.Error("f1 request failed", "url", url, "error", err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode < 499 {
		return false
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		slog.Error("f1 decode failed", "url", url, "status", resp.StatusCode, "error", err)
		return false
	}
	return true
}

type f1Driver struct {
	GivenName  string `json:"givenName"`
	FamilyName string `json:"familyName"`
}

func (d f1Driver) fullName() string {
	return strings.TrimSpace(d.GivenName + " " + d.FamilyName)
}

type f1Constructor struct {
	Name string `json:"name"`
}

type f1RaceResult struct {
	Position    string        `json:"position"`
	Driver      f1Driver      `json:"driver"`
	Constructor f1Constructor `json:"constructor"`
	Status      string        `json:"status"`
}

type f1QualifyingResult struct {
	Position    string        `json:"position"`
	Driver      f1Driver      `json:"driver"`
	Constructor f1Constructor `json:"constructor"`
	Q1          *string       `json:"Q1"`
	Q2          *string       `json:"Q2"`
	Q3          *string       `json:"Q3"`
}

type f1Sprint struct {
	Date string `json:"date"`
	Time string `json:"time"`
}

type f1Race struct {
	RaceName          string               `json:"raceName"`
	Round             string               `json:"round"`
	Date              string               `json:"date"`
	Time              *string              `json:"time"`
	Sprint            *f1Sprint            `json:"Sprint"`
	Results           []f1RaceResult       `json:"Results"`
	QualifyingResults []f1QualifyingResult `json:"QualifyingResults"`
}

type f1RaceTableResponse struct {
	MRData struct {
		RaceTable struct {
			Races []f1Race `json:"Races"`
		} `json:"RaceTable"`
	} `json:"MRData"`
}

type f1StandingsResponse struct {
	MRData struct {
		StandingsTable struct {
			StandingsLists []struct {
				DriverStandings []struct {
					Position     string          `json:"position"`
					Points       string          `json:"points"`
					Driver       f1Driver        `json:"Driver"`
					Constructors []f1Constructor `json:"Constructors"`
				} `json:"DriverStandings"`
			} `json:"StandingsLists"`
		} `json:"StandingsTable"`
	} `json:"MRData"`
}

// RaceResult returns the circuit name and formatted race results for a
// season/round. It returns ("", nil) when the race is not found.
func (c *F1Client) RaceResult(ctx context.Context, season, round int, emojis bool) (string, []string) {
	url := fmt.Sprintf("%s/%d/%d/results/", c.baseURL(), season, round)
	var data f1RaceTableResponse
	if !c.getJSON(ctx, url, &data) {
		return "", nil
	}
	races := data.MRData.RaceTable.Races
	if len(races) == 0 {
		return "", nil
	}
	race := races[0]
	results := make([]string, 0, len(race.Results))
	for _, r := range race.Results {
		pos := r.Position
		if emojis {
			switch pos {
			case "1":
				pos = "🥇"
			case "2":
				pos = "🥈"
			case "3":
				pos = "🥉"
			default:
				pos = pos + "."
			}
		} else {
			pos = pos + "."
		}
		status, mapped := StatusMap[r.Status]
		if !mapped {
			status = r.Status
		}
		line := fmt.Sprintf("%s %s (%s)", pos, r.Driver.fullName(), r.Constructor.Name)
		if status != "Finished" {
			line += " - " + status
		}
		results = append(results, line)
	}
	return race.RaceName, results
}

func identifyQualifyingSession(r f1QualifyingResult) (string, string) {
	if r.Q3 != nil {
		return "Q3", *r.Q3
	}
	if r.Q2 != nil {
		return "Q2", *r.Q2
	}
	if r.Q1 != nil {
		return "Q1", *r.Q1
	}
	return "Q1", ""
}

// Qualifying returns the circuit name and formatted qualifying results.
// It returns ("", nil) when the session is not found.
func (c *F1Client) Qualifying(ctx context.Context, season, round int) (string, []string) {
	url := fmt.Sprintf("%s/%d/%d/qualifying/", c.baseURL(), season, round)
	var data f1RaceTableResponse
	if !c.getJSON(ctx, url, &data) {
		return "", nil
	}
	races := data.MRData.RaceTable.Races
	if len(races) == 0 {
		return "", nil
	}
	race := races[0]
	results := make([]string, 0, len(race.QualifyingResults))
	for _, r := range race.QualifyingResults {
		session, setTime := identifyQualifyingSession(r)
		results = append(results, fmt.Sprintf("%s. %s (%s) - %s %s",
			r.Position, r.Driver.fullName(), r.Constructor.Name, session, setTime))
	}
	return race.RaceName, results
}

// Calendar returns one formatted line per race in the season.
func (c *F1Client) Calendar(ctx context.Context, season int) []string {
	url := fmt.Sprintf("%s/%d/races/", c.baseURL(), season)
	var data f1RaceTableResponse
	if !c.getJSON(ctx, url, &data) {
		return nil
	}
	races := data.MRData.RaceTable.Races
	if len(races) == 0 {
		return nil
	}
	out := make([]string, 0, len(races))
	for _, race := range races {
		timeStr := ""
		if race.Time != nil {
			t := strings.ReplaceAll(*race.Time, "Z", "")
			if len(t) > 5 {
				t = t[:5]
			}
			timeStr = t
		}
		sprint := race.Sprint != nil
		switch {
		case timeStr != "" && sprint:
			out = append(out, fmt.Sprintf("%s. %s (Sprint) - %s %s UTC", race.Round, race.RaceName, race.Date, timeStr))
		case timeStr != "":
			out = append(out, fmt.Sprintf("%s. %s - %s %s UTC", race.Round, race.RaceName, race.Date, timeStr))
		default:
			out = append(out, fmt.Sprintf("%s. %s - %s UTC", race.Round, race.RaceName, race.Date))
		}
	}
	return out
}

// Standings returns formatted driver standings for a season. Seasons outside
// 1950..current year return nil without making a request.
func (c *F1Client) Standings(ctx context.Context, season int) []string {
	if season < config.F1FirstYear || season > time.Now().UTC().Year() {
		return nil
	}
	url := fmt.Sprintf("%s/%d/driverstandings/", c.baseURL(), season)
	var data f1StandingsResponse
	if !c.getJSON(ctx, url, &data) {
		return nil
	}
	lists := data.MRData.StandingsTable.StandingsLists
	if len(lists) == 0 {
		return nil
	}
	standings := lists[0].DriverStandings
	out := make([]string, 0, len(standings))
	for _, d := range standings {
		team := ""
		if len(d.Constructors) > 0 {
			team = d.Constructors[0].Name
		}
		out = append(out, fmt.Sprintf("%s. %s (%s) - %s pts.", d.Position, d.Driver.fullName(), team, d.Points))
	}
	return out
}
