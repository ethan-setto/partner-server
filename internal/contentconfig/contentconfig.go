// Package contentconfig provides content-related configuration loaded from YAML.
// 서버 시작 시 한 번 로드하여 사용
package contentconfig

import (
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

// Config 전체 컨텐츠 설정 구조체
type Config struct {
	Business       BusinessConfig       `yaml:"business"`
	ProductConfig  ProductConfigSection `yaml:"product"`
	Image          ImageConfig          `yaml:"image"`
	Limits         LimitsConfig         `yaml:"limits"`
}

// BusinessConfig 비즈니스 제한 설정
type BusinessConfig struct {
	MaxStoresPerUser    int `yaml:"max_stores_per_user"`
	MaxProductsPerStore int `yaml:"max_products_per_store"`
}

// ProductConfigSection 상품/가격 관련 설정
type ProductConfigSection struct {
	Price PriceLimits `yaml:"price"`
	Stock StockConfig `yaml:"stock"`
}

type PriceLimits struct {
	Min float64 `yaml:"min"` // USD
	Max float64 `yaml:"max"` // USD
}

type StockConfig struct {
	Unlimited int `yaml:"unlimited"` // 무제한을 나타내는 값 (기본: -1)
}

// ImageConfig 이미지 업로드 설정
type ImageConfig struct {
	MaxUploadSizeMB     int              `yaml:"max_upload_size_mb"`
	AllowedContentTypes []string         `yaml:"allowed_content_types"`
	Specs               ImageSpecsConfig `yaml:"specs"`
}

// ImageSpecsConfig 이미지 타입별 규격
type ImageSpecsConfig struct {
	ProductMain   ImageSpec `yaml:"product_main"`
	ProductDetail ImageSpec `yaml:"product_detail"`
	StoreLogo     ImageSpec `yaml:"store_logo"`
}

// ImageSpec 개별 이미지 타입 규격
type ImageSpec struct {
	MaxCount         int `yaml:"max_count"`
	Width            int `yaml:"width,omitempty"`              // exact width (product_main, store_logo)
	Height           int `yaml:"height,omitempty"`             // exact height (product_main, store_logo)
	MaxWidth         int `yaml:"max_width,omitempty"`          // max width (product_detail)
	MaxHeight        int `yaml:"max_height,omitempty"`         // max height (product_detail)
	MaxFileSizeMB    int `yaml:"max_file_size_mb"`             // 일반 이미지 최대 크기
	GIFMaxFileSizeMB int `yaml:"gif_max_file_size_mb,omitempty"` // GIF 최대 크기 (product_detail만)
}

// LimitsConfig 필드 길이 제한 설정
type LimitsConfig struct {
	Store   StoreLimits   `yaml:"store"`
	Product ProductLimits `yaml:"product"`
	URL     URLLimits     `yaml:"url"`
	Address AddressLimits `yaml:"address"`
}

type StoreLimits struct {
	Name        MinMaxLimit `yaml:"name"`
	Description MaxLimit    `yaml:"description"`
	Category    MaxLimit    `yaml:"category"`
}

type ProductLimits struct {
	Name          MinMaxLimit `yaml:"name"`
	Description   MaxLimit    `yaml:"description"`
	Tag           MaxLimit    `yaml:"tag"`
	MainImageURLs MaxLimit    `yaml:"main_image_urls"`
	DetailURLs    MaxLimit    `yaml:"detail_urls"`
}

type URLLimits struct {
	Max int `yaml:"max"`
}

type AddressLimits struct {
	EVM EVMLimits `yaml:"evm"`
	SVM SVMLimits `yaml:"svm"`
}

type EVMLimits struct {
	Length int `yaml:"length"`
}

type SVMLimits struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

type MinMaxLimit struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

type MaxLimit struct {
	Max int `yaml:"max"`
}

var (
	config *Config
	once   sync.Once
)

// Load 설정 파일을 로드합니다. 서버 시작 시 한 번 호출.
func Load(filePath string) error {
	var loadErr error
	once.Do(func() {
		data, err := os.ReadFile(filePath)
		if err != nil {
			loadErr = err
			return
		}

		var cfg Config
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			loadErr = err
			return
		}

		config = &cfg
	})
	return loadErr
}

// Get 로드된 설정을 반환합니다. Load() 호출 후 사용.
func Get() *Config {
	return config
}

// Limits 편의 함수: limits 설정 직접 접근
func Limits() *LimitsConfig {
	if config == nil {
		return nil
	}
	return &config.Limits
}

// Business 편의 함수: business 설정 직접 접근
func Business() *BusinessConfig {
	if config == nil {
		return nil
	}
	return &config.Business
}

// MaxStoresPerUser 사용자당 최대 스토어 수 (기본값: 3)
func MaxStoresPerUser() int {
	if config == nil || config.Business.MaxStoresPerUser <= 0 {
		return 3
	}
	return config.Business.MaxStoresPerUser
}

// MaxProductsPerStore 스토어당 최대 상품 수 (기본값: 100)
func MaxProductsPerStore() int {
	if config == nil || config.Business.MaxProductsPerStore <= 0 {
		return 100
	}
	return config.Business.MaxProductsPerStore
}

// ProductPriceMin 최소 상품 가격 USD (기본값: 1.00)
func ProductPriceMin() float64 {
	if config == nil || config.ProductConfig.Price.Min <= 0 {
		return 1.00
	}
	return config.ProductConfig.Price.Min
}

// ProductPriceMax 최대 상품 가격 USD (기본값: 3000.00)
func ProductPriceMax() float64 {
	if config == nil || config.ProductConfig.Price.Max <= 0 {
		return 3000.00
	}
	return config.ProductConfig.Price.Max
}

// StockUnlimited 무제한 재고를 나타내는 값 (기본값: -1)
func StockUnlimited() int {
	if config == nil {
		return -1
	}
	return config.ProductConfig.Stock.Unlimited
}

// ProductNameMin 상품명 최소 길이 (기본값: 3)
func ProductNameMin() int {
	if config == nil || config.Limits.Product.Name.Min <= 0 {
		return 3
	}
	return config.Limits.Product.Name.Min
}

// ProductNameMax 상품명 최대 길이 (기본값: 20)
func ProductNameMax() int {
	if config == nil || config.Limits.Product.Name.Max <= 0 {
		return 20
	}
	return config.Limits.Product.Name.Max
}

// ProductDescriptionMax 상품 설명 최대 길이 (기본값: 500)
func ProductDescriptionMax() int {
	if config == nil || config.Limits.Product.Description.Max <= 0 {
		return 500
	}
	return config.Limits.Product.Description.Max
}

// ProductTagMax 상품 태그 최대 길이 (기본값: 20)
func ProductTagMax() int {
	if config == nil || config.Limits.Product.Tag.Max <= 0 {
		return 20
	}
	return config.Limits.Product.Tag.Max
}

// ProductMainImageURLsMax 상품 메인 이미지 최대 개수 (기본값: 3)
func ProductMainImageURLsMax() int {
	if config == nil || config.Limits.Product.MainImageURLs.Max <= 0 {
		return 3
	}
	return config.Limits.Product.MainImageURLs.Max
}

// ProductDetailURLsMax 상품 상세 이미지 최대 개수 (기본값: 5)
func ProductDetailURLsMax() int {
	if config == nil || config.Limits.Product.DetailURLs.Max <= 0 {
		return 5
	}
	return config.Limits.Product.DetailURLs.Max
}

// ==================== Image Config ====================

// ImageSpecs 이미지 규격 설정 직접 접근
func ImageSpecs() *ImageSpecsConfig {
	if config == nil {
		return nil
	}
	return &config.Image.Specs
}

// ImageAllowedContentTypes 허용된 이미지 타입 목록
func ImageAllowedContentTypes() []string {
	if config == nil || len(config.Image.AllowedContentTypes) == 0 {
		return []string{"image/jpeg", "image/png", "image/gif"}
	}
	return config.Image.AllowedContentTypes
}

// ImageMaxUploadSizeMB 최대 업로드 크기 MB (기본값: 10)
func ImageMaxUploadSizeMB() int {
	if config == nil || config.Image.MaxUploadSizeMB <= 0 {
		return 10
	}
	return config.Image.MaxUploadSizeMB
}

// ProductMainImageSpec 상품 메인 이미지 규격
func ProductMainImageSpec() ImageSpec {
	if config == nil {
		return ImageSpec{
			MaxCount:      3,
			Width:         1024,
			Height:        1280,
			MaxFileSizeMB: 5,
		}
	}
	return config.Image.Specs.ProductMain
}

// ProductDetailImageSpec 상품 상세 이미지 규격
func ProductDetailImageSpec() ImageSpec {
	if config == nil {
		return ImageSpec{
			MaxCount:         5,
			MaxWidth:         1024,
			MaxHeight:        8192,
			MaxFileSizeMB:    10,
			GIFMaxFileSizeMB: 20,
		}
	}
	return config.Image.Specs.ProductDetail
}

// StoreLogoImageSpec 스토어 로고 이미지 규격
func StoreLogoImageSpec() ImageSpec {
	if config == nil {
		return ImageSpec{
			MaxCount:      1,
			Width:         512,
			Height:        512,
			MaxFileSizeMB: 2,
		}
	}
	return config.Image.Specs.StoreLogo
}
