package httpapi

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	defaultAPIVersion = "0.1.0"
	devRevision       = "dev"
)

var semverPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// apiVersion, buildRevision and buildTime are populated at build time via -ldflags:
//
//	-X github.com/phatnguyen975/tripmind/backend/internal/httpapi.apiVersion=<major.minor.patch>
//	-X github.com/phatnguyen975/tripmind/backend/internal/httpapi.buildRevision=<40-char-sha>
//	-X github.com/phatnguyen975/tripmind/backend/internal/httpapi.buildTime=<rfc3339-utc>
var (
	apiVersion    = defaultAPIVersion
	buildRevision = devRevision
	buildTime     = ""
)

// hostRevision is the commit the host says it deployed. It is used when the
// build command does not inject buildRevision. Render deploys on its own only
// when a push changes apps/backend, so this can be older than main.
var hostRevision string

// SetHostRevision sets the commit reported by the host. Call it at startup,
// before anything reads the revision.
func SetHostRevision(revision string) {
	hostRevision = revision
}

// BuildInfo holds process-level release metadata returned by GET /version.
type BuildInfo struct {
	APIVersion    string  `json:"apiVersion"`
	Revision      string  `json:"revision"`
	ShortRevision string  `json:"shortRevision"`
	BuiltAt       *string `json:"builtAt"`
}

func resolveBuildInfo(rawAPIVersion, rawRevision, rawBuiltAt string) BuildInfo {
	api := defaultAPIVersion
	if trimmedAPI := strings.TrimSpace(rawAPIVersion); semverPattern.MatchString(trimmedAPI) {
		api = trimmedAPI
	}

	rev := devRevision
	short := devRevision
	if isLowerHexSHA40(rawRevision) {
		rev = rawRevision
		short = rawRevision[:8]
	}

	var builtAt *string
	trimmed := strings.TrimSpace(rawBuiltAt)
	if trimmed != "" && strings.HasSuffix(trimmed, "Z") {
		if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
			formatted := parsed.UTC().Format(time.RFC3339)
			builtAt = &formatted
		}
	}

	return BuildInfo{
		APIVersion:    api,
		Revision:      rev,
		ShortRevision: short,
		BuiltAt:       builtAt,
	}
}

func isLowerHexSHA40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLowerHex := c >= 'a' && c <= 'f'
		if !isDigit && !isLowerHex {
			return false
		}
	}
	return true
}

func version(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, currentBuildInfo())
}

// BuildRevision returns the revision that GET /version reports.
func BuildRevision() string {
	return currentBuildInfo().Revision
}

func currentBuildInfo() BuildInfo {
	revision := buildRevision
	if !isLowerHexSHA40(revision) {
		revision = hostRevision
	}
	return resolveBuildInfo(apiVersion, revision, buildTime)
}
