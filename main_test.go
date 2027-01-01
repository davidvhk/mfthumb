package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func makePNGBytes(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func make3MF(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create 3mf: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
}

func TestExtractViaRelsAndResize(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "part.3mf")
	out := filepath.Join(dir, "thumb.png")

	rels := `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Target="/Metadata/custom_preview.png" Id="rel-1" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail"/>
</Relationships>`

	make3MF(t, in, map[string][]byte{
		"_rels/.rels":                 []byte(rels),
		"Metadata/custom_preview.png": makePNGBytes(t, 400, 200, color.NRGBA{R: 255, G: 0, B: 0, A: 255}),
	})

	if err := extractThumbnail(in, out, 128); err != nil {
		t.Fatalf("extractThumbnail failed: %v", err)
	}

	f, err := os.Open(out)
	if err != nil {
		t.Fatalf("open out: %v", err)
	}
	defer f.Close()

	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode out: %v", err)
	}
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 64 {
		t.Fatalf("unexpected dimensions: got %dx%d, want 128x64", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestExtractPlateFallback(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "bambu.3mf")
	out := filepath.Join(dir, "thumb.png")

	make3MF(t, in, map[string][]byte{
		"Metadata/plate_1.png": makePNGBytes(t, 64, 64, color.NRGBA{R: 0, G: 128, B: 255, A: 255}),
	})

	if err := extractThumbnail(in, out, 0); err != nil {
		t.Fatalf("extractThumbnail failed: %v", err)
	}

	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected output file: %v", err)
	}
}

func TestMissingThumbnail(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "empty.3mf")
	out := filepath.Join(dir, "thumb.png")

	make3MF(t, in, map[string][]byte{
		"3D/3dmodel.model": []byte("<model/>"),
	})

	if err := extractThumbnail(in, out, 128); err == nil {
		t.Fatal("expected error for 3mf without thumbnail")
	}
}
