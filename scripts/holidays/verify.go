package main

import (
	"bytes"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed holiday.schema.json
var schemaJSON []byte

var loadSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	const resource = "urn:tripmind:holiday-calendar"
	if err := compiler.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return compiler.Compile(resource)
})

func verify(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("holidays verify", flag.ContinueOnError)
	input := flags.String("input", "", "operator-reviewed JSON (required)")
	dir := flags.String("output-dir", "releases", "directory for verified JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *input == "" || *dir == "" {
		return errors.New("supply -input and a non-empty output directory; see verify -help")
	}
	raw, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	release, err := verifyCalendar(raw)
	if err != nil {
		return err
	}
	return writeCalendar(filepath.Join(*dir, "holidays-"+release.Version+".json"), release, output)
}

func verifyCalendar(raw []byte) (calendar, error) {
	var data calendar
	// Reject duplicate keys before the schema validator decodes the document.
	if err := json.Unmarshal(raw, &data); err != nil {
		return data, fmt.Errorf("invalid calendar JSON: %w", err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return data, err
	}
	schema, err := loadSchema()
	if err != nil {
		return data, err
	}
	if err := schema.Validate(document); err != nil {
		return data, err
	}
	// Validate the constraints that apply to a release before changing its status on disk.
	document.(map[string]any)["status"] = "verified"
	if err := schema.Validate(document); err != nil {
		return data, err
	}
	if err := checkRelease(data); err != nil {
		return data, err
	}
	data.Status = "verified"
	return data, nil
}

func checkRelease(data calendar) error {
	if data.Version != calendarVersion(data.Year, data.Revision) {
		return errors.New("version must match the declared year and revision")
	}
	yearPrefix := fmt.Sprintf("%04d-", data.Year)
	start, end := data.Coverage.StartDate, data.Coverage.EndDate
	if !strings.HasPrefix(start, yearPrefix) || !strings.HasPrefix(end, yearPrefix) || end < start {
		return errors.New("coverage must be ordered and fall within the declared year")
	}
	for _, entry := range data.Sources {
		link, err := url.Parse(entry.URL)
		if err != nil || link.Hostname() == "" || link.User != nil || link.Query().Has("api_key") {
			return errors.New("sources must use public HTTPS URLs without credentials")
		}
	}
	previous := ""
	for _, day := range data.Holidays {
		if day.Date < start || day.Date > end {
			return fmt.Errorf("holiday %s is outside verified coverage", day.Date)
		}
		if day.Date <= previous {
			return errors.New("holiday dates must be unique and sorted chronologically")
		}
		previous = day.Date
		for _, name := range day.Names {
			if name == "" || name != strings.TrimSpace(name) {
				return errors.New("holiday names must be non-empty and trimmed")
			}
		}
	}
	return nil
}
