package placesapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// SearchService reads one page of the active release.
type SearchService interface {
	Search(ctx context.Context, query places.SearchQuery) (places.SearchPage, error)
}

type placeImageBody struct {
	URL           string  `json:"url"`
	Author        string  `json:"author"`
	License       string  `json:"license"`
	LicenseURL    *string `json:"licenseUrl"`
	SourcePageURL string  `json:"sourcePageUrl"`
}

type placeSummaryBody struct {
	ID           string          `json:"id"`
	NameVI       string          `json:"nameVi"`
	NameEN       *string         `json:"nameEn"`
	Type         placeTypeBody   `json:"type"`
	District     string          `json:"district"`
	PriceLevel   int             `json:"priceLevel"`
	PrimaryImage *placeImageBody `json:"primaryImage"`
}

type searchBody struct {
	Release    releaseBody        `json:"release"`
	Items      []placeSummaryBody `json:"items"`
	NextCursor *string            `json:"nextCursor"`
}

// registerSearch serves GET /places. Like every places route it applies no
// authentication and never reads the Authorization header.
func registerSearch(router *gin.Engine, service SearchService) {
	router.GET("/places", func(c *gin.Context) {
		page, err := service.Search(c.Request.Context(), readSearchQuery(c.Request.URL.RawQuery))
		if err != nil {
			writeSearchError(c, err)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.JSON(http.StatusOK, searchResponse(page))
	})
}

func searchResponse(page places.SearchPage) searchBody {
	body := searchBody{
		Release: releaseBody{Version: page.Release.Version}, Items: make([]placeSummaryBody, 0, len(page.Items)), NextCursor: page.NextCursor,
	}
	for _, item := range page.Items {
		summary := placeSummaryBody{
			ID: item.ID, NameVI: item.NameVI, NameEN: item.NameEN, Type: placeTypeBody{Code: item.Type.Code, LabelVI: item.Type.LabelVI},
			District: item.District, PriceLevel: item.PriceLevel,
		}
		if image := item.PrimaryImage; image != nil {
			summary.PrimaryImage = &placeImageBody{
				URL: image.URL, Author: image.Author, License: image.License, LicenseURL: image.LicenseURL, SourcePageURL: image.SourcePageURL,
			}
		}
		body.Items = append(body.Items, summary)
	}
	return body
}

type invalidParameterBody struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeSearchError maps a search error to its documented problem response.
func writeSearchError(c *gin.Context, err error) {
	var rejected *places.InvalidQueryError
	switch {
	case errors.As(err, &rejected):
		parameters := make([]invalidParameterBody, len(rejected.Parameters))
		for i, parameter := range rejected.Parameters {
			parameters[i] = invalidParameterBody{Name: parameter.Name, Code: parameter.Code, Message: parameter.Message}
		}
		httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
			"type": "urn:tripmind:problem:invalid-place-query", "title": "Search filters could not be accepted",
			"detail": "Correct the listed filters and try again.", "invalidParameters": parameters,
		})
	case errors.Is(err, places.ErrStaleCursor):
		httpapi.WriteProblemKind(c, http.StatusBadRequest, "stale-place-cursor",
			"These results are no longer available", "Search again to see the current places.")
	default:
		writePlacesError(c, err)
	}
}
