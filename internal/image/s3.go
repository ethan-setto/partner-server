package image

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/setto-labs/server-modules-go/util"
)

// S3KeyStoreLogo generates the S3 key for a store logo.
// Format: stores/{store_id}/logo/{ulid}.{ext}
func S3KeyStoreLogo(storeID, filename string) string {
	ext := normalizeExt(filename)
	ulid := util.NewULID()
	return fmt.Sprintf("stores/%s/logo/%s%s", storeID, ulid, ext)
}

// S3KeyProductMain generates the S3 key for a product main image.
// Format: stores/{store_id}/products/{product_id}/main/{ulid}.{ext}
func S3KeyProductMain(storeID, productID, filename string) string {
	ext := normalizeExt(filename)
	ulid := util.NewULID()
	return fmt.Sprintf("stores/%s/products/%s/main/%s%s", storeID, productID, ulid, ext)
}

// S3KeyProductDetail generates the S3 key for a product detail image.
// Format: stores/{store_id}/products/{product_id}/detail/{ulid}.{ext}
func S3KeyProductDetail(storeID, productID, filename string) string {
	ext := normalizeExt(filename)
	ulid := util.NewULID()
	return fmt.Sprintf("stores/%s/products/%s/detail/%s%s", storeID, productID, ulid, ext)
}

// normalizeExt extracts and normalizes the file extension.
func normalizeExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		ext = ".jpg" // default extension
	}
	return ext
}

// UploadToS3 uploads a file to S3 and returns the S3 key (not full URL).
// DB에는 key만 저장하고, 클라이언트 응답 시 KeyToURL()로 full URL 조합.
func (h *Handler) UploadToS3(ctx context.Context, key, contentType string, body io.Reader, size int64) (string, error) {
	_, err := h.s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(h.cfg.Image.BucketName),
		Key:           aws.String(key),
		Body:          body,
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload to S3: %w", err)
	}

	// Return the S3 key (not full URL)
	return key, nil
}

// KeyToURL converts an S3 key to a full public URL.
// 응답 시 사용: base_url + "/" + key
func (h *Handler) KeyToURL(key string) string {
	if key == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", h.cfg.Image.BaseURL, key)
}

// KeysToURLs converts multiple S3 keys to full public URLs.
func (h *Handler) KeysToURLs(keys []string) []string {
	if keys == nil {
		return nil
	}
	urls := make([]string, len(keys))
	for i, key := range keys {
		urls[i] = h.KeyToURL(key)
	}
	return urls
}

// URLToKey extracts the S3 key from a full URL.
// Returns empty string if the URL doesn't match our base URL.
func (h *Handler) URLToKey(url string) string {
	if url == "" {
		return ""
	}
	baseURL := h.cfg.Image.BaseURL
	if !strings.HasPrefix(url, baseURL) {
		return url // 이미 key인 경우 그대로 반환
	}
	// Remove base URL and leading slash
	key := strings.TrimPrefix(url, baseURL)
	key = strings.TrimPrefix(key, "/")
	return key
}

// URLsToKeys converts multiple full URLs to S3 keys.
func (h *Handler) URLsToKeys(urls []string) []string {
	if urls == nil {
		return nil
	}
	keys := make([]string, len(urls))
	for i, url := range urls {
		keys[i] = h.URLToKey(url)
	}
	return keys
}

// DeleteFromS3ByKey deletes an object from S3 by key.
// Returns nil if the key is empty or if the object doesn't exist.
func (h *Handler) DeleteFromS3ByKey(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}

	_, err := h.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(h.cfg.Image.BucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete from S3: %w", err)
	}

	return nil
}
