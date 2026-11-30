package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func fetch(args []string, client *http.Client, apiURL string, now time.Time, output io.Writer) error {
	flags := flag.NewFlagSet("holidays fetch", flag.ContinueOnError)
	year := flags.Int("year", 0, "four-digit calendar year (required)")
	revision := flags.Int("revision", 0, "revision within the year (required, starts at 1)")
	dir := flags.String("output-dir", "drafts", "directory for generated JSON")
	keyFile := flags.String("key-file", ".env", "local file containing CALENDARIFIC_API_KEY")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *year < 1000 || *year > 9999 || *revision < 1 || *dir == "" || *keyFile == "" {
		return errors.New("supply a four-digit -year, a positive -revision and non-empty paths; see -help")
	}
	version := calendarVersion(*year, *revision)
	path := filepath.Join(*dir, "holidays-"+version+".json")
	if _, err := os.Lstat(path); err == nil {
		return errors.New("draft already exists for this year and revision")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	key, err := readKey(*keyFile)
	if err != nil {
		return err
	}
	dates, err := fetchHolidays(client, apiURL, key, *year)
	if err != nil {
		return err
	}
	draft := calendar{
		SchemaVersion: 1, Dataset: "public-holidays", Country: "VN",
		Year: *year, Revision: *revision, Version: version, Status: "draft",
		Sources:  []source{{Kind: "calendarific", URL: endpoint, RetrievedOn: now.UTC().Format(time.DateOnly)}},
		Holidays: dates,
	}
	return writeCalendar(path, draft, output)
}

func readKey(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read Calendarific key file: %w", err)
	}
	value, found := strings.CutPrefix(strings.TrimSpace(strings.TrimPrefix(string(raw), "\uFEFF")), "CALENDARIFIC_API_KEY=")
	value = strings.TrimSpace(value)
	if !found || value == "" || strings.ContainsAny(value, " \t\r\n\"'") {
		return "", errors.New("key file must contain one line: CALENDARIFIC_API_KEY=<unquoted key>")
	}
	return value, nil
}

func fetchHolidays(client *http.Client, apiURL, key string, year int) ([]holiday, error) {
	target, err := url.Parse(apiURL)
	if err != nil {
		return nil, errors.New("invalid Calendarific endpoint")
	}
	target.RawQuery = url.Values{
		"api_key": {key}, "country": {"VN"}, "year": {strconv.Itoa(year)}, "type": {"national"},
	}.Encode()
	resp, err := client.Get(target.String())
	if err != nil {
		// Transport errors can include the URL with its API key.
		return nil, errors.New("request to Calendarific failed or timed out")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("holiday request returned HTTP %d", resp.StatusCode)
	}
	const maxResponse = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse {
		return nil, errors.New("could not read Calendarific response within size limit")
	}
	var payload struct {
		Meta     struct{ Code int }
		Response struct {
			Holidays []struct {
				Name    string
				Country struct{ ID string }
				Date    struct{ ISO string }
			}
		}
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil, errors.New("invalid holiday JSON from Calendarific")
	}
	if payload.Meta.Code != 200 || len(payload.Response.Holidays) == 0 {
		return nil, errors.New("no usable holidays returned by Calendarific")
	}

	byDate := make(map[string][]string)
	for _, row := range payload.Response.Holidays {
		date, err := time.Parse(time.DateOnly, row.Date.ISO)
		name := strings.TrimSpace(row.Name)
		if err != nil || date.Year() != year || !strings.EqualFold(row.Country.ID, "VN") || name == "" {
			return nil, errors.New("holiday response contains an invalid date, country or name")
		}
		byDate[row.Date.ISO] = append(byDate[row.Date.ISO], name)
	}
	var dates []holiday
	for date, names := range byDate {
		slices.Sort(names)
		dates = append(dates, holiday{Date: date, Names: slices.Compact(names)})
	}
	slices.SortFunc(dates, func(a, b holiday) int { return strings.Compare(a.Date, b.Date) })
	return dates, nil
}
