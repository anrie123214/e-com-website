package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxProductImageSize = 8 << 20
	maxProductImages    = 6
	maxProductImageSide = 1200
)

type r2Store struct {
	client        *s3.Client
	bucket        string
	publicBaseURL string
}

type uploadedImage struct {
	ObjectKey   string
	ImageURL    string
	ContentType string
	Size        int64
}

// UploadedImage is the image metadata shared with consumers of the storage package.
type UploadedImage = uploadedImage

// R2Store is the Cloudflare R2-backed image store.
type R2Store = r2Store

// ImageStore is the storage boundary used by the admin product flow.
type ImageStore interface {
	UploadProductImage(ctx context.Context, productID int64, file multipart.File, header *multipart.FileHeader) (UploadedImage, error)
	DeleteObject(ctx context.Context, objectKey string) error
}

func NewR2Store(ctx context.Context) (*R2Store, error) {
	return newR2Store(ctx)
}

func (s *r2Store) UploadProductImage(ctx context.Context, productID int64, file multipart.File, header *multipart.FileHeader) (UploadedImage, error) {
	return s.uploadProductImage(ctx, productID, file, header)
}

func (s *r2Store) DeleteObject(ctx context.Context, objectKey string) error {
	return s.deleteObject(ctx, objectKey)
}

func ResizeProductImage(file io.Reader) ([]byte, error) {
	return resizeProductImage(file)
}

func newR2Store(ctx context.Context) (*r2Store, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(os.Getenv("R2_ENDPOINT")), "/")
	bucket := strings.TrimSpace(os.Getenv("R2_BUCKET"))
	accessKeyID := strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID"))
	secretAccessKey := strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY"))
	publicBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("R2_PUBLIC_BASE_URL")), "/")
	for key, value := range map[string]string{
		"R2_ENDPOINT":          endpoint,
		"R2_BUCKET":            bucket,
		"R2_ACCESS_KEY_ID":     accessKeyID,
		"R2_SECRET_ACCESS_KEY": secretAccessKey,
		"R2_PUBLIC_BASE_URL":   publicBaseURL,
	} {
		if value == "" {
			return nil, fmt.Errorf("missing %s", key)
		}
	}

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion("auto"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load R2 client configuration: %w", err)
	}

	client := s3.NewFromConfig(cfg, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(endpoint)
	})
	return &r2Store{client: client, bucket: bucket, publicBaseURL: publicBaseURL}, nil
}

func (s *r2Store) uploadProductImage(ctx context.Context, productID int64, file multipart.File, header *multipart.FileHeader) (uploadedImage, error) {
	if header.Size <= 0 || header.Size > maxProductImageSize {
		return uploadedImage{}, fmt.Errorf("image %q must be between 1 byte and %d MB", header.Filename, maxProductImageSize/(1<<20))
	}

	contentType, err := detectImageType(file)
	if err != nil {
		return uploadedImage{}, err
	}
	if _, ok := imageExtension(contentType); !ok {
		return uploadedImage{}, fmt.Errorf("image %q must be a JPEG, PNG, or WebP file", header.Filename)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return uploadedImage{}, fmt.Errorf("rewind image %q: %w", header.Filename, err)
	}
	processedImage, err := resizeProductImage(file)
	if err != nil {
		return uploadedImage{}, fmt.Errorf("process image %q: %w", header.Filename, err)
	}

	objectKey, err := newObjectKey(productID, ".jpg")
	if err != nil {
		return uploadedImage{}, err
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(objectKey),
		Body:          bytes.NewReader(processedImage),
		ContentType:   aws.String("image/jpeg"),
		ContentLength: aws.Int64(int64(len(processedImage))),
	})
	if err != nil {
		return uploadedImage{}, fmt.Errorf("upload image %q to R2: %w", header.Filename, err)
	}

	return uploadedImage{
		ObjectKey:   objectKey,
		ImageURL:    s.publicBaseURL + "/" + objectKey,
		ContentType: "image/jpeg",
		Size:        int64(len(processedImage)),
	}, nil
}

func (s *r2Store) deleteObject(ctx context.Context, objectKey string) error {
	if strings.TrimSpace(objectKey) == "" {
		return nil
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey),
	})
	return err
}

func detectImageType(file multipart.File) (string, error) {
	header := make([]byte, 512)
	n, err := file.Read(header)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read image header: %w", err)
	}
	contentType := http.DetectContentType(header[:n])
	if _, ok := imageExtension(contentType); !ok {
		return "", fmt.Errorf("unsupported image type %s; use JPEG, PNG, or WebP", contentType)
	}
	return contentType, nil
}

func resizeProductImage(file io.Reader) ([]byte, error) {
	source, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("image has invalid dimensions")
	}

	// Center-crop the source to the square shape used by the storefront cards.
	side := width
	if height < side {
		side = height
	}
	crop := image.Rect(
		bounds.Min.X+(width-side)/2,
		bounds.Min.Y+(height-side)/2,
		bounds.Min.X+(width-side)/2+side,
		bounds.Min.Y+(height-side)/2+side,
	)
	resizedSide := side
	if resizedSide > maxProductImageSide {
		resizedSide = maxProductImageSide
	}

	cropped := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(cropped, cropped.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(cropped, cropped.Bounds(), source, crop.Min, draw.Over)
	output := image.NewRGBA(image.Rect(0, 0, resizedSide, resizedSide))
	if resizedSide == side {
		draw.Draw(output, output.Bounds(), cropped, image.Point{}, draw.Src)
	} else {
		draw.CatmullRom.Scale(output, output.Bounds(), cropped, cropped.Bounds(), draw.Over, nil)
	}

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, output, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("encode JPEG: %w", err)
	}
	return encoded.Bytes(), nil
}

func imageExtension(contentType string) (string, bool) {
	switch contentType {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/webp":
		return ".webp", true
	default:
		return "", false
	}
}

func newObjectKey(productID int64, extension string) (string, error) {
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return "", fmt.Errorf("generate image object key: %w", err)
	}
	return fmt.Sprintf("files/products/%d/%x%s", productID, randomID, extension), nil
}
