package placesapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// FilterOptionsService reads the filter values of the active release.
type FilterOptionsService interface {
	Read(ctx context.Context) (places.FilterOptions, error)
}

type releaseBody struct {
	Version string `json:"version"`
}

type placeTypeBody struct {
	Code    string `json:"code"`
	LabelVI string `json:"labelVi"`
}

type filterOptionsBody struct {
	Release     releaseBody     `json:"release"`
	Types       []placeTypeBody `json:"types"`
	Districts   []string        `json:"districts"`
	PriceLevels []int           `json:"priceLevels"`
}

// registerFilterOptions serves GET /place-filter-options. The route applies no
// authentication: an Authorization header is never read, so it can neither
// change nor reject the response.
func registerFilterOptions(router *gin.Engine, service FilterOptionsService) {
	router.GET("/place-filter-options", func(c *gin.Context) {
		options, err := service.Read(c.Request.Context())
		if err != nil {
			writePlacesError(c, err)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.JSON(http.StatusOK, filterOptionsResponse(options))
	})
}

func filterOptionsResponse(options places.FilterOptions) filterOptionsBody {
	body := filterOptionsBody{
		Release:     releaseBody{Version: options.Release.Version},
		Types:       make([]placeTypeBody, 0, len(options.Types)),
		Districts:   append(make([]string, 0, len(options.Districts)), options.Districts...),
		PriceLevels: append(make([]int, 0, len(options.PriceLevels)), options.PriceLevels...),
	}
	for _, placeType := range options.Types {
		body.Types = append(body.Types, placeTypeBody{Code: placeType.Code, LabelVI: placeType.LabelVI})
	}
	return body
}

// writePlacesError maps a places error to its documented problem response.
func writePlacesError(c *gin.Context, err error) {
	if errors.Is(err, places.ErrUnavailable) {
		httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "places-unavailable",
			"Places are temporarily unavailable", "Try again later.")
		return
	}
	slog.Error("places request failed", "error", err)
	httpapi.WriteInternalError(c)
}
