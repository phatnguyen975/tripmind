package placesapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

const visitedPlacesPath = "/visited-places"

// VisitedPlaceLister returns one page of the actor's visited places.
type VisitedPlaceLister interface {
	List(ctx context.Context, actor places.Actor, query places.ListQuery) (places.VisitedPage, error)
}

type myRatingBody struct {
	Stars   int    `json:"stars"`
	RatedAt string `json:"ratedAt"`
}

type visitedPlaceBody struct {
	ID              string        `json:"id"`
	NameVI          string        `json:"nameVi"`
	NameEN          *string       `json:"nameEn"`
	Location        locationBody  `json:"location"`
	VisitCount      int           `json:"visitCount"`
	LastCheckedInAt string        `json:"lastCheckedInAt"`
	MyRating        *myRatingBody `json:"myRating"`
	Available       bool          `json:"available"`
}

// visitedPageBody is the contract's visited list page. `nextCursor` is always
// present, null on the last page.
type visitedPageBody struct {
	Items      []visitedPlaceBody `json:"items"`
	NextCursor *string            `json:"nextCursor"`
}

func visitedPageResponse(page places.VisitedPage) visitedPageBody {
	body := visitedPageBody{Items: make([]visitedPlaceBody, len(page.Items))}
	for i, item := range page.Items {
		body.Items[i] = visitedPlaceBody{
			ID: item.ID, NameVI: item.NameVI, NameEN: item.NameEN,
			Location: locationBody{
				Latitude: item.Location.Latitude, Longitude: item.Location.Longitude, Precision: item.Location.Precision,
			},
			VisitCount: item.VisitCount, LastCheckedInAt: item.LastCheckedInAt.UTC().Format(time.RFC3339Nano),
			Available: item.Available,
		}
		if item.Rating != nil {
			body.Items[i].MyRating = &myRatingBody{Stars: item.Rating.Stars, RatedAt: item.Rating.RatedAt.UTC().Format(time.RFC3339Nano)}
		}
	}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return body
}

// registerListVisitedPlaces serves GET /visited-places. The list needs no active
// release: places outside it are listed as unavailable.
func registerListVisitedPlaces(router *gin.Engine, auth accounts.Authorization, lister VisitedPlaceLister) {
	router.GET(visitedPlacesPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, rejected := readListQuery(c.Request.URL.RawQuery)
		if len(rejected) > 0 {
			writeInvalidListQuery(c, rejected)
			return
		}
		page, err := lister.List(c.Request.Context(), actor, query)
		if err != nil {
			writeActivityError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, visitedPageResponse(page))
	})
}
