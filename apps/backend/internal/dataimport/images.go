package dataimport

import (
	"path"
)

type StoredImage struct {
	PlaceID     string
	Position    int16
	Key, SHA256 string
	Source      Image
}

func ImageEntries(version string, places []Place) []StoredImage {
	entries := make([]StoredImage, 0)
	for _, p := range places {
		for i, image := range p.Images {
			entries = append(entries, StoredImage{PlaceID: p.ID, Position: int16(i + 1),
				Key: path.Join("checked-data", version, "images", p.ID, path.Base(image.File)), Source: image})
		}
	}
	return entries
}
