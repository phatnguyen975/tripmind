package accountsapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/media"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	businessInvitationPreviewPath    = "/business-invitations/preview"
	businessInvitationActivationPath = "/business-invitations/activation"
	maxActivationMultipartBytes      = media.MaxBusinessAvatarBytes + 64*1024
)

// BusinessInvitationPreviewService inspects a business invitation token without consuming it.
type BusinessInvitationPreviewService interface {
	Preview(ctx context.Context, rawToken string) (accounts.BusinessInvitationPreview, error)
}

// BusinessAccountActivationService activates a pending business account and issues a session.
type BusinessAccountActivationService interface {
	Activate(ctx context.Context, input accounts.ActivateBusinessAccountInput) (accounts.Session, error)
}

type businessInvitationPreviewResponse struct {
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	ExpiresAt   string `json:"expiresAt"`
}

func registerBusinessInvitationActivation(
	router *gin.Engine,
	origin string,
	previewer BusinessInvitationPreviewService,
	activator BusinessAccountActivationService,
) {
	router.POST(businessInvitationPreviewPath, httpapi.AttemptLimit(20), func(c *gin.Context) {
		request, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		token, _ := request.NonEmptyString("token", 512, "Invitation token is required.")
		request.RejectUnknown("token")
		if request.WriteInvalidIfAny(c) {
			return
		}

		preview, err := previewer.Preview(c.Request.Context(), token)
		switch {
		case errors.Is(err, accounts.ErrBusinessInvitationExpired):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "business-invitation-expired", "Invitation link has expired", "This invitation link has expired. Ask an administrator to send a new invitation.")
		case errors.Is(err, accounts.ErrBusinessInvitationUnusable):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "business-invitation-unusable", "Invitation link cannot be used", "This invitation link is invalid or can no longer be used. Ask an administrator to send a new invitation.")
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, businessInvitationPreviewResponse{
				DisplayName: preview.DisplayName,
				Email:       preview.Email,
				ExpiresAt:   preview.ExpiresAt.UTC().Format(time.RFC3339),
			})
		}
	})

	router.POST(businessInvitationActivationPath, httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(10), func(c *gin.Context) {
		contentType := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
		if !strings.HasPrefix(contentType, "multipart/form-data") {
			httpapi.WriteProblemKind(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported request media type", "Send the request as multipart/form-data.")
			return
		}

		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxActivationMultipartBytes)
		if err := c.Request.ParseMultipartForm(media.MaxBusinessAvatarBytes); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				httpapi.WriteProblemKind(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Avatar image is too large", "Choose a JPEG, PNG, or WebP image of 2 MiB or smaller and try again.")
				return
			}
			httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-multipart", "Request body could not be read", "Submit the activation form as valid multipart/form-data.")
			return
		}
		if c.Request.MultipartForm != nil {
			defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
		}

		token := strings.TrimSpace(c.PostForm("token"))
		password := c.PostForm("password")
		var issues []httpapi.RequestFieldIssue
		if token == "" {
			issues = append(issues, httpapi.RequestFieldIssue{Pointer: "/token", Code: httpapi.FieldRequired, Message: "Invitation token is required."})
		}
		if password == "" {
			issues = append(issues, httpapi.RequestFieldIssue{Pointer: "/password", Code: httpapi.FieldRequired, Message: "Password is required."})
		}
		if len(issues) > 0 {
			httpapi.WriteInvalidInput(c, issues)
			return
		}

		input := accounts.ActivateBusinessAccountInput{
			Token:    token,
			Password: password,
		}

		if c.Request.MultipartForm != nil {
			if files := c.Request.MultipartForm.File["avatar"]; len(files) > 0 {
				fh := files[0]
				if fh.Size > media.MaxBusinessAvatarBytes {
					httpapi.WriteProblemKind(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Avatar image is too large", "Choose a JPEG, PNG, or WebP image of 2 MiB or smaller and try again.")
					return
				}
				f, err := fh.Open()
				if err != nil {
					httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-multipart", "Request body could not be read", "Submit the activation form as valid multipart/form-data.")
					return
				}
				data, readErr := io.ReadAll(io.LimitReader(f, media.MaxBusinessAvatarBytes+1))
				_ = f.Close()
				if readErr != nil {
					httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-multipart", "Request body could not be read", "Submit the activation form as valid multipart/form-data.")
					return
				}
				if len(data) > media.MaxBusinessAvatarBytes {
					httpapi.WriteProblemKind(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Avatar image is too large", "Choose a JPEG, PNG, or WebP image of 2 MiB or smaller and try again.")
					return
				}
				input.HasAvatar = true
				input.AvatarContentType = fh.Header.Get("Content-Type")
				input.AvatarData = data
			}
		}

		session, err := activator.Activate(c.Request.Context(), input)
		var valErr *accounts.BusinessInvitationValidationError
		switch {
		case errors.As(err, &valErr):
			fieldIssues := make([]httpapi.RequestFieldIssue, 0, len(valErr.Fields))
			for _, f := range valErr.Fields {
				fieldIssues = append(fieldIssues, httpapi.RequestFieldIssue{Pointer: f.Pointer, Code: f.Code, Message: f.Message})
			}
			httpapi.WriteInvalidInput(c, fieldIssues)
		case errors.Is(err, accounts.ErrBusinessAvatarTooLarge):
			httpapi.WriteProblemKind(c, http.StatusRequestEntityTooLarge, "payload-too-large", "Avatar image is too large", "Choose a JPEG, PNG, or WebP image of 2 MiB or smaller and try again.")
		case errors.Is(err, accounts.ErrBusinessAvatarInvalid):
			httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{Pointer: "/avatar", Code: httpapi.FieldInvalid, Message: "Upload a JPEG, PNG, or WebP image."}})
		case errors.Is(err, accounts.ErrBusinessAvatarUploadUnavailable):
			httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "avatar-upload-unavailable", "Avatar upload is temporarily unavailable", "Could not save your avatar right now. Try again shortly or activate without an avatar.")
		case errors.Is(err, accounts.ErrBusinessInvitationExpired):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "business-invitation-expired", "Invitation link has expired", "This invitation link has expired. Ask an administrator to send a new invitation.")
		case errors.Is(err, accounts.ErrBusinessInvitationUnusable):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "business-invitation-unusable", "Invitation link cannot be used", "This invitation link is invalid or can no longer be used. Ask an administrator to send a new invitation.")
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			writeSession(c, session, time.Now())
		}
	})
}
