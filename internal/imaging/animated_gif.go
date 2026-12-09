package imaging

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/png"
)

func processAnimatedGIF(ctx context.Context, data []byte, op Operation, width, height int) ([]byte, error) {
	if len(data) < 6 || (string(data[:6]) != "GIF87a" && string(data[:6]) != "GIF89a") {
		return nil, nil
	}
	count, err := countGIFFrames(data)
	if err != nil {
		return nil, fmt.Errorf("inspect gif: %w", err)
	}
	if count < 2 {
		return nil, nil
	}
	if count > 200 || int64(width)*int64(height)*int64(count) > 80_000_000 {
		return nil, fmt.Errorf("animated gif exceeds processing limits")
	}
	source, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode animated gif: %w", err)
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	result := &gif.GIF{LoopCount: source.LoopCount, Delay: append([]int(nil), source.Delay...)}
	colors := append(color.Palette{color.NRGBA{}}, palette.Plan9...)
	if len(colors) > 256 {
		colors = colors[:256]
	}
	var resultBounds image.Rectangle
	for index, frame := range source.Image {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("process animated gif: %w", err)
		}
		var before *image.NRGBA
		disposal := byte(0)
		if index < len(source.Disposal) {
			disposal = source.Disposal[index]
		}
		if disposal == gif.DisposalPrevious {
			before = image.NewNRGBA(canvas.Bounds())
			draw.Draw(before, before.Bounds(), canvas, image.Point{}, draw.Src)
		}
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		var input bytes.Buffer
		if err := png.Encode(&input, canvas); err != nil {
			return nil, fmt.Errorf("encode gif frame: %w", err)
		}
		frameOp := op
		frameOp.Format = "png"
		frameOp.PreserveMetadata = false
		frameOp.PreserveColor = false
		frameOp.PreserveAnimation = false
		processed, err := ProcessContext(ctx, input.Bytes(), frameOp)
		if err != nil {
			return nil, fmt.Errorf("process gif frame %d: %w", index, err)
		}
		rendered, err := png.Decode(bytes.NewReader(processed))
		if err != nil {
			return nil, fmt.Errorf("decode processed gif frame: %w", err)
		}
		if index == 0 {
			resultBounds = rendered.Bounds()
			if int64(resultBounds.Dx())*int64(resultBounds.Dy())*int64(count) > 80_000_000 {
				return nil, fmt.Errorf("output animated gif exceeds processing limits")
			}
			result.Config = image.Config{Width: resultBounds.Dx(), Height: resultBounds.Dy(), ColorModel: colors}
		} else if rendered.Bounds() != resultBounds {
			return nil, fmt.Errorf("gif transformations produce inconsistent frame sizes")
		}
		out := image.NewPaletted(resultBounds, colors)
		draw.FloydSteinberg.Draw(out, resultBounds, rendered, resultBounds.Min)
		result.Image = append(result.Image, out)
		result.Disposal = append(result.Disposal, gif.DisposalBackground)
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			draw.Draw(canvas, canvas.Bounds(), before, image.Point{}, draw.Src)
		}
	}
	var output bytes.Buffer
	if err := gif.EncodeAll(&output, result); err != nil {
		return nil, fmt.Errorf("encode animated gif: %w", err)
	}
	return output.Bytes(), nil
}

func countGIFFrames(data []byte) (int, error) {
	if len(data) < 13 {
		return 0, fmt.Errorf("truncated gif header")
	}
	canvasWidth := int(binary.LittleEndian.Uint16(data[6:8]))
	canvasHeight := int(binary.LittleEndian.Uint16(data[8:10]))
	if err := validThumbnailDimensions(canvasWidth, canvasHeight); err != nil {
		return 0, fmt.Errorf("invalid gif canvas: %w", err)
	}
	offset := 13
	if data[10]&0x80 != 0 {
		offset += 3 * (1 << ((data[10] & 7) + 1))
	}
	count := 0
	for offset < len(data) {
		marker := data[offset]
		offset++
		switch marker {
		case 0x3b:
			return count, nil
		case 0x21:
			if offset >= len(data) {
				return 0, fmt.Errorf("truncated gif extension")
			}
			offset++
		case 0x2c:
			if offset+9 > len(data) {
				return 0, fmt.Errorf("truncated gif frame")
			}
			x := int(binary.LittleEndian.Uint16(data[offset : offset+2]))
			y := int(binary.LittleEndian.Uint16(data[offset+2 : offset+4]))
			w := int(binary.LittleEndian.Uint16(data[offset+4 : offset+6]))
			h := int(binary.LittleEndian.Uint16(data[offset+6 : offset+8]))
			if w == 0 || h == 0 || x+w > canvasWidth || y+h > canvasHeight {
				return 0, fmt.Errorf("invalid gif frame size")
			}
			flags := data[offset+8]
			offset += 9
			if flags&0x80 != 0 {
				offset += 3 * (1 << ((flags & 7) + 1))
			}
			if offset >= len(data) {
				return 0, fmt.Errorf("truncated gif image data")
			}
			offset++
			count++
			if count > 200 || int64(canvasWidth)*int64(canvasHeight)*int64(count) > 80_000_000 {
				return 0, fmt.Errorf("animated gif exceeds processing limits")
			}
		default:
			return 0, fmt.Errorf("invalid gif block")
		}
		for {
			if offset >= len(data) {
				return 0, fmt.Errorf("truncated gif block")
			}
			size := int(data[offset])
			offset++
			if size == 0 {
				break
			}
			offset += size
			if offset > len(data) {
				return 0, fmt.Errorf("truncated gif block")
			}
		}
	}
	return 0, fmt.Errorf("missing gif trailer")
}
