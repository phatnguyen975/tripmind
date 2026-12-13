package bootstrap

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/publishingapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type promotionMediaAdapter struct {
	store *media.PromotionStore
}

func (a promotionMediaAdapter) Upload(ctx context.Context, postID string, images []publishing.PromotionImageUpload) ([]publishing.UploadedPromotionImage, error) {
	pid, err := uuid.Parse(postID)
	if err != nil {
		return nil, err
	}
	inputs := make([]media.PromotionImageInput, len(images))
	for i, img := range images {
		inputs[i] = media.PromotionImageInput{
			ContentType: img.ContentType,
			Data:        img.Data,
		}
	}
	validated, err := media.ValidatePromotionImages(inputs)
	if err != nil {
		return nil, err
	}
	uploaded, err := a.store.UploadPromotionImages(ctx, pid, validated)
	if err != nil {
		return nil, err
	}
	out := make([]publishing.UploadedPromotionImage, len(uploaded))
	for i, u := range uploaded {
		out[i] = publishing.UploadedPromotionImage{
			ImageID:   u.ImageID.String(),
			URL:       u.URL,
			ObjectKey: u.ObjectKey,
		}
	}
	return out, nil
}

func (a promotionMediaAdapter) Delete(ctx context.Context, objectKeys []string) {
	a.store.DeleteObjects(ctx, objectKeys)
}

// registerPublishing binds the PostgreSQL publishing adapter and the member
// and business operations to the Moments, Reactions, and Promotions routes.
func registerPublishing(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings) {
	store := postgres.Publishing{Pool: pool}
	var promoMedia publishing.PromotionMediaStore
	if settings.r2Enabled {
		if promoStore, err := media.NewPromotionStore(settings.r2); err == nil {
			promoMedia = promotionMediaAdapter{store: promoStore}
		}
	}
	publishingapi.RegisterRoutes(router, publishingapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Publish:               publishing.MomentPublisher{Store: store},
		Edit:                  publishing.MomentEditor{Store: store},
		Withdraw:              publishing.MomentWithdrawer{Store: store},
		Read:                  publishing.PostReader{Store: store},
		Feed:                  publishing.FeedReader{Store: store},
		Like:                  publishing.PostLiker{Store: store},
		AddComment:            publishing.CommentAdder{Store: store},
		ListComments:          publishing.CommentLister{Store: store},
		DeleteComment:         publishing.CommentDeleter{Store: store},
		CreatePromotion:       publishing.PromotionCreator{Store: store, Media: promoMedia},
		ListPromotions:        publishing.PromotionLister{Store: store},
		GetPromotion:          publishing.PromotionReader{Store: store},
		EditPromotion:         publishing.PromotionEditor{Store: store, Media: promoMedia},
		WithdrawPromotion:     publishing.PromotionWithdrawer{Store: store},
		ListAdminPromotions:   publishing.NewAdminPromotionService(store),
		GetAdminPromotion:     publishing.NewAdminPromotionService(store),
		ApproveAdminPromotion: publishing.NewAdminPromotionService(store),
		RejectAdminPromotion:  publishing.NewAdminPromotionService(store),
		RemoveAdminPromotion:  publishing.NewAdminPromotionService(store),
	})
}
