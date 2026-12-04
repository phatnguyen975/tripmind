package dataimport

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var versionPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*-r[1-9][0-9]*$`)
var imagePath = regexp.MustCompile(`^images/[a-zA-Z0-9][a-zA-Z0-9_.-]*\.(jpg|jpeg|png|webp)$`)
var placeCode = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// List bounds of the public place details contract.
const (
	maxPlaceImages    = 20
	maxPlaceSources   = 20
	maxPlaceOptions   = 200
	maxWeekdayPeriods = 8
)

var weekdayNames = [...]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

func LoadChecked(root, version, pricePath, holidayPath string) (Checked, error) {
	r := Checked{Version: version}
	if !versionPattern.MatchString(version) {
		return r, fmt.Errorf("invalid checked release version %q", version)
	}
	dir := filepath.Join(root, version)
	for _, input := range []struct {
		file  string
		value any
	}{
		{filepath.Join(dir, "places.json"), &r.Places},
		{filepath.Join(dir, "menu_items.json"), &r.Options},
		{filepath.Join(dir, "travel_time_matrix.json"), &r.Travel},
		{pricePath, &r.Prices}, {holidayPath, &r.Holidays},
	} {
		if err := ReadJSON(input.file, input.value); err != nil {
			return r, err
		}
	}
	if err := r.validate(); err != nil {
		return Checked{}, err
	}
	return r, nil
}

func (r *Checked) validate() error {
	if len(r.Places) == 0 || r.Options == nil || r.Prices.Defaults == nil || r.Prices.Options == nil || r.Holidays.Overrides == nil ||
		r.Prices.Version != r.Version || r.Holidays.Version != r.Version {
		return fmt.Errorf("checked release and review documents must contain complete matching snapshots")
	}
	places := make(map[string]Place, len(r.Places))
	labels := map[string]string{}
	r.Opening = make(map[string][]Opening, len(r.Places))
	for _, p := range r.Places {
		if _, duplicate := places[p.ID]; duplicate || !placeCode.MatchString(p.ID) ||
			!nonblank(p.NameVI, p.Category, p.CategoryVI, p.Address, p.District, p.Description) || p.NameEN != nil && !nonblank(*p.NameEN) ||
			p.Lat == nil || *p.Lat < -90 || *p.Lat > 90 || p.Lon == nil || *p.Lon < -180 || *p.Lon > 180 ||
			p.Price == nil || *p.Price < 0 || p.Level < 1 || p.Level > 4 || p.Duration < 1 || !date(p.CheckedAt) ||
			(p.Precision != "poi" && p.Precision != "street") || (p.Environment != "indoor" && p.Environment != "outdoor") ||
			len(p.Sources) == 0 || p.Interests == nil || p.Images == nil {
			return fmt.Errorf("invalid or duplicate place %q", p.ID)
		}
		if label, seen := labels[p.Category]; seen && label != p.CategoryVI {
			first, second := min(label, p.CategoryVI), max(label, p.CategoryVI)
			return fmt.Errorf("type code %q has more than one Vietnamese label: %q and %q", p.Category, first, second)
		}
		labels[p.Category] = p.CategoryVI
		if len(p.Images) > maxPlaceImages {
			return fmt.Errorf("place %q has more than %d images", p.ID, maxPlaceImages)
		}
		if len(p.Sources) > maxPlaceSources {
			return fmt.Errorf("place %q has more than %d sources", p.ID, maxPlaceSources)
		}
		for _, source := range p.Sources {
			if !webURL(source.URL) || len(source.Covers) == 0 {
				return fmt.Errorf("invalid source for %s", p.ID)
			}
		}
		for _, interest := range p.Interests {
			if !nonblank(interest) {
				return fmt.Errorf("invalid interest for %s", p.ID)
			}
		}
		seen := map[string]bool{}
		for _, image := range p.Images {
			key := strings.ToLower(path.Base(image.File))
			if !imagePath.MatchString(image.File) || seen[key] || !webURL(image.Page) || !nonblank(image.Author, image.License) || (image.LicenseURL != nil && !webURL(*image.LicenseURL)) {
				return fmt.Errorf("invalid or duplicate image for %s", p.ID)
			}
			seen[key] = true
		}
		opening, err := parseWeek(p.Hours)
		if err != nil {
			return fmt.Errorf("%s: %w", p.ID, err)
		}
		var perWeekday [len(weekdayNames)]int
		for _, o := range opening {
			if perWeekday[o.Weekday-1]++; perWeekday[o.Weekday-1] > maxWeekdayPeriods {
				return fmt.Errorf("place %q has more than %d opening periods on %s", p.ID, maxWeekdayPeriods, weekdayNames[o.Weekday-1])
			}
		}
		r.Opening[p.ID] = opening
		places[p.ID] = p
	}
	options := make(map[string]Option, len(r.Options))
	perPlace := map[string]int{}
	for _, o := range r.Options {
		if places[o.PlaceID].ID == "" || options[o.ID].ID != "" || !nonblank(o.ID, o.Name) || o.Price == nil || *o.Price < 0 ||
			(o.Kind != "ticket" && o.Kind != "food" && o.Kind != "drink" && o.Kind != "service") {
			return fmt.Errorf("invalid or duplicate option %q", o.ID)
		}
		options[o.ID] = o
		if perPlace[o.PlaceID]++; perPlace[o.PlaceID] > maxPlaceOptions {
			return fmt.Errorf("place %q has more than %d priced options", o.PlaceID, maxPlaceOptions)
		}
	}
	if err := r.validateReviews(places, options); err != nil {
		return err
	}
	return r.Travel.validate(places)
}

func (r Checked) validateReviews(places map[string]Place, options map[string]Option) error {
	defaults := map[string]bool{}
	for _, x := range r.Prices.Defaults {
		p := places[x.PlaceID]
		if p.ID == "" || defaults[p.ID] || x.Price == nil || *x.Price != *p.Price || !x.Evidence.valid(options, p.ID, "") {
			return fmt.Errorf("invalid default price for %q", x.PlaceID)
		}
		defaults[p.ID] = true
	}
	reviewed := map[string]bool{}
	for _, x := range r.Prices.Options {
		o := options[x.ItemID]
		if o.ID == "" || reviewed[o.ID] || !x.Evidence.valid(options, o.PlaceID, o.ID) ||
			(x.Effect != "covers_visit" && x.Effect != "add_on" && x.Effect != "unresolved") {
			return fmt.Errorf("invalid price review for %q", x.ItemID)
		}
		reviewed[o.ID] = true
	}
	if len(reviewed) != len(options) {
		return fmt.Errorf("price review must cover all %d options", len(options))
	}
	dates := map[[2]string]bool{}
	for _, x := range r.Holidays.Overrides {
		key := [2]string{x.PlaceID, x.Date}
		if places[x.PlaceID].ID == "" || dates[key] || !date(x.Date) || !date(x.CheckedAt) || !webURL(x.SourceURL) || x.Periods == nil {
			return fmt.Errorf("invalid or duplicate holiday hours for %s on %s", x.PlaceID, x.Date)
		}
		if _, err := ParsePeriods(x.Periods); err != nil {
			return fmt.Errorf("holiday hours for %s on %s: %w", x.PlaceID, x.Date, err)
		}
		dates[key] = true
	}
	return nil
}

func (e Evidence) valid(options map[string]Option, placeID, optionID string) bool {
	if !nonblank(e.Reason) {
		return false
	}
	if e.SourceURL != "" && (!webURL(e.SourceURL) || !date(e.CheckedAt)) {
		return false
	}
	if e.SourceFile == "" {
		return e.SourceURL != "" && e.SourceID == ""
	}
	return e.SourceFile == "menu_items.json" && options[e.SourceID].PlaceID == placeID && (optionID == "" || e.SourceID == optionID)
}

func webURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http")
}

func (m Matrix) validate(places map[string]Place) error {
	n := len(places)
	if m.Mode != "motorbike" || m.Unit.Minutes != "min" || m.Unit.Distance != "m" || !date(m.ComputedOn) || !nonblank(m.Method, m.Source) ||
		len(m.IDs) != n || len(m.Minutes) != n || len(m.Metres) != n {
		return fmt.Errorf("invalid travel matrix metadata or size")
	}
	seen := map[string]bool{}
	for i, id := range m.IDs {
		if places[id].ID == "" || seen[id] || len(m.Minutes[i]) != n || len(m.Metres[i]) != n {
			return fmt.Errorf("invalid travel matrix row %q", id)
		}
		seen[id] = true
		for j, destination := range m.IDs {
			a, b := m.Minutes[i][j], m.Metres[i][j]
			if a == nil || b == nil || *a < 0 || *b < 0 || i == j && (*a != 0 || *b != 0) {
				return fmt.Errorf("invalid travel from %s to %s", id, destination)
			}
		}
	}
	return nil
}

func (r Checked) CheckHolidayDates(calendars []Calendar) error {
	dates := map[string]bool{}
	years := map[int32]bool{}
	for _, c := range calendars {
		if years[c.Year] {
			return fmt.Errorf("expected one holiday calendar per year")
		}
		years[c.Year] = true
		for _, h := range c.Holidays {
			dates[h.Date] = true
		}
	}
	for _, h := range r.Holidays.Overrides {
		if !dates[h.Date] {
			return fmt.Errorf("%s: %s is absent from the selected holiday calendars", h.PlaceID, h.Date)
		}
	}
	return nil
}
