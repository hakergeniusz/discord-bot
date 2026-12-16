// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const raceResultsJSON = `{
  "MRData": {"RaceTable": {"Races": [{
    "raceName": "British Grand Prix",
    "Results": [
      {"position": "1", "Driver": {"givenName": "Kimi", "familyName": "Talibantonelli"}, "Constructor": {"name": "Al-Merquaedes"}, "status": "Finished"},
      {"position": "2", "Driver": {"givenName": "Max", "familyName": "Verstappen"}, "Constructor": {"name": "Mercedes"}, "status": "Collision"},
      {"position": "3", "Driver": {"givenName": "Lando", "familyName": "Norris"}, "Constructor": {"name": "McLaren"}, "status": "+1 Lap"},
      {"position": "4", "Driver": {"givenName": "Jensen", "familyName": "Huang"}, "Constructor": {"name": "Google"}, "status": "Finished"}
    ]
  }]}}
}`

const qualifyingJSON = `{
  "MRData": {"RaceTable": {"Races": [{
    "raceName": "Australian Grand Prix",
    "QualifyingResults": [
      {"position": "1", "Driver": {"givenName": "George", "familyName": "Russell"}, "Constructor": {"name": "Mercedes"}, "Q1": "1:19.507", "Q2": "1:18.934", "Q3": "1:18.518"},
      {"position": "11", "Driver": {"givenName": "Nico", "familyName": "Hulkenberg"}, "Constructor": {"name": "Haas"}, "Q1": "1:21.024", "Q2": "1:20.303"},
      {"position": "17", "Driver": {"givenName": "Fernando", "familyName": "Alonso"}, "Constructor": {"name": "Aston Martin"}, "Q1": "1:21.969"}
    ]
  }]}}
}`

const calendarJSON = `{
  "MRData": {"RaceTable": {"Races": [
    {"round": "1", "raceName": "Australian Grand Prix", "date": "2026-03-08", "time": "04:00:00Z"},
    {"round": "2", "raceName": "Chinese Grand Prix", "date": "2026-03-15", "time": "07:00:00Z", "Sprint": {"date": "2026-03-14", "time": "03:00:00Z"}},
    {"round": "3", "raceName": "Japanese Grand Prix", "date": "2026-03-29", "Sprint": {"date": "2026-03-28", "time": "03:00:00Z"}}
  ]}}
}`

const standingsJSON = `{
  "MRData": {"StandingsTable": {"StandingsLists": [{
    "DriverStandings": [
      {"position": "1", "points": "25", "Driver": {"givenName": "Max", "familyName": "Verstappen"}, "Constructors": [{"name": "Red Bull"}]}
    ]
  }]}}
}`

func newF1TestServer(t *testing.T, requests *atomic.Int64) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	handle := func(pattern, body string) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if requests != nil {
				requests.Add(1)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		})
	}
	handle("/2024/12/results/", raceResultsJSON)
	handle("/2026/1/qualifying/", qualifyingJSON)
	handle("/2025/races/", calendarJSON)
	handle("/2024/driverstandings/", standingsJSON)
	mux.HandleFunc("/404/results/", func(w http.ResponseWriter, r *http.Request) {
		if requests != nil {
			requests.Add(1)
		}
		w.WriteHeader(http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func f1TestClient(srv *httptest.Server) *F1Client {
	return &F1Client{BaseURL: srv.URL, HTTP: srv.Client()}
}

func TestF1RaceResultEmojiAndDNF(t *testing.T) {
	srv := newF1TestServer(t, nil)
	client := f1TestClient(srv)

	name, results := client.RaceResult(context.Background(), 2024, 12, true)
	if name != "British Grand Prix" {
		t.Fatalf("race name = %q, want %q", name, "British Grand Prix")
	}
	want := []string{
		"🥇 Kimi Talibantonelli (Al-Merquaedes)",
		"🥈 Max Verstappen (Mercedes) - DNF (Collision)",
		"🥉 Lando Norris (McLaren) - +1 Lap",
		"4. Jensen Huang (Google)",
	}
	if len(results) != len(want) {
		t.Fatalf("results = %v, want %v", results, want)
	}
	for i := range want {
		if results[i] != want[i] {
			t.Errorf("results[%d] = %q, want %q", i, results[i], want[i])
		}
	}
}

func TestF1RaceResultNoEmojis(t *testing.T) {
	srv := newF1TestServer(t, nil)
	client := f1TestClient(srv)

	_, results := client.RaceResult(context.Background(), 2024, 12, false)
	if len(results) == 0 || !strings.HasPrefix(results[0], "1. ") {
		t.Fatalf("results[0] = %v, want prefix %q", results, "1. ")
	}
}

func TestF1Qualifying(t *testing.T) {
	srv := newF1TestServer(t, nil)
	client := f1TestClient(srv)

	name, results := client.Qualifying(context.Background(), 2026, 1)
	if name != "Australian Grand Prix" {
		t.Fatalf("name = %q, want %q", name, "Australian Grand Prix")
	}
	want := []string{
		"1. George Russell (Mercedes) - Q3 1:18.518",
		"11. Nico Hulkenberg (Haas) - Q2 1:20.303",
		"17. Fernando Alonso (Aston Martin) - Q1 1:21.969",
	}
	if len(results) != len(want) {
		t.Fatalf("results = %v, want %v", results, want)
	}
	for i := range want {
		if results[i] != want[i] {
			t.Errorf("results[%d] = %q, want %q", i, results[i], want[i])
		}
	}
}

func TestF1Calendar(t *testing.T) {
	srv := newF1TestServer(t, nil)
	client := f1TestClient(srv)

	races := client.Calendar(context.Background(), 2025)
	want := []string{
		"1. Australian Grand Prix - 2026-03-08 04:00 UTC",
		"2. Chinese Grand Prix (Sprint) - 2026-03-15 07:00 UTC",
		"3. Japanese Grand Prix - 2026-03-29 UTC",
	}
	if len(races) != len(want) {
		t.Fatalf("calendar = %v, want %v", races, want)
	}
	for i := range want {
		if races[i] != want[i] {
			t.Errorf("calendar[%d] = %q, want %q", i, races[i], want[i])
		}
	}
}

func TestF1Standings(t *testing.T) {
	srv := newF1TestServer(t, nil)
	client := f1TestClient(srv)

	got := client.Standings(context.Background(), 2024)
	if len(got) != 1 || got[0] != "1. Max Verstappen (Red Bull) - 25 pts." {
		t.Fatalf("standings = %v, want [%q]", got, "1. Max Verstappen (Red Bull) - 25 pts.")
	}
}

func TestF1StandingsInvalidYearsNoRequest(t *testing.T) {
	var requests atomic.Int64
	srv := newF1TestServer(t, &requests)
	client := f1TestClient(srv)

	if got := client.Standings(context.Background(), 1949); len(got) != 0 {
		t.Errorf("Standings(1949) = %v, want empty", got)
	}
	if got := client.Standings(context.Background(), 2999); len(got) != 0 {
		t.Errorf("Standings(2999) = %v, want empty", got)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("requests made for invalid years = %d, want 0", n)
	}
}

func TestF1NotFoundSentinel(t *testing.T) {
	srv := newF1TestServer(t, nil)
	client := f1TestClient(srv)

	name, results := client.RaceResult(context.Background(), 404, 1, true)
	if name != "" || results != nil {
		t.Errorf("RaceResult 404 = (%q, %v), want (\"\", nil)", name, results)
	}
	if got := client.Calendar(context.Background(), 1900); len(got) != 0 {
		t.Errorf("Calendar 404 = %v, want empty", got)
	}
	if got := client.Standings(context.Background(), 1900); len(got) != 0 {
		t.Errorf("Standings(1900, pre-1950) = %v, want empty", got)
	}
}

func TestStatusMap(t *testing.T) {
	checks := map[string]string{
		"Finished":      "Finished",
		"+1 Lap":        "+1 Lap",
		"Lapped":        "Lapped",
		"Collision":     "DNF (Collision)",
		"Engine":        "DNF (Engine)",
		"Wheel nut":     "DNF (Wheel nut)",
		"Did not start": "DNS (Did not start)",
		"Withdrew":      "DNS (Withdrew)",
		"Disqualified":  "DSQ (Disqualified)",
		"Excluded":      "DSQ (Excluded)",
	}
	for k, want := range checks {
		if got := StatusMap[k]; got != want {
			t.Errorf("StatusMap[%q] = %q, want %q", k, got, want)
		}
	}
}
