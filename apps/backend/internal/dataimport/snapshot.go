package dataimport

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type Place struct {
	ID                             string
	NameVI                         string  `json:"name"`
	NameEN                         *string `json:"name_en"`
	Category                       string
	CategoryVI                     string `json:"category_vi"`
	District, Address, Description string
	Lat, Lon                       *float64
	Precision                      string                `json:"coord_precision"`
	Environment                    string                `json:"indoor_outdoor"`
	Price                          *int64                `json:"ticket_price_vnd"`
	Level                          int16                 `json:"price_level"`
	Duration                       int32                 `json:"typical_duration_min"`
	Hours                          map[string][][]string `json:"opening_hours"`
	HoursNote                      *string               `json:"opening_hours_note"`
	Interests                      []string
	Images                         []Image
	Sources                        []Source
	CheckedAt                      string `json:"checked_at"`
	Verification                   json.RawMessage
	Notes                          string
}

type Image struct {
	File, Page, Author, License string
	LicenseURL                  *string `json:"license_url"`
}

type Source struct {
	URL    string   `json:"url"`
	Covers []string `json:"covers"`
}

type Option struct {
	ID         string `json:"item_id"`
	PlaceID    string `json:"place_id"`
	Name, Kind string
	Price      *int64 `json:"price_vnd"`
}

type Matrix struct {
	Mode           string
	Unit           struct{ Minutes, Distance string }
	Method, Source string
	ComputedOn     string   `json:"computed_at"`
	IDs            []string `json:"place_ids"`
	Minutes        [][]*int32
	Metres         [][]*int32 `json:"distance_m"`
}

type Evidence struct {
	SourceFile string `json:"source_file"`
	SourceID   string `json:"source_id"`
	SourceURL  string `json:"source_url"`
	CheckedAt  string `json:"checked_at"`
	Reason     string
}

type PriceReview struct {
	Version  string
	Defaults []struct {
		PlaceID  string `json:"place_id"`
		Price    *int64 `json:"price_vnd"`
		Evidence Evidence
	} `json:"default_visits"`
	Options []struct {
		ItemID   string `json:"item_id"`
		Effect   string `json:"visit_price_effect"`
		Evidence Evidence
	}
}

type HolidayReview struct {
	Version   string
	Overrides []HolidayHours
}

type HolidayHours struct {
	PlaceID   string `json:"place_id"`
	Date      string `json:"local_date"`
	Periods   [][]string
	SourceURL string `json:"source_url"`
	CheckedAt string `json:"checked_at"`
}

type Checked struct {
	Version  string
	Places   []Place
	Options  []Option
	Travel   Matrix
	Prices   PriceReview
	Holidays HolidayReview
	Opening  map[string][]Opening `json:"-"`
}

type Opening struct {
	Weekday int16
	Minutes [2]int16
}

func ReadJSON(path string, value any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("%s: expected one JSON document", path)
	}
	return nil
}

func Digest(value any) ([32]byte, error) {
	raw, err := json.Marshal(value)
	return sha256.Sum256(raw), err
}

func date(value string) bool {
	d, err := time.Parse(time.DateOnly, value)
	return err == nil && d.Year() > 0 && d.Format(time.DateOnly) == value
}

func nonblank(values ...string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) == "" || strings.ContainsRune(v, 0) {
			return false
		}
	}
	return true
}
