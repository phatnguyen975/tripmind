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

const myActivityPath = "/places/:placeId/my-activity"

// PlaceActivityReaderService reads the actor's own activity for a place.
type PlaceActivityReaderService interface {
	Read(ctx context.Context, actor places.Actor, placeID string) (places.PlaceActivity, error)
}

type myActivityBody struct {
	PlaceID         string        `json:"placeId"`
	Available       bool          `json:"available"`
	SavedAt         *string       `json:"savedAt"`
	VisitCount      int           `json:"visitCount"`
	LastCheckedInAt *string       `json:"lastCheckedInAt"`
	CheckedInToday  bool          `json:"checkedInToday"`
	MyRating        *myRatingBody `json:"myRating"`
	CanRate         bool          `json:"canRate"`
}

// registerMyActivity serves GET /places/{placeId}/my-activity.
func registerMyActivity(router *gin.Engine, auth accounts.Authorization, reader PlaceActivityReaderService) {
	router.GET(myActivityPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		activity, err := reader.Read(c.Request.Context(), actor, c.Param("placeId"))
		if err != nil {
			writeActivityError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, myActivityResponse(activity))
	})
}

func myActivityResponse(activity places.PlaceActivity) myActivityBody {
	body := myActivityBody{
		PlaceID:        activity.PlaceID,
		Available:      activity.Available,
		VisitCount:     activity.VisitCount,
		CheckedInToday: activity.CheckedInToday,
		CanRate:        activity.CanRate,
	}
	if activity.SavedAt != nil {
		formatted := activity.SavedAt.UTC().Format(time.RFC3339Nano)
		body.SavedAt = &formatted
	}
	if activity.LastCheckedInAt != nil {
		formatted := activity.LastCheckedInAt.UTC().Format(time.RFC3339Nano)
		body.LastCheckedInAt = &formatted
	}
	if activity.MyRating != nil {
		body.MyRating = &myRatingBody{
			Stars:   activity.MyRating.Stars,
			RatedAt: activity.MyRating.RatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	return body
}
