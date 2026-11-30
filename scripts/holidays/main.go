package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const endpoint = "https://calendarific.com/api/v2/holidays"

type holiday struct {
	Date  string   `json:"date"`
	Names []string `json:"names"`
}

type source struct {
	Kind        string `json:"kind"`
	URL         string `json:"url"`
	RetrievedOn string `json:"retrieved_on,omitempty"`
}

type coverage struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type calendar struct {
	SchemaVersion int       `json:"schema_version"`
	Dataset       string    `json:"dataset"`
	Country       string    `json:"country"`
	Year          int       `json:"year"`
	Revision      int       `json:"revision"`
	Version       string    `json:"version"`
	Status        string    `json:"status"`
	Coverage      *coverage `json:"coverage"`
	Sources       []source  `json:"sources"`
	Holidays      []holiday `json:"holidays"`
}

func main() {
	os.Exit(command(os.Args[1:], os.Stdout, os.Stderr))
}

func command(args []string, output, diagnostics io.Writer) int {
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if err := run(args, client, endpoint, time.Now(), output); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(diagnostics, err)
		return 1
	}
	return 0
}

func run(args []string, client *http.Client, apiURL string, now time.Time, output io.Writer) error {
	if len(args) == 0 {
		return errors.New("choose fetch or verify; see -help")
	}
	switch args[0] {
	case "fetch":
		return fetch(args[1:], client, apiURL, now, output)
	case "verify":
		return verify(args[1:], output)
	case "-help", "--help", "-h":
		_, err := fmt.Fprintln(output, "Usage: holidays fetch|verify [flags]. Run either command with -help for details.")
		return err
	default:
		return errors.New("unknown command; choose fetch or verify")
	}
}

func calendarVersion(year, revision int) string {
	return fmt.Sprintf("VN-%04d-r%d", year, revision)
}

func writeCalendar(path string, data calendar, output io.Writer) error {
	if err := writeJSON(path, data); err != nil {
		return err
	}
	_, err := fmt.Fprintln(output, path)
	return err
}

func writeJSON(path string, data calendar) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(body, '\n'))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
