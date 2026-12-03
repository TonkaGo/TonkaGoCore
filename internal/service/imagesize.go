package service

// Image dimension detection for uploads (pure Go, no dependencies): the
// supported formats are PNG, JPEG and GIF — the formats the thumbnail
// pipeline handles in v1.

import (
	"bytes"
	"encoding/binary"
)

// imageSize reads the width and height of an image buffer; nil for
// unsupported formats.
func imageSize(data []byte) (*int32, *int32) {
	switch {
	case len(data) >= 33 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G':
		width := int32(binary.BigEndian.Uint32(data[16:20]))
		height := int32(binary.BigEndian.Uint32(data[20:24]))
		return &width, &height

	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xD8:
		if width, height, ok := jpegSize(data); ok {
			return &width, &height
		}
		return nil, nil

	case len(data) >= 10 && bytes.Equal(data[0:6], []byte("GIF87a")) || len(data) >= 10 && bytes.Equal(data[0:6], []byte("GIF89a")):
		width := int32(binary.LittleEndian.Uint16(data[6:8]))
		height := int32(binary.LittleEndian.Uint16(data[8:10]))
		return &width, &height

	default:
		return nil, nil
	}
}

// jpegSize walks the segment markers of a JPEG buffer.
func jpegSize(data []byte) (int32, int32, bool) {
	index := 2
	for index+9 < len(data) {
		if data[index] != 0xFF {
			index++
			continue
		}
		marker := data[index+1]
		// Standalone markers without a length payload.
		if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD9) {
			index += 2
			continue
		}
		if index+4 > len(data) {
			return 0, 0, false
		}
		segmentLength := int(binary.BigEndian.Uint16(data[index+2 : index+4]))
		// SOF0..SOF15 except DHT (0xC4), JPG (0xC8) and DAC (0xCC).
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if index+9 > len(data) {
				return 0, 0, false
			}
			height := int32(binary.BigEndian.Uint16(data[index+5 : index+7]))
			width := int32(binary.BigEndian.Uint16(data[index+7 : index+9]))
			return width, height, true
		}
		index += 2 + segmentLength
	}
	return 0, 0, false
}
