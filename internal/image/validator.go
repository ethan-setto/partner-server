package image

import (
	"bytes"
	"image"
	_ "image/gif"  // GIF decoder
	_ "image/jpeg" // JPEG decoder
	_ "image/png"  // PNG decoder
	"io"
	"mime/multipart"
	"slices"

	"github.com/setto-labs/partner-server/internal/contentconfig"
)

// Magic bytes for image format detection.
var magicBytes = map[string][]byte{
	"image/jpeg": {0xFF, 0xD8, 0xFF},
	"image/png":  {0x89, 0x50, 0x4E, 0x47},
	"image/gif":  {0x47, 0x49, 0x46}, // "GIF"
}

// ValidationResult holds the result of file validation.
type ValidationResult struct {
	Valid        bool
	ErrorCode    string
	ErrorMessage string
	Width        int
	Height       int
	ContentType  string
}

// ========== Type-specific validators ==========

// ValidateStoreLogo validates a store logo image (exact 512x512).
func ValidateStoreLogo(file multipart.File, header *multipart.FileHeader) ValidationResult {
	spec := contentconfig.StoreLogoImageSpec()
	return validateImage(file, header, spec, validateExactDimensions)
}

// ValidateProductMain validates a product main image (exact 1024x1280, 4:5 ratio).
func ValidateProductMain(file multipart.File, header *multipart.FileHeader) ValidationResult {
	spec := contentconfig.ProductMainImageSpec()
	return validateImage(file, header, spec, validateExactDimensions)
}

// ValidateProductDetail validates a product detail image (max dimensions).
func ValidateProductDetail(file multipart.File, header *multipart.FileHeader) ValidationResult {
	spec := contentconfig.ProductDetailImageSpec()
	return validateImage(file, header, spec, validateMaxDimensions)
}

// ========== Common validation logic ==========

// dimensionValidator is a function type for validating image dimensions.
type dimensionValidator func(width, height int, spec contentconfig.ImageSpec) bool

// validateImage is the common validation logic.
func validateImage(
	file multipart.File,
	header *multipart.FileHeader,
	spec contentconfig.ImageSpec,
	dimValidator dimensionValidator,
) ValidationResult {
	// 1. Content-Type 검증 (파일 크기보다 먼저 - GIF 여부 확인 필요)
	contentType := header.Header.Get("Content-Type")
	allowedTypes := contentconfig.ImageAllowedContentTypes()
	if !slices.Contains(allowedTypes, contentType) {
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_IMAGE_INVALID_FORMAT",
			ErrorMessage: "Unsupported content type",
		}
	}

	// 2. 파일 크기 검증 (GIF는 별도 제한 적용)
	maxSize := int64(spec.MaxFileSizeMB) * 1024 * 1024
	if contentType == "image/gif" && spec.GIFMaxFileSizeMB > 0 {
		maxSize = int64(spec.GIFMaxFileSizeMB) * 1024 * 1024
	}
	if header.Size > maxSize {
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_IMAGE_TOO_LARGE",
			ErrorMessage: "File size exceeds limit",
		}
	}

	// 3. 파일 내용 읽기 (magic bytes + 이미지 디코딩용)
	fileContent, err := io.ReadAll(file)
	if err != nil {
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_IMAGE_INVALID_FORMAT",
			ErrorMessage: "Failed to read file",
		}
	}

	// 파일 포인터 리셋 (나중에 S3 업로드용)
	if seeker, ok := file.(io.Seeker); ok {
		seeker.Seek(0, io.SeekStart)
	}

	// 4. Magic bytes 검증 (Content-Type과 실제 파일 내용 일치 확인)
	if !validateMagicBytes(fileContent, contentType) {
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_IMAGE_INVALID_FORMAT",
			ErrorMessage: "File content does not match content type",
		}
	}

	// 5. 이미지 디코딩 및 해상도 검증
	img, _, err := image.Decode(bytes.NewReader(fileContent))
	if err != nil {
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_IMAGE_INVALID_FORMAT",
			ErrorMessage: "Failed to decode image",
		}
	}

	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// 6. 해상도 검증 (타입별로 다름)
	if !dimValidator(width, height, spec) {
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_IMAGE_INVALID_DIMENSIONS",
			ErrorMessage: "Image dimensions do not match requirements",
			Width:        width,
			Height:       height,
		}
	}

	return ValidationResult{
		Valid:       true,
		Width:       width,
		Height:      height,
		ContentType: contentType,
	}
}

// ========== Dimension validators ==========

// validateExactDimensions checks if the image has exact dimensions.
func validateExactDimensions(width, height int, spec contentconfig.ImageSpec) bool {
	return width == spec.Width && height == spec.Height
}

// validateMaxDimensions checks if the image is within max dimensions.
func validateMaxDimensions(width, height int, spec contentconfig.ImageSpec) bool {
	return width <= spec.MaxWidth && height <= spec.MaxHeight
}

// validateMagicBytes checks if the file content matches the declared content type.
func validateMagicBytes(content []byte, contentType string) bool {
	expected, ok := magicBytes[contentType]
	if !ok {
		return false
	}
	if len(content) < len(expected) {
		return false
	}
	return bytes.HasPrefix(content, expected)
}

// ========== Legacy functions (for backward compatibility) ==========

// ValidateFile validates an uploaded file against the image specifications.
// Deprecated: Use type-specific validators (ValidateStoreLogo, ValidateProductMain, ValidateProductDetail)
func ValidateFile(file multipart.File, header *multipart.FileHeader, imageType ImageType) ValidationResult {
	switch imageType {
	case ImageTypeStoreLogo:
		return ValidateStoreLogo(file, header)
	case ImageTypeProductMain:
		return ValidateProductMain(file, header)
	case ImageTypeProductDetail:
		return ValidateProductDetail(file, header)
	default:
		return ValidationResult{
			Valid:        false,
			ErrorCode:    "VALIDATION_INVALID_IMAGE_TYPE",
			ErrorMessage: "Unknown image type",
		}
	}
}

// validateDimensions is kept for backward compatibility.
// Deprecated: Use validateExactDimensions or validateMaxDimensions
func validateDimensions(width, height int, imageType ImageType, spec contentconfig.ImageSpec) bool {
	switch imageType {
	case ImageTypeProductMain, ImageTypeStoreLogo:
		return validateExactDimensions(width, height, spec)
	case ImageTypeProductDetail:
		return validateMaxDimensions(width, height, spec)
	default:
		return false
	}
}
