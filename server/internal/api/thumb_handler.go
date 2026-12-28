package api

import (
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const thumbMaxSide = 320

func isThumbSupportedExt(relPath string) bool {
	ext := strings.ToLower(filepath.Ext(relPath))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif":
		return true
	default:
		return false
	}
}

// resizeBilinear scales src down proportionally so the longest side equals at most maxSide.
func resizeBilinear(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || (sw <= maxSide && sh <= maxSide) {
		return src
	}
	var dw, dh int
	if sw >= sh {
		dw = maxSide
		dh = int(float64(sh) * float64(maxSide) / float64(sw))
	} else {
		dh = maxSide
		dw = int(float64(sw) * float64(maxSide) / float64(sh))
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xRatio := float64(sw) / float64(dw)
	yRatio := float64(sh) / float64(dh)

	for y := 0; y < dh; y++ {
		sy := float64(y)*yRatio + float64(b.Min.Y)
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= b.Max.Y {
			y1 = b.Max.Y - 1
		}
		fy := sy - float64(y0)
		for x := 0; x < dw; x++ {
			sx := float64(x)*xRatio + float64(b.Min.X)
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= b.Max.X {
				x1 = b.Max.X - 1
			}
			fx := sx - float64(x0)

			c00 := color.RGBAModel.Convert(src.At(x0, y0)).(color.RGBA)
			c10 := color.RGBAModel.Convert(src.At(x1, y0)).(color.RGBA)
			c01 := color.RGBAModel.Convert(src.At(x0, y1)).(color.RGBA)
			c11 := color.RGBAModel.Convert(src.At(x1, y1)).(color.RGBA)

			lerp := func(a, b, c, d uint8) uint8 {
				top := float64(a)*(1-fx) + float64(b)*fx
				bot := float64(c)*(1-fx) + float64(d)*fx
				v := top*(1-fy) + bot*fy
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v + 0.5)
			}

			// Composite transparent pixels cleanly onto white background for JPEG.
			a := float64(lerp(c00.A, c10.A, c01.A, c11.A)) / 255.0
			r := float64(lerp(c00.R, c10.R, c01.R, c11.R))
			g := float64(lerp(c00.G, c10.G, c01.G, c11.G))
			bl := float64(lerp(c00.B, c10.B, c01.B, c11.B))
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(r*a + 255*(1-a)),
				G: uint8(g*a + 255*(1-a)),
				B: uint8(bl*a + 255*(1-a)),
				A: 255,
			})
		}
	}
	return dst
}

// handleFileThumb serves a cached 320px JPEG thumbnail for Grid view without ever modifying the original file.
func (s *Server) handleFileThumb(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if !isThumbSupportedExt(meta.RelPath) {
		writeError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_THUMB", "thumbnail format not supported", false)
		return
	}

	thumbDir := filepath.Join(s.store.RootDir(), ".thumbs")
	thumbPath := filepath.Join(thumbDir, fmt.Sprintf("%s_v%d.jpg", meta.FileID, meta.Version))

	// Serve immediately from disk cache when present.
	if b, readErr := os.ReadFile(thumbPath); readErr == nil && len(b) > 0 {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}

	f, _, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing", false)
		return
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_THUMB", "cannot decode image", false)
		return
	}
	scaled := resizeBilinear(img, thumbMaxSide)

	if err := os.MkdirAll(thumbDir, 0o755); err == nil {
		tmpPath := thumbPath + ".tmp"
		if out, cErr := os.Create(tmpPath); cErr == nil {
			if eErr := jpeg.Encode(out, scaled, &jpeg.Options{Quality: 78}); eErr == nil {
				_ = out.Close()
				_ = os.Rename(tmpPath, thumbPath)
			} else {
				_ = out.Close()
				_ = os.Remove(tmpPath)
			}
		}
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_ = jpeg.Encode(w, scaled, &jpeg.Options{Quality: 78})
}
