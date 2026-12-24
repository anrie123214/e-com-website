package main

import (
	"context"
	"mime/multipart"

	adminpkg "e-com-website/internal/admin"
)

type adminImageStore struct {
	r2 *r2Store
}

func (s adminImageStore) UploadProductImage(ctx context.Context, productID int64, file multipart.File, header *multipart.FileHeader) (adminpkg.UploadedImage, error) {
	image, err := s.r2.uploadProductImage(ctx, productID, file, header)
	if err != nil {
		return adminpkg.UploadedImage{}, err
	}
	return adminpkg.UploadedImage{
		ObjectKey:   image.ObjectKey,
		ImageURL:    image.ImageURL,
		ContentType: image.ContentType,
		Size:        image.Size,
	}, nil
}

func (s adminImageStore) DeleteObject(ctx context.Context, objectKey string) error {
	return s.r2.deleteObject(ctx, objectKey)
}
