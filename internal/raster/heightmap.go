package raster

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
)

// Options configures grayscale height-map loading and filtering.
type Options struct {
	WidthMM      float64 `json:"widthMm"`
	HeightMM     float64 `json:"heightMm"`
	Invert       bool    `json:"invert"`
	SmoothRadius int     `json:"smoothRadius"`
}

// HeightMap stores normalized [0.0..1.0] heights in row-major order (row 0 = image top = Y=HeightMM).
type HeightMap struct {
	Cols     int
	Rows     int
	WidthMM  float64
	HeightMM float64
	Values   []float32
}

// LoadHeightMap decodes a PNG or JPEG image into a normalized HeightMap.
func LoadHeightMap(r io.Reader, opts Options) (*HeightMap, error) {
	if opts.WidthMM <= 0 || opts.HeightMM <= 0 {
		return nil, fmt.Errorf("widthMm and heightMm must be positive, got (%.2f, %.2f)", opts.WidthMM, opts.HeightMM)
	}

	img, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("decode raster image: %w", err)
	}
	b := img.Bounds()
	cols, rows := b.Dx(), b.Dy()
	if cols < 2 || rows < 2 {
		return nil, fmt.Errorf("raster image must be at least 2x2 pixels, got %dx%d", cols, rows)
	}

	vals := extractLumaGrid(img, b, cols, rows, opts.Invert)

	if opts.SmoothRadius > 0 {
		vals = smoothGrid(vals, cols, rows, opts.SmoothRadius)
	}

	return &HeightMap{
		Cols:     cols,
		Rows:     rows,
		WidthMM:  opts.WidthMM,
		HeightMM: opts.HeightMM,
		Values:   vals,
	}, nil
}

func extractLumaGrid(img image.Image, b image.Rectangle, cols, rows int, invert bool) []float32 {
	vals := make([]float32, cols*rows)
	const inv255 = 1.0 / 255.0
	const inv65535 = 1.0 / 65535.0
	switch im := img.(type) {
	case *image.Gray:
		for y := 0; y < rows; y++ {
			srcRow := im.Pix[(b.Min.Y+y-im.Rect.Min.Y)*im.Stride + (b.Min.X - im.Rect.Min.X):]
			dstOff := y * cols
			for x := 0; x < cols; x++ {
				lum := float32(srcRow[x]) * inv255
				if invert {
					lum = 1.0 - lum
				}
				vals[dstOff+x] = lum
			}
		}
	case *image.Gray16:
		for y := 0; y < rows; y++ {
			srcRow := im.Pix[(b.Min.Y+y-im.Rect.Min.Y)*im.Stride + (b.Min.X-im.Rect.Min.X)*2:]
			dstOff := y * cols
			for x := 0; x < cols; x++ {
				v16 := uint16(srcRow[x*2])<<8 | uint16(srcRow[x*2+1])
				lum := float32(v16) * inv65535
				if invert {
					lum = 1.0 - lum
				}
				vals[dstOff+x] = lum
			}
		}
	case *image.NRGBA:
		for y := 0; y < rows; y++ {
			srcRow := im.Pix[(b.Min.Y+y-im.Rect.Min.Y)*im.Stride + (b.Min.X-im.Rect.Min.X)*4:]
			dstOff := y * cols
			for x := 0; x < cols; x++ {
				p := x * 4
				lum := (0.299*float32(srcRow[p]) + 0.587*float32(srcRow[p+1]) + 0.114*float32(srcRow[p+2])) * inv255
				if invert {
					lum = 1.0 - lum
				}
				vals[dstOff+x] = lum
			}
		}
	case *image.RGBA:
		for y := 0; y < rows; y++ {
			srcRow := im.Pix[(b.Min.Y+y-im.Rect.Min.Y)*im.Stride + (b.Min.X-im.Rect.Min.X)*4:]
			dstOff := y * cols
			for x := 0; x < cols; x++ {
				p := x * 4
				lum := (0.299*float32(srcRow[p]) + 0.587*float32(srcRow[p+1]) + 0.114*float32(srcRow[p+2])) * inv255
				if invert {
					lum = 1.0 - lum
				}
				vals[dstOff+x] = lum
			}
		}
	case *image.YCbCr:
		for y := 0; y < rows; y++ {
			srcRow := im.Y[(b.Min.Y+y-im.Rect.Min.Y)*im.YStride + (b.Min.X - im.Rect.Min.X):]
			dstOff := y * cols
			for x := 0; x < cols; x++ {
				lum := float32(srcRow[x]) * inv255
				if invert {
					lum = 1.0 - lum
				}
				vals[dstOff+x] = lum
			}
		}
	default:
		for y := 0; y < rows; y++ {
			dstOff := y * cols
			for x := 0; x < cols; x++ {
				r16, g16, bl16, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				lum := (0.299*float32(r16) + 0.587*float32(g16) + 0.114*float32(bl16)) * inv65535
				if invert {
					lum = 1.0 - lum
				}
				if lum < 0 {
					lum = 0
				} else if lum > 1 {
					lum = 1
				}
				vals[dstOff+x] = lum
			}
		}
	}
	return vals
}

// smoothGrid applies a separable O(W*H) 1D horizontal + 1D vertical box blur.
func smoothGrid(src []float32, cols, rows, radius int) []float32 {
	if radius > 10 {
		radius = 10
	}
	tmp := make([]float32, len(src))
	dst := make([]float32, len(src))

	// Horizontal sliding window
	for y := 0; y < rows; y++ {
		off := y * cols
		sum := float64(0)
		count := 0
		initEnd := radius
		if initEnd >= cols {
			initEnd = cols - 1
		}
		for x := 0; x <= initEnd; x++ {
			sum += float64(src[off+x])
			count++
		}
		for x := 0; x < cols; x++ {
			tmp[off+x] = float32(sum / float64(count))
			if x-radius >= 0 {
				sum -= float64(src[off+x-radius])
				count--
			}
			if x+radius+1 < cols {
				sum += float64(src[off+x+radius+1])
				count++
			}
		}
	}

	// Vertical sliding window
	for x := 0; x < cols; x++ {
		sum := float64(0)
		count := 0
		initEnd := radius
		if initEnd >= rows {
			initEnd = rows - 1
		}
		for y := 0; y <= initEnd; y++ {
			sum += float64(tmp[y*cols+x])
			count++
		}
		for y := 0; y < rows; y++ {
			dst[y*cols+x] = float32(sum / float64(count))
			if y-radius >= 0 {
				sum -= float64(tmp[(y-radius)*cols+x])
				count--
			}
			if y+radius+1 < rows {
				sum += float64(tmp[(y+radius+1)*cols+x])
				count++
			}
		}
	}
	return dst
}

// SampleNormalized returns the bilinearly interpolated [0..1] height at physical (xMM, yMM).
func (h *HeightMap) SampleNormalized(xMM, yMM float64) float64 {
	u := math.Max(0, math.Min(1, xMM/h.WidthMM))
	// CNC Y=HeightMM maps to image row 0; Y=0 maps to image row Rows-1.
	v := math.Max(0, math.Min(1, 1.0-yMM/h.HeightMM))

	fx := u * float64(h.Cols-1)
	fy := v * float64(h.Rows-1)

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := int(math.Min(float64(h.Cols-1), float64(x0+1)))
	y1 := int(math.Min(float64(h.Rows-1), float64(y0+1)))

	tx := fx - float64(x0)
	ty := fy - float64(y0)

	v00 := float64(h.Values[y0*h.Cols+x0])
	v10 := float64(h.Values[y0*h.Cols+x1])
	v01 := float64(h.Values[y1*h.Cols+x0])
	v11 := float64(h.Values[y1*h.Cols+x1])

	top := v00*(1-tx) + v10*tx
	bot := v01*(1-tx) + v11*tx
	return top*(1-ty) + bot*ty
}

// Transform applies scale, in-place mirror X/Y, and clockwise rotation to the HeightMap.
func (h *HeightMap) Transform(scale, rotateDegCW float64, mirrorX, mirrorY bool) {
	if h == nil || h.Cols < 2 || h.Rows < 2 {
		return
	}
	if scale > 0 && math.Abs(scale-1.0) > 1e-6 {
		h.WidthMM *= scale
		h.HeightMM *= scale
	}
	if mirrorX {
		for r := 0; r < h.Rows; r++ {
			for c := 0; c < h.Cols/2; c++ {
				a, b := r*h.Cols+c, r*h.Cols+(h.Cols-1-c)
				h.Values[a], h.Values[b] = h.Values[b], h.Values[a]
			}
		}
	}
	if mirrorY {
		for r := 0; r < h.Rows/2; r++ {
			for c := 0; c < h.Cols; c++ {
				a, b := r*h.Cols+c, (h.Rows-1-r)*h.Cols+c
				h.Values[a], h.Values[b] = h.Values[b], h.Values[a]
			}
		}
	}
	if math.Abs(rotateDegCW) > 1e-4 {
		// Clockwise rotation by rotateDegCW: inverse map (dx, dy) -> (dx*cos(-a) - dy*sin(-a), ...)
		rad := -rotateDegCW * math.Pi / 180.0
		cosA, sinA := math.Cos(rad), math.Sin(rad)
		newW := math.Abs(h.WidthMM*cosA) + math.Abs(h.HeightMM*sinA)
		newH := math.Abs(h.WidthMM*sinA) + math.Abs(h.HeightMM*cosA)
		newCols := int(math.Max(2, math.Round(newW/math.Max(0.1, h.WidthMM/float64(h.Cols)))))
		newRows := int(math.Max(2, math.Round(newH/math.Max(0.1, h.HeightMM/float64(h.Rows)))))
		if newCols > 2000 {
			newCols = 2000
		}
		if newRows > 2000 {
			newRows = 2000
		}
		newVals := make([]float32, newCols*newRows)
		oldCx, oldCy := h.WidthMM*0.5, h.HeightMM*0.5
		newCx, newCy := newW*0.5, newH*0.5
		for r := 0; r < newRows; r++ {
			wy := newH * (1.0 - float64(r)/float64(newRows-1))
			dy := wy - newCy
			for c := 0; c < newCols; c++ {
				wx := newW * (float64(c) / float64(newCols-1))
				dx := wx - newCx
				// Inverse rotate (+rad is CCW, which undoes CW -rad)
				sx := oldCx + dx*cosA + dy*sinA
				sy := oldCy - dx*sinA + dy*cosA
				if sx >= 0 && sx <= h.WidthMM && sy >= 0 && sy <= h.HeightMM {
					newVals[r*newCols+c] = float32(h.SampleNormalized(sx, sy))
				} else {
					newVals[r*newCols+c] = 1.0 // Top of stock (uncut)
				}
			}
		}
		h.Cols = newCols
		h.Rows = newRows
		h.WidthMM = newW
		h.HeightMM = newH
		h.Values = newVals
	}
}
