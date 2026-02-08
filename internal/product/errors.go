package product

import "errors"

var (
	ErrProductNotFound   = errors.New("product not found")
	ErrImageNotFound     = errors.New("image not found in product")
	ErrInvalidImageIndex = errors.New("invalid image index")
	ErrInvalidImageURL   = errors.New("invalid image URL")
	ErrDuplicateURL      = errors.New("duplicate URL in array")
)
