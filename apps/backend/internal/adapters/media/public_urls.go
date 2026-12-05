package media

import (
	"errors"
	"net/url"
)

// PublicURLs derives the public URL of a published image from its
// release-scoped object key and the public base URL of the media service.
type PublicURLs struct {
	base *url.URL
}

// NewPublicURLs validates the public base URL, such as R2_PUBLIC_BASE_URL.
func NewPublicURLs(base string) (PublicURLs, error) {
	parsed, err := url.Parse(base)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" {
		return PublicURLs{}, errors.New("the public media base URL must be an absolute URL")
	}
	return PublicURLs{base: parsed}, nil
}

// ImageURL returns the public URL of the object with the given key.
func (p PublicURLs) ImageURL(objectKey string) string {
	return p.base.JoinPath(objectKey).String()
}
