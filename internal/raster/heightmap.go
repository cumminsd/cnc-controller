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
	Values   []float64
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

	vals := make([]float64, cols*rows)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			r16, g16, bl16, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			// ITU-R BT.601 luma normalized to [0..1].
			lum := (0.299*float64(r16) + 0.587*float64(g16) + 0.114*float64(bl16)) / 65535.0
			if opts.Invert {
				lum = 1.0 - lum
			}
			vals[y*cols+x] = math.Max(0, math.Min(1, lum))
		}
	}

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

func smoothGrid(src []float64, cols, rows, radius int) []float64 {
	if radius > 10 {
		radius = 10
	}
	dst := make([]float64, len(src))
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			sum := 0.0
			count := 0
			for dy := -radius; dy <= radius; dy++ {
				ny := y + dy
				if ny < 0 || ny >= rows {
					continue
				}
				for dx := -radius; dx <= radius; dx++ {
					nx := x + dx
					if nx < 0 || nx >= cols {
						continue
					}
					sum += src[ny*cols+nx]
					count++
				}
			}
			dst[y*cols+x] = sum / float64(count)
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

	v00 := h.Values[y0*h.Cols+x0]
	v10 := h.Values[y0*h.Cols+x1]
	v01 := h.Values[y1*h.Cols+x0]
	v11 := h.Values[y1*h.Cols+x1]

	top := v00*(1-tx) + v10*tx
	bot := v01*(1-tx) + v11*tx
	return top*(1-ty) + bot*ty
}
