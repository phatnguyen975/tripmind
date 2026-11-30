package dataimport

import "testing"

func TestImageEntriesPreserveSourceAndOrder(t *testing.T) {
	first := Image{File: "images/front.jpg", Page: "https://example.test/front", Author: "author", License: "CC0"}
	second := Image{File: "images/back.jpg"}
	entries := ImageEntries("city-r1", []Place{{ID: "p001"}, {ID: "p002", Images: []Image{first, second}}})
	if len(entries) != 2 || entries[0].Position != 1 || entries[1].Position != 2 ||
		entries[0].Source != first || entries[0].Key != "checked-data/city-r1/images/p002/front.jpg" {
		t.Fatal("expected images in snapshot order with their source metadata")
	}
}
