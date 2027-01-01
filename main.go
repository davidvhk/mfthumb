package main

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path"
	"strings"
)

const thumbnailRelTypeSuffix = "/metadata/thumbnail"

type relationships struct {
	Items []relationship `xml:"Relationship"`
}

type relationship struct {
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
}

func main() {
	var size int
	var inputPath string
	var outputPath string

	flag.IntVar(&size, "s", 0, "maximum thumbnail dimension in pixels (0 keeps original size)")
	flag.IntVar(&size, "size", 0, "maximum thumbnail dimension in pixels (0 keeps original size)")
	flag.StringVar(&inputPath, "i", "", "input .3mf file path")
	flag.StringVar(&inputPath, "input", "", "input .3mf file path")
	flag.StringVar(&outputPath, "o", "", "output .png file path")
	flag.StringVar(&outputPath, "output", "", "output .png file path")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: mfthumb [-s size] <input.3mf> <output.png>\n")
		fmt.Fprintf(os.Stderr, "       mfthumb [-s size] -i <input.3mf> -o <output.png>\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	args := flag.Args()
	if inputPath == "" && len(args) > 0 {
		inputPath = args[0]
		args = args[1:]
	}
	if outputPath == "" && len(args) > 0 {
		outputPath = args[0]
	}

	if inputPath == "" || outputPath == "" {
		flag.Usage()
		os.Exit(2)
	}
	if size < 0 {
		fmt.Fprintf(os.Stderr, "mfthumb: size must be >= 0\n")
		os.Exit(2)
	}

	if err := extractThumbnail(inputPath, outputPath, size); err != nil {
		fmt.Fprintf(os.Stderr, "mfthumb: %v\n", err)
		os.Exit(1)
	}
}

func extractThumbnail(inputPath, outputPath string, maxSize int) error {
	zr, err := zip.OpenReader(inputPath)
	if err != nil {
		return fmt.Errorf("open 3mf archive: %w", err)
	}
	defer zr.Close()

	thumbFile := findThumbnailFile(&zr.Reader)
	if thumbFile == nil {
		return errors.New("no embedded thumbnail found in 3mf archive")
	}

	rc, err := thumbFile.Open()
	if err != nil {
		return fmt.Errorf("open thumbnail %q: %w", thumbFile.Name, err)
	}
	defer rc.Close()

	// If it's already a PNG and no resize is requested, write raw bytes directly.
	if maxSize == 0 && strings.HasSuffix(strings.ToLower(thumbFile.Name), ".png") {
		out, err := os.Create(outputPath)
		if err != nil {
			return fmt.Errorf("create output file: %w", err)
		}
		defer out.Close()
		if _, err := io.Copy(out, rc); err != nil {
			return fmt.Errorf("write output file: %w", err)
		}
		return out.Close()
	}

	img, _, err := image.Decode(rc)
	if err != nil {
		return fmt.Errorf("decode thumbnail %q: %w", thumbFile.Name, err)
	}

	if maxSize > 0 {
		img = resizeFit(img, maxSize)
	}

	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output file: %w", err)
	}
	defer out.Close()

	if err := png.Encode(out, img); err != nil {
		return fmt.Errorf("encode png: %w", err)
	}
	return out.Close()
}

func findThumbnailFile(zr *zip.Reader) *zip.File {
	byLower := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		name := normalizeZipPath(f.Name)
		byLower[strings.ToLower(name)] = f
	}

	// 1. Check OPC relationships files per the 3MF specification.
	relChecks := []struct {
		relsPath string
		baseDir  string
	}{
		{"_rels/.rels", ""},
		{"3d/_rels/3dmodel.model.rels", "3d"},
	}
	for _, check := range relChecks {
		relsFile, ok := byLower[check.relsPath]
		if !ok {
			continue
		}
		target := parseThumbnailRelTarget(relsFile)
		if target == "" {
			continue
		}
		resolved := resolveTarget(check.baseDir, target)
		if f, ok := byLower[strings.ToLower(resolved)]; ok {
			return f
		}
	}

	// 2. Common standard and slicer-specific paths (OrcaSlicer, Bambu Studio, PrusaSlicer).
	candidates := []string{
		"metadata/thumbnail.png",
		"metadata/thumbnail.jpg",
		"metadata/thumbnail.jpeg",
		"metadata/plate_1.png",
		"metadata/plate_1_small.png",
		"metadata/top_1.png",
	}
	for _, c := range candidates {
		if f, ok := byLower[c]; ok {
			return f
		}
	}

	// 3. Fallback: first image matching Metadata/thumbnail* or Metadata/plate_*.
	for _, f := range zr.File {
		lower := strings.ToLower(normalizeZipPath(f.Name))
		if !isSupportedImage(lower) {
			continue
		}
		if strings.HasPrefix(lower, "metadata/thumbnail") || strings.HasPrefix(lower, "metadata/plate_") {
			return f
		}
	}

	return nil
}

func parseThumbnailRelTarget(f *zip.File) string {
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()

	var rels relationships
	if err := xml.NewDecoder(rc).Decode(&rels); err != nil {
		return ""
	}
	for _, r := range rels.Items {
		if strings.HasSuffix(strings.ToLower(r.Type), thumbnailRelTypeSuffix) && r.Target != "" {
			return r.Target
		}
	}
	return ""
}

func resolveTarget(baseDir, target string) string {
	clean := strings.ReplaceAll(target, "\\", "/")
	if strings.HasPrefix(clean, "/") {
		return normalizeZipPath(clean)
	}
	if baseDir == "" {
		return normalizeZipPath(clean)
	}
	return normalizeZipPath(path.Join(baseDir, clean))
}

func normalizeZipPath(p string) string {
	clean := strings.ReplaceAll(p, "\\", "/")
	clean = strings.TrimPrefix(path.Clean("/"+clean), "/")
	return clean
}

func isSupportedImage(lowerPath string) bool {
	return strings.HasSuffix(lowerPath, ".png") ||
		strings.HasSuffix(lowerPath, ".jpg") ||
		strings.HasSuffix(lowerPath, ".jpeg")
}

// resizeFit scales img down to fit inside maxSize x maxSize while preserving aspect ratio.
func resizeFit(src image.Image, maxSize int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || (sw <= maxSize && sh <= maxSize) {
		return src
	}

	var dw, dh int
	if sw >= sh {
		dw = maxSize
		dh = int(float64(sh) * float64(maxSize) / float64(sw))
	} else {
		dh = maxSize
		dw = int(float64(sw) * float64(maxSize) / float64(sh))
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		fy := sy - float64(y0)

		for x := 0; x < dw; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(b.Min.X+x0, b.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(b.Min.X+x1, b.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(b.Min.X+x0, b.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(b.Min.X+x1, b.Min.Y+y1)).(color.NRGBA)

			dst.SetNRGBA(x, y, color.NRGBA{
				R: bilerp(c00.R, c10.R, c01.R, c11.R, fx, fy),
				G: bilerp(c00.G, c10.G, c01.G, c11.G, fx, fy),
				B: bilerp(c00.B, c10.B, c01.B, c11.B, fx, fy),
				A: bilerp(c00.A, c10.A, c01.A, c11.A, fx, fy),
			})
		}
	}
	return dst
}

func bilerp(c00, c10, c01, c11 uint8, fx, fy float64) uint8 {
	top := float64(c00)*(1-fx) + float64(c10)*fx
	bot := float64(c01)*(1-fx) + float64(c11)*fx
	v := top*(1-fy) + bot*fy
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}
