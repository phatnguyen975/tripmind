package placesapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// DetailsService reads one place of the active release.
type DetailsService interface {
	Read(ctx context.Context, placeID string) (places.PlaceDetails, error)
}

type locationBody struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Precision string  `json:"precision"`
}

type pricedOptionBody struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Kind                string `json:"kind"`
	PriceVND            int64  `json:"priceVnd"`
	VisitChargeRelation string `json:"visitChargeRelation"`
}

type periodBody struct {
	Opens  string `json:"opens"`
	Closes string `json:"closes"`
}

type weeklyHoursBody struct {
	Mon []periodBody `json:"mon"`
	Tue []periodBody `json:"tue"`
	Wed []periodBody `json:"wed"`
	Thu []periodBody `json:"thu"`
	Fri []periodBody `json:"fri"`
	Sat []periodBody `json:"sat"`
	Sun []periodBody `json:"sun"`
}

type sourceBody struct {
	URL    string   `json:"url"`
	Covers []string `json:"covers"`
}

type detailsBody struct {
	Release             releaseBody        `json:"release"`
	ID                  string             `json:"id"`
	NameVI              string             `json:"nameVi"`
	NameEN              *string            `json:"nameEn"`
	Type                placeTypeBody      `json:"type"`
	District            string             `json:"district"`
	Address             string             `json:"address"`
	Description         string             `json:"description"`
	Location            locationBody       `json:"location"`
	WeeklyHours         weeklyHoursBody    `json:"weeklyHours"`
	Images              []placeImageBody   `json:"images"`
	PricedOptions       []pricedOptionBody `json:"pricedOptions"`
	OpeningHoursNote    *string            `json:"openingHoursNote"`
	ListedVisitPriceVND int64              `json:"listedVisitPriceVnd"`
	PriceLevel          int                `json:"priceLevel"`
	TypicalDurationMin  int                `json:"typicalDurationMin"`
	Sources             []sourceBody       `json:"sources"`
	CheckedOn           string             `json:"checkedOn"`
}

// registerDetails serves GET /places/{placeId}. Like every places route it
// applies no authentication and never reads the Authorization header. The
// identifier is passed to the operation as the path decodes it; the operation
// decides whether it names a place.
func registerDetails(router *gin.Engine, service DetailsService) {
	router.GET("/places/:placeId", func(c *gin.Context) {
		details, err := service.Read(c.Request.Context(), c.Param("placeId"))
		if err != nil {
			writeDetailsError(c, err)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.JSON(http.StatusOK, detailsResponse(details))
	})
}

func detailsResponse(details places.PlaceDetails) detailsBody {
	body := detailsBody{
		Release: releaseBody{Version: details.Release.Version}, ID: details.ID, NameVI: details.NameVI, NameEN: details.NameEN,
		Type: placeTypeBody{Code: details.Type.Code, LabelVI: details.Type.LabelVI}, District: details.District,
		Address: details.Address, Description: details.Description,
		Location: locationBody{
			Latitude: details.Location.Latitude, Longitude: details.Location.Longitude, Precision: details.Location.Precision,
		},
		WeeklyHours:      weeklyHoursResponse(details.WeeklyHours),
		Images:           imagesResponse(details.Images),
		PricedOptions:    pricedOptionsResponse(details.PricedOptions),
		OpeningHoursNote: details.OpeningHoursNote, ListedVisitPriceVND: details.ListedVisitPriceVND, PriceLevel: details.PriceLevel,
		TypicalDurationMin: details.TypicalDurationMin,
		Sources:            make([]sourceBody, 0, len(details.Sources)), CheckedOn: details.CheckedOn,
	}
	for _, source := range details.Sources {
		body.Sources = append(body.Sources, sourceBody{URL: source.URL, Covers: append(make([]string, 0, len(source.Covers)), source.Covers...)})
	}
	return body
}

// pricedOptionsResponse writes the options in the order given; a place
// without any lists an empty array.
func pricedOptionsResponse(options []places.PricedOption) []pricedOptionBody {
	out := make([]pricedOptionBody, 0, len(options))
	for _, option := range options {
		out = append(out, pricedOptionBody{
			ID: option.ID, Name: option.Name, Kind: option.Kind, PriceVND: option.PriceVND, VisitChargeRelation: option.VisitChargeRelation,
		})
	}
	return out
}

// imagesResponse writes the images in the order given; a place without any
// lists an empty array.
func imagesResponse(images []places.PlaceImage) []placeImageBody {
	out := make([]placeImageBody, 0, len(images))
	for _, image := range images {
		out = append(out, placeImageBody{
			URL: image.URL, Author: image.Author, License: image.License, LicenseURL: image.LicenseURL, SourcePageURL: image.SourcePageURL,
		})
	}
	return out
}

// weeklyHoursResponse writes every weekday as a list, empty when closed. An
// overnight period keeps its closing time after 24:00.
func weeklyHoursResponse(week [7][]places.Period) weeklyHoursBody {
	day := func(periods []places.Period) []periodBody {
		out := make([]periodBody, 0, len(periods))
		for _, period := range periods {
			out = append(out, periodBody{Opens: clock(period.OpensAt), Closes: clock(period.ClosesAt)})
		}
		return out
	}
	return weeklyHoursBody{
		Mon: day(week[0]), Tue: day(week[1]), Wed: day(week[2]), Thu: day(week[3]), Fri: day(week[4]), Sat: day(week[5]), Sun: day(week[6]),
	}
}

// clock formats minutes after midnight as zero-padded HH:MM; hours can pass 24.
func clock(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

// writeDetailsError maps a details error to its documented problem response.
func writeDetailsError(c *gin.Context, err error) {
	if errors.Is(err, places.ErrPlaceNotFound) {
		httpapi.WriteProblemKind(c, http.StatusNotFound, "place-not-found",
			"Place not found", "This place is not in the current checked places.")
		return
	}
	writePlacesError(c, err)
}
