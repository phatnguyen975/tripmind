package publishingapi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// postBody is the documented post wire type.
type postBody struct {
	PostID       string               `json:"postId"`
	Kind         string               `json:"kind"`
	Revision     int64                `json:"revision"`
	Author       authorBody           `json:"author"`
	Content      json.RawMessage      `json:"content"`
	Images       []promotionImageWire `json:"images,omitempty"`
	PublishedAt  string               `json:"publishedAt"`
	EditedAt     *string              `json:"editedAt"`
	LikeCount    int64                `json:"likeCount"`
	CommentCount int64                `json:"commentCount"`
	Viewer       *viewerBody          `json:"viewer"`
}

type authorBody struct {
	DisplayName string  `json:"displayName"`
	AvatarURL   *string `json:"avatarUrl"`
}

type viewerBody struct {
	LikedByMe   bool `json:"likedByMe"`
	CanEdit     bool `json:"canEdit"`
	CanWithdraw bool `json:"canWithdraw"`
}

// postResponse maps a post to its wire type. Content is written exactly as it
// was accepted.
func postResponse(post publishing.Post) postBody {
	body := postBody{
		PostID: post.ID, Kind: post.Kind, Revision: post.Revision,
		Author:       authorBody{DisplayName: post.Author.DisplayName, AvatarURL: post.Author.AvatarURL},
		Content:      json.RawMessage(post.Content),
		PublishedAt:  formatTime(post.PublishedAt),
		LikeCount:    post.LikeCount,
		CommentCount: post.CommentCount,
	}
	if post.Kind == publishing.KindPromotion || len(post.Images) > 0 {
		body.Images = toPromotionImagesWire(post.Images)
	}
	if post.EditedAt != nil {
		edited := formatTime(*post.EditedAt)
		body.EditedAt = &edited
	}
	if post.Viewer != nil {
		body.Viewer = &viewerBody{LikedByMe: post.Viewer.LikedByMe, CanEdit: post.Viewer.CanEdit, CanWithdraw: post.Viewer.CanWithdraw}
	}
	return body
}

func formatTime(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

// contentMessage is the display text of a content field error.
func contentMessage(err publishing.FieldError) string {
	switch {
	case err.Code == publishing.CodeRequired:
		return "Write something to publish."
	case err.Code == publishing.CodeTooLong:
		return "Use at most 5,000 characters."
	case strings.HasSuffix(err.Pointer, "/href"):
		return "Use a link that starts with http:// or https://."
	default:
		return "Remove content that TripMind does not support."
	}
}
