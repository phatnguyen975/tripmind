package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	sql "github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/importsql"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

type Publication struct{ Conn *pgx.Conn }

func publish(ctx context.Context, conn *pgx.Conn, scope int32, version string, digest [32]byte,
	lookup func(*sql.Queries) ([]byte, error), write func(*sql.Queries) error,
) (bool, error) {
	applied := false
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		q := sql.New(tx)
		if err := q.LockPublication(ctx, scope); err != nil {
			return err
		}
		previous, err := lookup(q)
		switch {
		case err == nil:
			if !bytes.Equal(previous, digest[:]) {
				return fmt.Errorf("release %s already exists with different content", version)
			}
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if err := write(q); err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied && err == nil, err
}

func (p Publication) Calendar(ctx context.Context, c dataimport.Calendar) (bool, error) {
	digest, err := dataimport.Digest(c)
	if err != nil {
		return false, err
	}
	sources, err := json.Marshal(c.Sources)
	if err != nil {
		return false, err
	}
	return publish(ctx, p.Conn, c.Year, c.Version, digest, func(q *sql.Queries) ([]byte, error) {
		return q.CalendarDigest(ctx, c.Version)
	}, func(q *sql.Queries) error {
		id, err := q.InsertCalendarRelease(ctx, sql.InsertCalendarReleaseParams{
			CalendarYear: c.Year, Version: c.Version, CoverageStart: pgDate(c.Coverage.Start), CoverageEnd: pgDate(c.Coverage.End), Sources: sources, ContentDigest: digest[:],
		})
		if err != nil {
			return err
		}
		rows := make([]sql.InsertPublicHolidaysParams, 0, len(c.Holidays))
		for _, h := range c.Holidays {
			rows = append(rows, sql.InsertPublicHolidaysParams{ReleaseID: id, HolidayDate: pgDate(h.Date), Names: h.Names})
		}
		if _, err := q.InsertPublicHolidays(ctx, rows); err != nil {
			return err
		}
		if err := q.DeactivateCalendar(ctx, c.Year); err != nil {
			return err
		}
		return q.ActivateCalendar(ctx, id)
	})
}

func (p Publication) Checked(ctx context.Context, r dataimport.Checked, images []dataimport.StoredImage) (bool, error) {
	digest, err := dataimport.Digest(struct {
		Release dataimport.Checked
		Images  []dataimport.StoredImage
	}{r, images})
	if err != nil {
		return false, err
	}
	return publish(ctx, p.Conn, 0, r.Version, digest, func(q *sql.Queries) ([]byte, error) {
		return q.CheckedDigest(ctx, r.Version)
	}, func(q *sql.Queries) error {
		owners := sql.ChangedOptionOwnerParams{}
		for _, option := range r.Options {
			owners.OptionIds = append(owners.OptionIds, option.ID)
			owners.PlaceIds = append(owners.PlaceIds, option.PlaceID)
		}
		changed, err := q.ChangedOptionOwner(ctx, owners)
		if err == nil {
			return fmt.Errorf("option %q changed its place identity", changed)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		id, err := q.InsertCheckedRelease(ctx, sql.InsertCheckedReleaseParams{
			Version: r.Version, ContentDigest: digest[:], TravelMethod: r.Travel.Method, TravelSource: r.Travel.Source, TravelComputedOn: pgDate(r.Travel.ComputedOn),
		})
		if err != nil {
			return err
		}
		if err := q.EnsurePlaces(ctx, r.Travel.IDs); err != nil {
			return err
		}
		if err := copySnapshot(ctx, q, id, r, images); err != nil {
			return err
		}
		if err := q.DeactivateChecked(ctx); err != nil {
			return err
		}
		return q.ActivateChecked(ctx, id)
	})
}

func copySnapshot(ctx context.Context, q *sql.Queries, id pgtype.UUID, r dataimport.Checked, images []dataimport.StoredImage) error {
	defaults := map[string]bool{}
	for _, v := range r.Prices.Defaults {
		defaults[v.PlaceID] = true
	}
	places := make([]sql.InsertPlacesParams, 0, len(r.Places))
	var opening []sql.InsertOpeningPeriodsParams
	for _, p := range r.Places {
		sources, err := json.Marshal(p.Sources)
		if err != nil {
			return err
		}
		places = append(places, sql.InsertPlacesParams{
			ReleaseID: id, PlaceID: p.ID, Name: p.NameEN, NameVi: p.NameVI, Category: p.Category, CategoryVi: p.CategoryVI,
			District: p.District, Address: p.Address, Description: p.Description, Latitude: *p.Lat, Longitude: *p.Lon,
			CoordPrecision: p.Precision, IndoorOutdoor: p.Environment, ListedVisitPriceVnd: *p.Price, HasDefaultVisitPrice: defaults[p.ID],
			PriceLevel: p.Level, TypicalDurationMin: p.Duration, Interests: p.Interests, OpeningHoursNote: p.HoursNote, CheckedAt: pgDate(p.CheckedAt), Sources: sources,
		})
		for _, period := range r.Opening[p.ID] {
			opening = append(opening, sql.InsertOpeningPeriodsParams{
				ReleaseID: id, PlaceID: p.ID, Weekday: period.Weekday, OpensAtMinute: period.Minutes[0], ClosesAtMinute: period.Minutes[1],
			})
		}
	}
	if _, err := q.InsertPlaces(ctx, places); err != nil {
		return err
	}
	if _, err := q.InsertOpeningPeriods(ctx, opening); err != nil {
		return err
	}

	holidays := make([]sql.InsertHolidayHoursParams, 0, len(r.Holidays.Overrides))
	for _, h := range r.Holidays.Overrides {
		periods, err := dataimport.ParsePeriods(h.Periods)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(periods)
		if err != nil {
			return err
		}
		holidays = append(holidays, sql.InsertHolidayHoursParams{
			ReleaseID: id, PlaceID: h.PlaceID, LocalDate: pgDate(h.Date), Periods: payload, SourceUrl: h.SourceURL, CheckedAt: pgDate(h.CheckedAt),
		})
	}
	if _, err := q.InsertHolidayHours(ctx, holidays); err != nil {
		return err
	}

	imageRows := make([]sql.InsertImagesParams, 0, len(images))
	for _, image := range images {
		imageRows = append(imageRows, sql.InsertImagesParams{
			ReleaseID: id, PlaceID: image.PlaceID, Position: image.Position,
			ObjectKey: image.Key, SourcePageUrl: image.Source.Page, Author: image.Source.Author, License: image.Source.License, LicenseUrl: image.Source.LicenseURL,
		})
	}
	if _, err := q.InsertImages(ctx, imageRows); err != nil {
		return err
	}

	effects := map[string]string{}
	for _, v := range r.Prices.Options {
		effects[v.ItemID] = v.Effect
	}
	options := make([]sql.InsertOptionsParams, 0, len(r.Options))
	for _, v := range r.Options {
		options = append(options, sql.InsertOptionsParams{
			ReleaseID: id, PlaceID: v.PlaceID, OptionID: v.ID, Name: v.Name,
			Kind: v.Kind, PriceVnd: *v.Price, VisitPriceEffect: effects[v.ID],
		})
	}
	if _, err := q.InsertOptions(ctx, options); err != nil {
		return err
	}

	m := r.Travel
	legs := make([]sql.InsertTravelLegsParams, 0, len(m.IDs)*len(m.IDs))
	for i, from := range m.IDs {
		for j, to := range m.IDs {
			legs = append(legs, sql.InsertTravelLegsParams{
				ReleaseID: id, OriginPlaceID: from, DestinationPlaceID: to, DurationMinutes: *m.Minutes[i][j], DistanceMetres: *m.Metres[i][j],
			})
		}
	}
	_, err := q.InsertTravelLegs(ctx, legs)
	return err
}

func pgDate(value string) pgtype.Date {
	d, err := time.Parse(time.DateOnly, value)
	return pgtype.Date{Time: d, Valid: err == nil}
}
