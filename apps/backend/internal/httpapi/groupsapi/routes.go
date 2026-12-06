// Package groupsapi registers travel group HTTP routes and maps requests to
// group operations. It owns group wire types and request validation but no
// business rules.
package groupsapi

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const groupActorKey = "groupActor"

// GroupCreator creates a group with the actor as organizer.
type GroupCreator interface {
	Create(context.Context, groups.Actor, string) (groups.Group, error)
}

// GroupViewer returns a group to one of its members.
type GroupViewer interface {
	View(ctx context.Context, actor groups.Actor, groupID string) (groups.Group, error)
}

// TripParticipantsReader returns the eligible participants and current limits
// of a group trip to one of the group's members.
type TripParticipantsReader interface {
	Read(ctx context.Context, actor groups.Actor, groupID string) (groups.TripParticipants, error)
}

// GroupLister returns one page of the groups an actor belongs to.
type GroupLister interface {
	List(ctx context.Context, actor groups.Actor, query groups.ListQuery) (groups.GroupPage, error)
}

// GroupUpdater changes a group's name and budget on behalf of its organizer.
type GroupUpdater interface {
	Update(ctx context.Context, actor groups.Actor, groupID string, updates groups.GroupUpdates) (groups.Group, error)
}

// MyCapReplacer sets or clears the requesting member's own personal cap.
type MyCapReplacer interface {
	Replace(ctx context.Context, actor groups.Actor, groupID string, capVnd *int64) (groups.Limits, error)
}

// InvitationIssuer issues the group's invitation link on behalf of its
// organizer. expiresInDays nil asks for the default expiry.
type InvitationIssuer interface {
	Issue(ctx context.Context, actor groups.Actor, groupID string, expiresInDays *int) (groups.IssuedInvitation, error)
}

// InvitationStatusReader reports the group's link status to its organizer.
type InvitationStatusReader interface {
	Status(ctx context.Context, actor groups.Actor, groupID string) (groups.InvitationStatus, error)
}

// InvitationRevoker revokes the group's link on behalf of its organizer.
type InvitationRevoker interface {
	Revoke(ctx context.Context, actor groups.Actor, groupID string) error
}

// InvitationPreviewer shows an eligible member the group behind a token
// without changing membership or link state.
type InvitationPreviewer interface {
	Preview(ctx context.Context, actor groups.Actor, token string) (groups.InvitationGroupPreview, error)
}

// InvitationJoiner adds an eligible member to the group behind a token, or
// reports the membership they already have.
type InvitationJoiner interface {
	Join(ctx context.Context, actor groups.Actor, token string) (groups.JoinedGroup, error)
}

// Services supplies the group operations exposed by this package.
type Services struct {
	Authorization     accounts.Authorization
	Create            GroupCreator
	View              GroupViewer
	TripParticipants  TripParticipantsReader
	List              GroupLister
	Update            GroupUpdater
	MyCap             MyCapReplacer
	IssueInvitation   InvitationIssuer
	InvitationStatus  InvitationStatusReader
	RevokeInvitation  InvitationRevoker
	PreviewInvitation InvitationPreviewer
	AcceptInvitation  InvitationJoiner
}

// RegisterRoutes composes every group endpoint on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	registerCreateGroup(router, services.Authorization, services.Create)
	registerListGroups(router, services.Authorization, services.List)
	registerGetGroup(router, services.Authorization, services.View)
	registerGetTripParticipants(router, services.Authorization, services.TripParticipants)
	registerUpdateGroup(router, services.Authorization, services.Update)
	registerReplaceMyCap(router, services.Authorization, services.MyCap)
	registerIssueInvitation(router, services.Authorization, services.IssueInvitation)
	registerInvitationStatus(router, services.Authorization, services.InvitationStatus)
	registerRevokeInvitation(router, services.Authorization, services.RevokeInvitation)
	registerPreviewInvitation(router, services.Authorization, services.PreviewInvitation)
	registerAcceptInvitation(router, services.Authorization, services.AcceptInvitation)
}

// requireEligibleMember authenticates the request and admits only accounts the
// groups capability treats as eligible. The signed-in actor is kept for the
// handler; nothing in the request body can change it.
func requireEligibleMember(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := groups.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}
		if !groups.Eligible(actor) {
			return false
		}
		c.Set(groupActorKey, actor)
		return true
	})
}

func actorFromContext(c *gin.Context) (groups.Actor, bool) {
	value, ok := c.Get(groupActorKey)
	if !ok {
		return groups.Actor{}, false
	}
	actor, ok := value.(groups.Actor)
	return actor, ok
}
