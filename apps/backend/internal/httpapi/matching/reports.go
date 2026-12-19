package matchingapi

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

var idempotencyKeyRegexp = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func registerReportRoutes(router *gin.Engine, auth accounts.Authorization, svc ReportSubmitter) {
	router.POST(reportsPath, requireActiveMember(auth), handleSubmitReport(svc))
}

func handleSubmitReport(svc ReportSubmitter) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}

		// Step 2 (after auth/role): consent check before framing/body validation per contract.
		if err := svc.EnsureConsent(c.Request.Context(), actor); err != nil {
			writeMatchingError(c, err)
			return
		}

		obj, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}

		key := c.GetHeader("Idempotency-Key")
		if !idempotencyKeyRegexp.MatchString(key) {
			httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-idempotency-key",
				"A valid Idempotency-Key is required",
				"Send an Idempotency-Key of 16 to 128 letters, digits, hyphens, or underscores.")
			return
		}

		obj.RejectUnknown("reportedMemberId", "reason")
		reportedMemberID, okID := obj.InvalidString("reportedMemberId", 64, "Provide a valid UUID for reportedMemberId.")
		if okID {
			parsed, err := uuid.Parse(reportedMemberID)
			if err != nil {
				obj.AddIssue("/reportedMemberId", httpapi.FieldInvalid, "Provide a valid UUID for reportedMemberId.")
			} else if parsed.String() == actor.AccountID {
				obj.AddIssue("/reportedMemberId", httpapi.FieldInvalid, "You cannot report your own account.")
			}
		}

		reason, okReason := obj.NonEmptyString("reason", 2000, "Enter a nonblank reason of at most 500 characters.")
		trimmedReason := strings.TrimSpace(reason)
		if okReason {
			reasonLen := utf8.RuneCountInString(trimmedReason)
			if reasonLen < 1 || reasonLen > 500 {
				obj.AddIssue("/reason", httpapi.FieldInvalid, "Enter a nonblank reason of at most 500 characters.")
			}
		}

		if obj.WriteInvalidIfAny(c) {
			return
		}

		res, err := svc.Submit(c.Request.Context(), actor, matching.SubmitReportInput{
			IdempotencyKey:   key,
			ReportedMemberID: reportedMemberID,
			Reason:           trimmedReason,
		})
		if err != nil {
			writeMatchingErrorWithPointer(c, err, "/reportedMemberId", "You cannot report your own account.", "Provide valid report fields.")
			return
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(status, memberReportBody(res.Report))
	}
}
