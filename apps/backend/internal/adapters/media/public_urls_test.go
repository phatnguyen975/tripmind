package media

import "testing"

func TestPublicURLsDeriveImageURLsFromObjectKeys(t *testing.T) {
	for _, tt := range []struct{ base, key, want string }{
		{"https://media.example.test", "checked-data/hcm-r1/images/p001/1.jpg", "https://media.example.test/checked-data/hcm-r1/images/p001/1.jpg"},
		{"https://media.example.test/", "checked-data/hcm-r1/images/p001/1.jpg", "https://media.example.test/checked-data/hcm-r1/images/p001/1.jpg"},
		{"http://127.0.0.1:9000/media", "checked-data/hcm-r1/images/p001/a b.jpg", "http://127.0.0.1:9000/media/checked-data/hcm-r1/images/p001/a%20b.jpg"},
	} {
		urls, err := NewPublicURLs(tt.base)
		if err != nil {
			t.Fatal(err)
		}
		if got := urls.ImageURL(tt.key); got != tt.want {
			t.Fatalf("ImageURL(%q) with base %q = %q, want %q", tt.key, tt.base, got, tt.want)
		}
	}
}

func TestNewPublicURLsRejectsABaseThatIsNotAnAbsoluteURL(t *testing.T) {
	for _, base := range []string{"", "media.example.test", "/media", "://"} {
		if _, err := NewPublicURLs(base); err == nil {
			t.Fatalf("NewPublicURLs(%q) accepted a base that is not an absolute URL", base)
		}
	}
}
