package placesapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

const (
	activityActorKey = "placeActivityActor"
	savedPlacesPath  = "/saved-places"
	savedPlacePath   = "/saved-places/:placeId"
)

// SavedPlaceSaver adds a place of the active release to the actor's want-to-go
// list.
type SavedPlaceSaver interface {
	Save(ctx context.Context, actor places.Actor, placeID string) (places.SaveResult, error)
}

// SavedPlaceRemover removes a place from the actor's want-to-go list.
type SavedPlaceRemover interface {
	Remove(ctx context.Context, actor places.Actor, placeID string) error
}

// SavedPlaceLister returns one page of the actor's want-to-go list.
type SavedPlaceLister interface {
	List(ctx context.Context, actor places.Actor, query places.ListQuery) (places.SavedPage, error)
}

// ActivityServices supplies the Place Activity operations. Unlike public
// discovery, every route requires an active member.
type ActivityServices struct {
	Authorization accounts.Authorization
	Save          SavedPlaceSaver
	Remove        SavedPlaceRemover
	List          SavedPlaceLister
	CheckIn       PlaceCheckInRecorder
	Visited       VisitedPlaceLister
	Rate          PlaceRaterService
	MyActivity    PlaceActivityReaderService
}

// RegisterActivityRoutes composes the Place Activity endpoints on the shared
// router.
func RegisterActivityRoutes(router *gin.Engine, services ActivityServices) {
	registerSavePlace(router, services.Authorization, services.Save)
	registerRemoveSavedPlace(router, services.Authorization, services.Remove)
	registerListSavedPlaces(router, services.Authorization, services.List)
	registerCheckIn(router, services.Authorization, services.CheckIn)
	registerListVisitedPlaces(router, services.Authorization, services.Visited)
	registerRatePlace(router, services.Authorization, services.Rate)
	registerMyActivity(router, services.Authorization, services.MyActivity)
}

// requireEligibleMember authenticates the request and admits only accounts the
// places capability treats as eligible. The signed-in actor is kept for the
// handler; nothing in the request can change it.
func requireEligibleMember(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := places.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}
		if !places.EligibleMember(actor) {
			return false
		}
		c.Set(activityActorKey, actor)
		return true
	})
}

func activityActor(c *gin.Context) (places.Actor, bool) {
	value, ok := c.Get(activityActorKey)
	if !ok {
		return places.Actor{}, false
	}
	actor, ok := value.(places.Actor)
	return actor, ok
}

type savedPlaceBody struct {
	ID           string          `json:"id"`
	NameVI       string          `json:"nameVi"`
	NameEN       *string         `json:"nameEn"`
	Type         placeTypeBody   `json:"type"`
	District     string          `json:"district"`
	PrimaryImage *placeImageBody `json:"primaryImage"`
	SavedAt      string          `json:"savedAt"`
	Available    bool            `json:"available"`
}

func savedPlaceResponse(place places.SavedPlace) savedPlaceBody {
	body := savedPlaceBody{
		ID: place.ID, NameVI: place.NameVI, NameEN: place.NameEN,
		Type: placeTypeBody{Code: place.Type.Code, LabelVI: place.Type.LabelVI}, District: place.District,
		SavedAt: place.SavedAt.UTC().Format(time.RFC3339Nano), Available: place.Available,
	}
	if place.PrimaryImage != nil {
		image := placeImageBody{
			URL: place.PrimaryImage.URL, Author: place.PrimaryImage.Author, License: place.PrimaryImage.License,
			LicenseURL: place.PrimaryImage.LicenseURL, SourcePageURL: place.PrimaryImage.SourcePageURL,
		}
		body.PrimaryImage = &image
	}
	return body
}

// registerSavePlace serves PUT /saved-places/{placeId}: 201 when the place is
// added, 200 with the unchanged entry when it was already saved.
func registerSavePlace(router *gin.Engine, auth accounts.Authorization, saver SavedPlaceSaver) {
	router.PUT(savedPlacePath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		result, err := saver.Save(c.Request.Context(), actor, c.Param("placeId"))
		if err != nil {
			writeActivityError(c, err)
			return
		}
		status := http.StatusOK
		if result.Created {
			status = http.StatusCreated
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(status, savedPlaceResponse(result.Place))
	})
}

// writeActivityError maps an activity error to its documented problem.
func writeActivityError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, places.ErrAccessDenied):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
	case errors.Is(err, places.ErrPlaceNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "place-not-found", "Place not found", "This place is not in the current checked places.")
	case errors.Is(err, places.ErrUnavailable):
		httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "places-unavailable", "Places are temporarily unavailable", "Try again later.")
	case errors.Is(err, places.ErrCheckInRequired):
		httpapi.WriteProblemKind(c, http.StatusConflict, "check-in-required", "Check in before rating", "Check in at this place before you rate it.")
	case errors.Is(err, places.ErrInvalidRating):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/stars", Code: httpapi.FieldInvalid, Message: "Choose a whole number of stars from 1 to 5.",
		}})
	default:
		slog.Error("place activity request failed", "error", err)
		httpapi.WriteInternalError(c)
	}
}

// registerRemoveSavedPlace serves DELETE /saved-places/{placeId}: 204 whether
// or not the place was saved, whatever the release.
func registerRemoveSavedPlace(router *gin.Engine, auth accounts.Authorization, remover SavedPlaceRemover) {
	router.DELETE(savedPlacePath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		if err := remover.Remove(c.Request.Context(), actor, c.Param("placeId")); err != nil {
			writeActivityError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	})
}
