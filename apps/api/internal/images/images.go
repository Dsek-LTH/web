// Package images turns uploaded pictures into what the site stores: it
// accepts only JPEG, PNG, WebP and GIF (by content, not by file name),
// applies the EXIF orientation, scales down to a maximum width and
// re-encodes, which also strips metadata such as GPS positions.
//
// There is no pure-Go WebP encoder, so the result is a JPEG, or a PNG when
// the picture has transparency. GIFs keep only their first frame.
package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// MaxWidth is the width uploads are scaled down to.
const MaxWidth = 1920

// MaxPixels is the largest picture decoded (width times height): 40
// megapixels is more than phone cameras take by default.
const MaxPixels = 40_000_000

// MaxSide is the longest side accepted, and maxAspect how many times
// longer than the other one it may be: scaling holds a band of a whole
// factor of rows (see boxReduce), and pictures like 4000000x10 are not
// photos.
const (
	MaxSide   = 30_000
	maxAspect = 100
)

// maxDecodedBytes caps the memory a decoded picture may take, which
// depends on its colour model as well as its size: a 16-bit PNG takes
// twice the memory of an 8-bit one.
const maxDecodedBytes = 200_000_000

// tracer makes the "process image" spans; it follows whatever tracer
// provider internal/tracing installs.
var tracer = otel.Tracer("github.com/dsek-lth/web/apps/api/internal/images")

// slots bounds how many pictures are decoded at once across every caller
// (article images, album uploads, concurrent requests), since a decoded
// picture can take up to maxDecodedBytes: 800 MB at worst with four. With
// two, an album of 70 pictures spent 10 s waiting for them while the API
// used half a core.
var slots = make(chan struct{}, 4)

// jpegQuality is the quality the result is encoded with when it's a JPEG.
const jpegQuality = 85

// ErrInvalidImage is wrapped into every error caused by the upload itself
// (not a supported image, unreadable, too large) rather than the server.
var ErrInvalidImage = errors.New("invalid image")

// Image is a processed picture.
type Image struct {
	Data []byte
	// Ext is the file extension matching Data, without a dot: "jpg" or
	// "png".
	Ext         string
	ContentType string
}

type format struct {
	decode       func(io.Reader) (image.Image, error)
	decodeConfig func(io.Reader) (image.Config, error)
}

// formats are the accepted types, keyed by http.DetectContentType's answer.
var formats = map[string]format{
	"image/jpeg": {jpeg.Decode, jpeg.DecodeConfig},
	"image/png":  {png.Decode, png.DecodeConfig},
	"image/gif":  {gif.Decode, gif.DecodeConfig},
	"image/webp": {webp.Decode, webp.DecodeConfig},
}

// Read reads at most maxBytes from r and processes it like Process. The
// file is only read once a decoding slot is free, so callers waiting for
// one don't hold their files in memory.
func Read(ctx context.Context, r io.Reader, maxBytes int64, maxWidth int) (*Image, error) {
	return traced(ctx, maxWidth, func() ([]byte, error) {
		data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
		if err != nil {
			return nil, fmt.Errorf("read image: %w", err)
		}
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf(
				"%w: the file is larger than %d MB",
				ErrInvalidImage,
				maxBytes/1_000_000,
			)
		}
		return data, nil
	})
}

// Process checks that data is a JPEG, PNG, WebP or GIF image, turns it
// upright, scales it down to at most maxWidth pixels wide and re-encodes
// it. It waits for a free decoding slot (see slots), or for ctx to end.
func Process(ctx context.Context, data []byte, maxWidth int) (*Image, error) {
	return traced(ctx, maxWidth, func() ([]byte, error) { return data, nil })
}

// traced waits for a decoding slot, then gets the picture's bytes from
// load and processes them, in a span: processing takes a large part of an
// album upload, and the time waiting for a slot shows as the gap before
// the span's "decoding" event.
func traced(ctx context.Context, maxWidth int, load func() ([]byte, error)) (*Image, error) {
	ctx, span := tracer.Start(ctx, "process image")
	defer span.End()
	release, err := acquire(ctx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	defer release()
	span.AddEvent("decoding")
	data, err := load()
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	img, err := process(data, maxWidth)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	span.SetAttributes(
		attribute.Int("image.input_bytes", len(data)),
		attribute.Int("image.output_bytes", len(img.Data)),
		attribute.String("image.output_type", img.ContentType),
	)
	return img, nil
}

// acquire waits for a decoding slot; release gives it back.
func acquire(ctx context.Context) (release func(), err error) {
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("process image: %w", ctx.Err())
	}
}

func process(data []byte, maxWidth int) (*Image, error) {
	contentType := http.DetectContentType(data)
	format, ok := formats[contentType]
	if !ok {
		return nil, fmt.Errorf(
			"%w: only JPEG, PNG, WebP and GIF images are allowed",
			ErrInvalidImage,
		)
	}
	config, err := format.decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: could not read the image: %v", ErrInvalidImage, err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, fmt.Errorf("%w: the image is empty", ErrInvalidImage)
	}
	long, short := max(config.Width, config.Height), min(config.Width, config.Height)
	if long > MaxSide || long > maxAspect*short {
		return nil, fmt.Errorf(
			"%w: the image can be at most %d pixels on a side and %d times as wide as tall (or the other way)",
			ErrInvalidImage,
			MaxSide,
			maxAspect,
		)
	}
	pixels := int64(config.Width) * int64(config.Height)
	perPixel := bytesPerPixel(config.ColorModel)
	if contentType == "image/jpeg" && jpegProgressive(data) {
		// The decoder keeps every DCT coefficient of a progressive JPEG:
		// 2 bytes a pixel per component.
		perPixel += 6
	}
	if pixels > MaxPixels || pixels*perPixel > maxDecodedBytes {
		return nil, fmt.Errorf(
			"%w: the image can be at most %d megapixels (fewer for 16-bit images)",
			ErrInvalidImage,
			MaxPixels/1_000_000,
		)
	}

	src, err := format.decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: could not read the image: %v", ErrInvalidImage, err)
	}
	orientation := 1
	if contentType == "image/jpeg" {
		orientation = jpegOrientation(data)
	}
	// Scale first, so turning it upright works on the small picture. When
	// the orientation swaps the axes, the source's height becomes the
	// result's width. A picture that needs neither is encoded as decoded,
	// without a copy.
	img := src
	if scaled := scale(src, maxWidth, orientation >= 5); scaled != nil {
		img = scaled
	}
	if orientation >= 2 && orientation <= 8 {
		img = orient(img, orientation)
	}

	var buf bytes.Buffer
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return nil, fmt.Errorf("encode jpeg: %w", err)
		}
		return &Image{Data: buf.Bytes(), Ext: "jpg", ContentType: "image/jpeg"}, nil
	}
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return &Image{Data: buf.Bytes(), Ext: "png", ContentType: "image/png"}, nil
}

// bytesPerPixel is how much memory a decoded picture of model takes per
// pixel, at most.
func bytesPerPixel(model color.Model) int64 {
	// A palette is a slice, which == can't compare.
	if _, ok := model.(color.Palette); ok {
		return 1
	}
	switch model {
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model:
		return 2
	case color.YCbCrModel:
		return 3
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	default:
		return 4
	}
}

// scale draws src into a new RGBA image at most maxWidth wide (after
// orientation, hence swapped), keeping the aspect ratio. It returns nil
// when src is narrow enough already: pictures are never enlarged.
//
// x/image/draw's kernel scalers (CatmullRom, BiLinear) allocate 32 bytes
// for every destination column times source row - hundreds of MB for a
// large photo. Instead, src is first averaged down by a whole factor to
// less than twice the target width, a band of rows at a time, and the rest
// is bilinear, which needs no extra memory.
func scale(src image.Image, maxWidth int, swapped bool) *image.RGBA {
	sourceBounds := src.Bounds()
	w, h := sourceBounds.Dx(), sourceBounds.Dy()
	finalWidth := w
	if swapped {
		finalWidth = h
	}
	if finalWidth <= maxWidth {
		return nil
	}
	ratio := float64(maxWidth) / float64(finalWidth)
	dw := max(1, int(float64(w)*ratio+0.5))
	dh := max(1, int(float64(h)*ratio+0.5))
	if k := finalWidth / maxWidth; k >= 2 {
		src = boxReduce(src, k)
		sourceBounds = src.Bounds()
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, sourceBounds, draw.Src, nil)
	return dst
}

// boxReduce averages every k x k block of src into one pixel (partial
// blocks at the right and bottom edges average what they have). Rows are
// converted to RGBA k at a time, so only one band is held besides the
// result.
func boxReduce(src image.Image, factor int) *image.RGBA {
	sb := src.Bounds()
	width, height := sb.Dx(), sb.Dy()
	out := image.NewRGBA(image.Rect(0, 0, (width+factor-1)/factor, (height+factor-1)/factor))
	band := image.NewRGBA(image.Rect(0, 0, width, min(factor, height)))
	sums := make([][4]uint32, out.Rect.Dx())
	for outputY := range out.Rect.Dy() {
		rows := min(factor, height-outputY*factor)
		draw.Draw(band, band.Bounds(), src, image.Pt(sb.Min.X, sb.Min.Y+outputY*factor), draw.Src)
		clear(sums)
		for y := range rows {
			row := band.Pix[y*band.Stride : y*band.Stride+width*4]
			for x := range width {
				p := row[x*4 : x*4+4]
				s := &sums[x/factor]
				s[0] += uint32(p[0])
				s[1] += uint32(p[1])
				s[2] += uint32(p[2])
				s[3] += uint32(p[3])
			}
		}
		for ox, s := range sums {
			n := uint32(min(factor, width-ox*factor) * rows)
			d := outputY*out.Stride + ox*4
			for c := range 4 {
				out.Pix[d+c] = uint8((s[c] + n/2) / n)
			}
		}
	}
	return out
}

// orient applies an EXIF orientation (2-8) to m, into a new RGBA image.
// RGBA (a scaled picture) and YCbCr (a JPEG as decoded) are read directly;
// anything else is converted to RGBA first.
func orient(source image.Image, orientation int) *image.RGBA {
	var pixel func(x, y int) [4]byte
	switch src := source.(type) {
	case *image.RGBA:
		pixel = func(x, y int) [4]byte {
			i := src.PixOffset(x, y)
			return [4]byte(src.Pix[i : i+4])
		}
	case *image.YCbCr:
		pixel = func(x, y int) [4]byte {
			yi, ci := src.YOffset(x, y), src.COffset(x, y)
			r, g, b := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
			return [4]byte{r, g, b, 0xff}
		}
	default:
		rgba := image.NewRGBA(source.Bounds())
		draw.Draw(rgba, rgba.Bounds(), source, source.Bounds().Min, draw.Src)
		return orient(rgba, orientation)
	}

	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	dw, dh := width, height
	if orientation >= 5 {
		dw, dh = height, width
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for sourceY := range height {
		for sourceX := range width {
			var targetX, targetY int
			switch orientation {
			case 2: // mirrored horizontally
				targetX, targetY = width-1-sourceX, sourceY
			case 3: // rotated 180
				targetX, targetY = width-1-sourceX, height-1-sourceY
			case 4: // mirrored vertically
				targetX, targetY = sourceX, height-1-sourceY
			case 5: // transposed
				targetX, targetY = sourceY, sourceX
			case 6: // needs a 90 degree clockwise turn
				targetX, targetY = height-1-sourceY, sourceX
			case 7: // transversed
				targetX, targetY = height-1-sourceY, width-1-sourceX
			case 8: // needs a 90 degree counterclockwise turn
				targetX, targetY = sourceY, width-1-sourceX
			}
			p := pixel(bounds.Min.X+sourceX, bounds.Min.Y+sourceY)
			d := targetY*dst.Stride + targetX*4
			copy(dst.Pix[d:d+4], p[:])
		}
	}
	return dst
}
