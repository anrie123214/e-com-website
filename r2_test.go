package main

import (
	"bytes"
	"html/template"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	storagepkg "e-com-website/internal/storage"
)

func TestResizeProductImageCropsAndCapsSquareOutput(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2400, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 2400; x++ {
			source.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}

	var input bytes.Buffer
	if err := png.Encode(&input, source); err != nil {
		t.Fatalf("encode source image: %v", err)
	}

	output, err := storagepkg.ResizeProductImage(bytes.NewReader(input.Bytes()))
	if err != nil {
		t.Fatalf("resize product image: %v", err)
	}
	decoded, format, err := image.Decode(bytes.NewReader(output))
	if err != nil {
		t.Fatalf("decode processed image: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("processed image format = %q, want jpeg", format)
	}
	if got := decoded.Bounds().Size(); got != (image.Point{X: 1200, Y: 1200}) {
		t.Fatalf("processed image size = %v, want 1200x1200", got)
	}
}

func TestResizeProductImageDoesNotUpscale(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 400, 300))
	var input bytes.Buffer
	if err := jpeg.Encode(&input, source, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode source image: %v", err)
	}

	output, err := storagepkg.ResizeProductImage(bytes.NewReader(input.Bytes()))
	if err != nil {
		t.Fatalf("resize product image: %v", err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(output))
	if err != nil {
		t.Fatalf("decode processed image: %v", err)
	}
	if got := decoded.Bounds().Size(); got != (image.Point{X: 300, Y: 300}) {
		t.Fatalf("processed image size = %v, want 300x300", got)
	}
}

func TestTemplatesParse(t *testing.T) {
	_, err := template.ParseFiles(
		"templates/pages/index.html",
		"templates/pages/login.html",
		"templates/pages/reset-password.html",
		"templates/pages/account.html",
		"templates/pages/product.html",
		"templates/pages/cart.html",
		"templates/pages/checkout.html",
		"templates/pages/admin.html",
		"templates/partials/admin-sales.html",
		"templates/partials/checkout-progress.html",
		"templates/partials/product-grid.html",
	)
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
}
