package placesapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

const myRatingPath = "/places/:placeId/my-rating"

// PlaceRaterService sets or replaces the actor's rating of a place.
type PlaceRaterService interface {
	Rate(ctx context.Context, actor places.Actor, placeID string, input places.RateInput) (places.MyRating, error)
}

type ratingInputError struct {
	req *httpapi.RequestObject
}

func (ratingInputError) Error() string { return "invalid rating request" }

// registerRatePlace serves PUT /places/{placeId}/my-rating. Transport framing
// (415, 400 invalid-json) runs at the HTTP boundary after auth; field-level
// validation (422 invalid-input) is deferred to PlaceRater.Rate so 503 and 404
// take precedence per the contract check order.
func registerRatePlace(router *gin.Engine, auth accounts.Authorization, rater PlaceRaterService) {
	router.PUT(myRatingPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		req, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		input := parseRateInput(req)
		rating, err := rater.Rate(c.Request.Context(), actor, c.Param("placeId"), input)
		if err != nil {
			var invalid ratingInputError
			if errors.As(err, &invalid) {
				invalid.req.WriteInvalidIfAny(c)
				return
			}
			writeActivityError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, myRatingBody{
			Stars:   rating.Stars,
			RatedAt: rating.RatedAt.UTC().Format(time.RFC3339Nano),
		})
	})
}

func parseRateInput(req *httpapi.RequestObject) places.RateInput {
	// ReadRequestObject already recorded a root issue when the JSON value was
	// not an object; only validate object fields when it is an object.
	if !req.HasIssues() {
		req.RejectUnknown("stars")
		stars, ok := parseStarsField(req)
		if !req.HasIssues() && ok {
			return places.RateInput{Stars: stars}
		}
	}
	return places.RateInput{InputError: ratingInputError{req: req}}
}

func parseStarsField(req *httpapi.RequestObject) (int, bool) {
	raw, exists := req.Raw("stars")
	if !exists {
		req.AddIssue("/stars", httpapi.FieldRequired, "Choose a whole number of stars from 1 to 5.")
		return 0, false
	}
	if string(raw) == "null" {
		req.AddIssue("/stars", httpapi.FieldInvalid, "Choose a whole number of stars from 1 to 5.")
		return 0, false
	}
	var stars int
	if json.Unmarshal(raw, &stars) != nil || stars < places.MinRatingStars || stars > places.MaxRatingStars {
		req.AddIssue("/stars", httpapi.FieldInvalid, "Choose a whole number of stars from 1 to 5.")
		return 0, false
	}
	return stars, true
}
