// Package publishingapi registers the Moments and Reactions HTTP routes and
// maps requests to publishing operations. It owns the publishing wire types
// and request validation but no business rules.
package publishingapi

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

const (
	publishingActorKey = "publishingActor"
	momentsPath        = "/moments"
	postsPath          = "/posts"
)

// MomentPublisher publishes a moment for an active member.
type MomentPublisher interface {
	Publish(ctx context.Context, actor publishing.Actor, request publishing.PublishRequest) (publishing.PublishOutcome, error)
}

// MomentEditor adds a revision to the requester's moment.
type MomentEditor interface {
	Edit(ctx context.Context, actor publishing.Actor, request publishing.EditRequest) (publishing.Post, error)
}

// MomentWithdrawer withdraws the requester's moment.
type MomentWithdrawer interface {
	Withdraw(ctx context.Context, actor publishing.Actor, postID string) error
}

// PostReader reads one visible post. viewer is nil for a signed-out reader.
type PostReader interface {
	Read(ctx context.Context, postID string, viewer *publishing.Actor) (publishing.Post, error)
}

// FeedLister pages through the visible posts. viewer is nil for a signed-out
// reader.
type FeedLister interface {
	List(ctx context.Context, viewer *publishing.Actor, query publishing.FeedQuery) (publishing.FeedPage, error)
}

// PostLiker adds or removes the requester's like on a visible post.
type PostLiker interface {
	Like(ctx context.Context, actor publishing.Actor, postID string) (publishing.LikeState, error)
	Unlike(ctx context.Context, actor publishing.Actor, postID string) (publishing.LikeState, error)
}

// CommentAdder adds a plain-text comment to a visible post.
type CommentAdder interface {
	Add(ctx context.Context, actor publishing.Actor, req publishing.AddCommentRequest) (publishing.AddCommentOutcome, error)
}

// CommentLister pages through the visible comments of a visible post.
type CommentLister interface {
	List(ctx context.Context, viewer *publishing.Actor, query publishing.CommentListQuery) (publishing.CommentPage, error)
}

// CommentDeleter deletes the requester's own comment.
type CommentDeleter interface {
	Delete(ctx context.Context, actor publishing.Actor, postID, commentID string) error
}

// Services supplies the publishing operations exposed by this package. An
// operation that is not supplied has no route.
type Services struct {
	Authorization         accounts.Authorization
	Publish               MomentPublisher
	Edit                  MomentEditor
	Withdraw              MomentWithdrawer
	Read                  PostReader
	Feed                  FeedLister
	Like                  PostLiker
	AddComment            CommentAdder
	ListComments          CommentLister
	DeleteComment         CommentDeleter
	CreatePromotion       PromotionCreator
	ListPromotions        PromotionLister
	GetPromotion          PromotionReader
	EditPromotion         PromotionEditor
	WithdrawPromotion     PromotionWithdrawer
	ListAdminPromotions   AdminPromotionLister
	GetAdminPromotion     AdminPromotionReader
	ApproveAdminPromotion AdminPromotionApprover
	RejectAdminPromotion  AdminPromotionRejecter
	RemoveAdminPromotion  AdminPromotionRemover
}

// RegisterRoutes composes the publishing endpoints on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	if services.Publish != nil {
		registerPublishMoment(router, services.Authorization, services.Publish)
	}
	if services.Edit != nil {
		registerEditMoment(router, services.Authorization, services.Edit)
	}
	if services.Withdraw != nil {
		registerWithdrawMoment(router, services.Authorization, services.Withdraw)
	}
	if services.Read != nil {
		registerGetPost(router, services.Authorization, services.Read)
	}
	if services.Feed != nil {
		registerListPosts(router, services.Authorization, services.Feed)
	}
	if services.Like != nil {
		registerLikePost(router, services.Authorization, services.Like)
	}
	if services.AddComment != nil {
		registerAddComment(router, services.Authorization, services.AddComment)
	}
	if services.ListComments != nil {
		registerListComments(router, services.Authorization, services.ListComments)
	}
	if services.DeleteComment != nil {
		registerDeleteComment(router, services.Authorization, services.DeleteComment)
	}
	if services.CreatePromotion != nil {
		registerCreatePromotion(router, services.Authorization, services.CreatePromotion)
	}
	if services.ListPromotions != nil {
		registerListPromotions(router, services.Authorization, services.ListPromotions)
	}
	if services.GetPromotion != nil {
		registerGetPromotion(router, services.Authorization, services.GetPromotion)
	}
	if services.EditPromotion != nil {
		registerEditPromotion(router, services.Authorization, services.EditPromotion)
	}
	if services.WithdrawPromotion != nil {
		registerWithdrawPromotion(router, services.Authorization, services.WithdrawPromotion)
	}
	if services.ListAdminPromotions != nil {
		registerListAdminPromotions(router, services.Authorization, services.ListAdminPromotions)
	}
	if services.GetAdminPromotion != nil {
		registerGetAdminPromotion(router, services.Authorization, services.GetAdminPromotion)
	}
	if services.ApproveAdminPromotion != nil {
		registerApproveAdminPromotion(router, services.Authorization, services.ApproveAdminPromotion)
	}
	if services.RejectAdminPromotion != nil {
		registerRejectAdminPromotion(router, services.Authorization, services.RejectAdminPromotion)
	}
	if services.RemoveAdminPromotion != nil {
		registerRemoveAdminPromotion(router, services.Authorization, services.RemoveAdminPromotion)
	}
}

// requireActiveMember authenticates the request and admits only active member
// accounts, before the body, the key or any moment is read. The signed-in actor
// is kept for the handler; nothing in the request body can change it.
func requireActiveMember(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := publishing.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}
		if !publishing.Eligible(actor) {
			return false
		}
		c.Set(publishingActorKey, actor)
		return true
	})
}

// requireActiveAccount authenticates the request and admits any active account
// regardless of role (member, business or admin).
func requireActiveAccount(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := publishing.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}
		if !publishing.Active(actor) {
			return false
		}
		c.Set(publishingActorKey, actor)
		return true
	})
}

func actorFromContext(c *gin.Context) (publishing.Actor, bool) {
	value, ok := c.Get(publishingActorKey)
	if !ok {
		return publishing.Actor{}, false
	}
	actor, ok := value.(publishing.Actor)
	return actor, ok
}
