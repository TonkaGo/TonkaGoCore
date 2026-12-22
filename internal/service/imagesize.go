package service

import "github.com/TonkaGo/TonkaGoCore/internal/imaging"

var uploadTypes = map[string]string{
	"jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png", "gif": "image/gif", "webp": "image/webp", "pdf": "application/pdf",
}

// Bound the header scan to the upload prefix before writing any file.
func uploadImageSize(head []byte, mediaType string) (*int32, *int32, error) {
	switch mediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		w, h, err := imaging.DecodeDimensions(head)
		if err != nil {
			return nil, nil, &ValidationError{Message: "Ungültiger Bildkopf oder unzulässige Bildgröße.", Fields: map[string][]string{"file": {"invalid"}}}
		}
		width, height := int32(w), int32(h)
		return &width, &height, nil
	}
	return nil, nil, nil
}
