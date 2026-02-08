package product

import (
	"context"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	shareddb "github.com/setto-labs/server-modules-go/dynamodb"
	"github.com/setto-labs/server-modules-go/util"
)

const (
	ProductsStoreIDIndexName = "StoreIDIndex"
)

type Product struct {
	ProductID     string   `json:"product_id" dynamodbav:"product_id"`
	StoreID       string   `json:"store_id" dynamodbav:"store_id"`
	Name          string   `json:"name" dynamodbav:"name"`
	Description   string   `json:"description,omitempty" dynamodbav:"description,omitempty"`
	Price         string   `json:"price" dynamodbav:"price"`
	MainImageURLs []string `json:"main_image_urls,omitempty" dynamodbav:"main_image_urls,omitempty"`
	DetailURLs    []string `json:"detail_urls,omitempty" dynamodbav:"detail_urls,omitempty"`
	Tag           string   `json:"tag,omitempty" dynamodbav:"tag,omitempty"`
	Category      string   `json:"category,omitempty" dynamodbav:"category,omitempty"`
	Stock         int      `json:"stock" dynamodbav:"stock"`
	Status        string   `json:"status" dynamodbav:"status"`
	CreatedAt     int64    `json:"created_at" dynamodbav:"created_at"`
	UpdatedAt     int64    `json:"updated_at" dynamodbav:"updated_at"`
}

type CreateProductRequest struct {
	StoreID       string   `json:"store_id"`
	Name          string   `json:"name"`                      // 상품명 (3~20자)
	Description   string   `json:"description,omitempty"`     // 상품 설명 (0~500자)
	Price         string   `json:"price"`                     // 가격 (USD) $1~$3000
	MainImageURLs []string `json:"main_image_urls,omitempty"` // 상품 메인 이미지 (최대 3개)
	DetailURLs    []string `json:"detail_urls,omitempty"`     // 상세 이미지 (최대 5개)
	Tag           string   `json:"tag,omitempty"`             // 태그 (최대 20자)
	Category      string   `json:"category,omitempty"`        // 상품 카테고리 (분류용)
	Stock         int      `json:"stock"`                     // -1: 무제한, 0 이상: 재고 수량
}

type UpdateProductRequest struct {
	Name          *string   `json:"name,omitempty"`
	Description   *string   `json:"description,omitempty"`
	MainImageURLs *[]string `json:"main_image_urls,omitempty"`
	DetailURLs    *[]string `json:"detail_urls,omitempty"`
	Tag           *string   `json:"tag,omitempty"`
	Category      *string   `json:"category,omitempty"`
	Stock         *int      `json:"stock,omitempty"`
	Status        *string   `json:"status,omitempty"`
}

type Repository struct {
	db        *shareddb.Client
	tableName string
}

func NewRepository(db *shareddb.Client, tableName string) *Repository {
	return &Repository{
		db:        db,
		tableName: tableName,
	}
}

func (r *Repository) GetByID(ctx context.Context, productID string) (*Product, error) {
	output, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
	})
	if err != nil {
		return nil, err
	}

	if output.Item == nil {
		return nil, ErrProductNotFound
	}

	var product Product
	if err := attributevalue.UnmarshalMap(output.Item, &product); err != nil {
		return nil, err
	}

	if product.Status == "deleted" {
		return nil, ErrProductNotFound
	}

	return &product, nil
}

// CountByStoreID returns the count of active products in a store
func (r *Repository) CountByStoreID(ctx context.Context, storeID string) (int, error) {
	output, err := r.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.tableName),
		IndexName:              aws.String(ProductsStoreIDIndexName),
		KeyConditionExpression: aws.String("store_id = :store_id"),
		FilterExpression:       aws.String("#status = :active"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":store_id": &types.AttributeValueMemberS{Value: storeID},
			":active":   &types.AttributeValueMemberS{Value: "active"},
		},
		Select: types.SelectCount,
	})
	if err != nil {
		return 0, err
	}

	return int(output.Count), nil
}

// ListByStoreID returns products for a store
// includeInactive=true: active + inactive (크리에이터용)
// includeInactive=false: active only (일반 사용자용)
func (r *Repository) ListByStoreID(ctx context.Context, storeID string, includeInactive bool) ([]*Product, error) {
	input := &dynamodb.QueryInput{
		TableName:              aws.String(r.tableName),
		IndexName:              aws.String(ProductsStoreIDIndexName),
		KeyConditionExpression: aws.String("store_id = :store_id"),
	}

	if includeInactive {
		// active + inactive (deleted 제외)
		input.FilterExpression = aws.String("#status <> :deleted")
		input.ExpressionAttributeNames = map[string]string{
			"#status": "status",
		}
		input.ExpressionAttributeValues = map[string]types.AttributeValue{
			":store_id": &types.AttributeValueMemberS{Value: storeID},
			":deleted":  &types.AttributeValueMemberS{Value: "deleted"},
		}
	} else {
		// active only
		input.FilterExpression = aws.String("#status = :active")
		input.ExpressionAttributeNames = map[string]string{
			"#status": "status",
		}
		input.ExpressionAttributeValues = map[string]types.AttributeValue{
			":store_id": &types.AttributeValueMemberS{Value: storeID},
			":active":   &types.AttributeValueMemberS{Value: "active"},
		}
	}

	output, err := r.db.Query(ctx, input)
	if err != nil {
		return nil, err
	}

	var products []*Product
	if err := attributevalue.UnmarshalListOfMaps(output.Items, &products); err != nil {
		return nil, err
	}

	return products, nil
}

func (r *Repository) Create(ctx context.Context, req *CreateProductRequest) (*Product, error) {
	now := time.Now().UnixMilli()
	product := &Product{
		ProductID:     util.NewULID(),
		StoreID:       req.StoreID,
		Name:          req.Name,
		Description:   req.Description,
		Price:         req.Price,
		MainImageURLs: req.MainImageURLs,
		DetailURLs:    req.DetailURLs,
		Tag:           req.Tag,
		Category:      req.Category,
		Stock:         req.Stock,
		Status:        "active",
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	item, err := attributevalue.MarshalMap(product)
	if err != nil {
		return nil, err
	}

	_, err = r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(r.tableName),
		Item:      item,
	})
	if err != nil {
		return nil, err
	}

	return product, nil
}

func (r *Repository) Update(ctx context.Context, productID string, req *UpdateProductRequest) (*Product, error) {
	updateExpr := "SET updated_at = :updated_at"
	exprAttrValues := map[string]types.AttributeValue{
		":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
		":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
	}
	exprAttrNames := map[string]string{
		"#status": "status",
	}

	if req.Name != nil {
		updateExpr += ", #name = :name"
		exprAttrValues[":name"] = &types.AttributeValueMemberS{Value: *req.Name}
		exprAttrNames["#name"] = "name"
	}
	if req.Description != nil {
		updateExpr += ", description = :description"
		exprAttrValues[":description"] = &types.AttributeValueMemberS{Value: *req.Description}
	}
	if req.MainImageURLs != nil {
		av, _ := attributevalue.MarshalList(*req.MainImageURLs)
		updateExpr += ", main_image_urls = :main_image_urls"
		exprAttrValues[":main_image_urls"] = &types.AttributeValueMemberL{Value: av}
	}
	if req.DetailURLs != nil {
		av, _ := attributevalue.MarshalList(*req.DetailURLs)
		updateExpr += ", detail_urls = :detail_urls"
		exprAttrValues[":detail_urls"] = &types.AttributeValueMemberL{Value: av}
	}
	if req.Tag != nil {
		// NONE 포함 태그 값 그대로 저장
		updateExpr += ", tag = :tag"
		exprAttrValues[":tag"] = &types.AttributeValueMemberS{Value: *req.Tag}
	}
	if req.Category != nil {
		updateExpr += ", category = :category"
		exprAttrValues[":category"] = &types.AttributeValueMemberS{Value: *req.Category}
	}
	if req.Stock != nil {
		updateExpr += ", stock = :stock"
		exprAttrValues[":stock"] = &types.AttributeValueMemberN{Value: strconv.Itoa(*req.Stock)}
	}
	if req.Status != nil {
		updateExpr += ", #status = :status"
		exprAttrValues[":status"] = &types.AttributeValueMemberS{Value: *req.Status}
	}

	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression:          aws.String(updateExpr),
		ExpressionAttributeValues: exprAttrValues,
		ExpressionAttributeNames:  exprAttrNames,
		ConditionExpression:       aws.String("#status <> :deleted"),
		ReturnValues:              types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var product Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &product); err != nil {
		return nil, err
	}

	return &product, nil
}

func (r *Repository) Delete(ctx context.Context, productID string) error {
	_, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET #status = :deleted, updated_at = :updated_at"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
		},
	})
	return err
}

// ========== Image Array Operations ==========

// AppendMainImageURL appends a URL to main_image_urls array.
// Returns the updated product.
func (r *Repository) AppendMainImageURL(ctx context.Context, productID, url string) (*Product, error) {
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET main_image_urls = list_append(if_not_exists(main_image_urls, :empty_list), :url), updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":url":        &types.AttributeValueMemberL{Value: []types.AttributeValue{&types.AttributeValueMemberS{Value: url}}},
			":empty_list": &types.AttributeValueMemberL{Value: []types.AttributeValue{}},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var product Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &product); err != nil {
		return nil, err
	}
	return &product, nil
}

// RemoveMainImageByIndex removes an image from main_image_urls array by index.
// Returns the removed URL and the updated product.
func (r *Repository) RemoveMainImageByIndex(ctx context.Context, productID string, index int) (removedURL string, updatedProduct *Product, err error) {
	// First get current product
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return "", nil, err
	}

	// Validate index
	if index < 0 || index >= len(product.MainImageURLs) {
		return "", nil, ErrInvalidImageIndex
	}

	// Store URL for S3 deletion
	removedURL = product.MainImageURLs[index]

	// Remove by index
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("REMOVE main_image_urls[" + strconv.Itoa(index) + "] SET updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return "", nil, err
	}

	var updated Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updated); err != nil {
		return "", nil, err
	}
	return removedURL, &updated, nil
}

// SwapMainImageURLs swaps two elements in main_image_urls array.
// Returns the updated product.
func (r *Repository) SwapMainImageURLs(ctx context.Context, productID string, indexA, indexB int) (*Product, error) {
	// First get current product
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return nil, err
	}

	// Validate indices
	if indexA < 0 || indexA >= len(product.MainImageURLs) ||
		indexB < 0 || indexB >= len(product.MainImageURLs) {
		return nil, ErrInvalidImageIndex
	}

	if indexA == indexB {
		return product, nil // No-op
	}

	// Swap in memory
	product.MainImageURLs[indexA], product.MainImageURLs[indexB] = product.MainImageURLs[indexB], product.MainImageURLs[indexA]

	// Update entire array
	av, _ := attributevalue.MarshalList(product.MainImageURLs)
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET main_image_urls = :urls, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":urls":       &types.AttributeValueMemberL{Value: av},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var updatedProduct Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updatedProduct); err != nil {
		return nil, err
	}
	return &updatedProduct, nil
}

// AppendDetailURL appends a URL to detail_urls array.
func (r *Repository) AppendDetailURL(ctx context.Context, productID, url string) (*Product, error) {
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET detail_urls = list_append(if_not_exists(detail_urls, :empty_list), :url), updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":url":        &types.AttributeValueMemberL{Value: []types.AttributeValue{&types.AttributeValueMemberS{Value: url}}},
			":empty_list": &types.AttributeValueMemberL{Value: []types.AttributeValue{}},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var product Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &product); err != nil {
		return nil, err
	}
	return &product, nil
}

// RemoveDetailByIndex removes an image from detail_urls array by index.
// Returns the removed URL and the updated product.
func (r *Repository) RemoveDetailByIndex(ctx context.Context, productID string, index int) (removedURL string, updatedProduct *Product, err error) {
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return "", nil, err
	}

	// Validate index
	if index < 0 || index >= len(product.DetailURLs) {
		return "", nil, ErrInvalidImageIndex
	}

	// Store URL for S3 deletion
	removedURL = product.DetailURLs[index]

	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("REMOVE detail_urls[" + strconv.Itoa(index) + "] SET updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return "", nil, err
	}

	var updated Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updated); err != nil {
		return "", nil, err
	}
	return removedURL, &updated, nil
}

// SwapDetailURLs swaps two elements in detail_urls array.
func (r *Repository) SwapDetailURLs(ctx context.Context, productID string, indexA, indexB int) (*Product, error) {
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return nil, err
	}

	if indexA < 0 || indexA >= len(product.DetailURLs) ||
		indexB < 0 || indexB >= len(product.DetailURLs) {
		return nil, ErrInvalidImageIndex
	}

	if indexA == indexB {
		return product, nil
	}

	product.DetailURLs[indexA], product.DetailURLs[indexB] = product.DetailURLs[indexB], product.DetailURLs[indexA]

	av, _ := attributevalue.MarshalList(product.DetailURLs)
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET detail_urls = :urls, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":urls":       &types.AttributeValueMemberL{Value: av},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var updatedProduct Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updatedProduct); err != nil {
		return nil, err
	}
	return &updatedProduct, nil
}

// ReplaceMainImageByIndex replaces an image at the given index with a new URL.
// Returns the old URL (for S3 deletion) and the updated product.
func (r *Repository) ReplaceMainImageByIndex(ctx context.Context, productID string, index int, newURL string) (oldURL string, updatedProduct *Product, err error) {
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return "", nil, err
	}

	// Validate index
	if index < 0 || index >= len(product.MainImageURLs) {
		return "", nil, ErrInvalidImageIndex
	}

	// Store old URL for S3 deletion
	oldURL = product.MainImageURLs[index]

	// Replace using SET with index
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET main_image_urls[" + strconv.Itoa(index) + "] = :url, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":url":        &types.AttributeValueMemberS{Value: newURL},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return "", nil, err
	}

	var replaced Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &replaced); err != nil {
		return "", nil, err
	}
	return oldURL, &replaced, nil
}

// ReplaceDetailByIndex replaces a detail image at the given index with a new URL.
// Returns the old URL (for S3 deletion) and the updated product.
func (r *Repository) ReplaceDetailByIndex(ctx context.Context, productID string, index int, newURL string) (oldURL string, updatedProduct *Product, err error) {
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return "", nil, err
	}

	// Validate index
	if index < 0 || index >= len(product.DetailURLs) {
		return "", nil, ErrInvalidImageIndex
	}

	// Store old URL for S3 deletion
	oldURL = product.DetailURLs[index]

	// Replace using SET with index
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET detail_urls[" + strconv.Itoa(index) + "] = :url, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":url":        &types.AttributeValueMemberS{Value: newURL},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return "", nil, err
	}

	var replaced Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &replaced); err != nil {
		return "", nil, err
	}
	return oldURL, &replaced, nil
}

// RemoveMainImagesByIndexes removes multiple images from main_image_urls array by indexes.
// Indexes are processed in descending order to avoid index shifting issues.
// Returns the removed URLs (for S3 deletion) and the updated product.
func (r *Repository) RemoveMainImagesByIndexes(ctx context.Context, productID string, indexes []int) (removedURLs []string, updatedProduct *Product, err error) {
	// First get current product
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return nil, nil, err
	}

	// Validate all indexes and collect URLs
	removedURLs = make([]string, 0, len(indexes))
	for _, index := range indexes {
		if index < 0 || index >= len(product.MainImageURLs) {
			return nil, nil, ErrInvalidImageIndex
		}
		removedURLs = append(removedURLs, product.MainImageURLs[index])
	}

	// Sort indexes in descending order to avoid shifting issues
	sortedIndexes := make([]int, len(indexes))
	copy(sortedIndexes, indexes)
	for i := 0; i < len(sortedIndexes)-1; i++ {
		for j := i + 1; j < len(sortedIndexes); j++ {
			if sortedIndexes[i] < sortedIndexes[j] {
				sortedIndexes[i], sortedIndexes[j] = sortedIndexes[j], sortedIndexes[i]
			}
		}
	}

	// Remove from back to front in memory
	newURLs := make([]string, len(product.MainImageURLs))
	copy(newURLs, product.MainImageURLs)
	for _, index := range sortedIndexes {
		newURLs = append(newURLs[:index], newURLs[index+1:]...)
	}

	// Update entire array in DB
	av, _ := attributevalue.MarshalList(newURLs)
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET main_image_urls = :urls, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":urls":       &types.AttributeValueMemberL{Value: av},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, nil, err
	}

	var updated Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updated); err != nil {
		return nil, nil, err
	}
	return removedURLs, &updated, nil
}

// SetMainImageURLs replaces the entire main_image_urls array.
// All URLs must already exist in the current array (for security validation).
// Returns the updated product.
func (r *Repository) SetMainImageURLs(ctx context.Context, productID string, urls []string) (*Product, error) {
	// First get current product to validate URLs
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return nil, err
	}

	// Create a set of existing URLs for validation
	existingURLs := make(map[string]bool)
	for _, url := range product.MainImageURLs {
		existingURLs[url] = true
	}

	// Validate all provided URLs exist in current product
	for _, url := range urls {
		if !existingURLs[url] {
			return nil, ErrInvalidImageURL
		}
	}

	// Validate no duplicates
	seen := make(map[string]bool)
	for _, url := range urls {
		if seen[url] {
			return nil, ErrDuplicateURL
		}
		seen[url] = true
	}

	// Update entire array
	av, _ := attributevalue.MarshalList(urls)
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET main_image_urls = :urls, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":urls":       &types.AttributeValueMemberL{Value: av},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var updated Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updated); err != nil {
		return nil, err
	}
	return &updated, nil
}

// RemoveDetailsByIndexes removes multiple detail images by their indexes.
// Returns the removed URLs (for S3 cleanup) and the updated product.
func (r *Repository) RemoveDetailsByIndexes(ctx context.Context, productID string, indexes []int) (removedURLs []string, updatedProduct *Product, err error) {
	// First get current product
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return nil, nil, err
	}

	// Validate all indexes and collect URLs
	removedURLs = make([]string, 0, len(indexes))
	for _, index := range indexes {
		if index < 0 || index >= len(product.DetailURLs) {
			return nil, nil, ErrInvalidImageIndex
		}
		removedURLs = append(removedURLs, product.DetailURLs[index])
	}

	// Sort indexes in descending order to avoid shifting issues
	sortedIndexes := make([]int, len(indexes))
	copy(sortedIndexes, indexes)
	for i := 0; i < len(sortedIndexes)-1; i++ {
		for j := i + 1; j < len(sortedIndexes); j++ {
			if sortedIndexes[i] < sortedIndexes[j] {
				sortedIndexes[i], sortedIndexes[j] = sortedIndexes[j], sortedIndexes[i]
			}
		}
	}

	// Remove from back to front in memory
	newURLs := make([]string, len(product.DetailURLs))
	copy(newURLs, product.DetailURLs)
	for _, index := range sortedIndexes {
		newURLs = append(newURLs[:index], newURLs[index+1:]...)
	}

	// Update entire array in DB
	av, _ := attributevalue.MarshalList(newURLs)
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET detail_urls = :urls, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":urls":       &types.AttributeValueMemberL{Value: av},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, nil, err
	}

	var updated Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updated); err != nil {
		return nil, nil, err
	}
	return removedURLs, &updated, nil
}

// SetDetailURLs replaces the entire detail_urls array.
// All URLs must already exist in the current array (for security validation).
// Returns the updated product.
func (r *Repository) SetDetailURLs(ctx context.Context, productID string, urls []string) (*Product, error) {
	// First get current product to validate URLs
	product, err := r.GetByID(ctx, productID)
	if err != nil {
		return nil, err
	}

	// Create a set of existing URLs for validation
	existingURLs := make(map[string]bool)
	for _, url := range product.DetailURLs {
		existingURLs[url] = true
	}

	// Validate all provided URLs exist in current product
	for _, url := range urls {
		if !existingURLs[url] {
			return nil, ErrInvalidImageURL
		}
	}

	// Validate no duplicates
	seen := make(map[string]bool)
	for _, url := range urls {
		if seen[url] {
			return nil, ErrDuplicateURL
		}
		seen[url] = true
	}

	// Update entire array
	av, _ := attributevalue.MarshalList(urls)
	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"product_id": &types.AttributeValueMemberS{Value: productID},
		},
		UpdateExpression: aws.String("SET detail_urls = :urls, updated_at = :updated_at"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":urls":       &types.AttributeValueMemberL{Value: av},
			":updated_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().UnixMilli(), 10)},
			":deleted":    &types.AttributeValueMemberS{Value: "deleted"},
		},
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ConditionExpression: aws.String("#status <> :deleted"),
		ReturnValues:        types.ReturnValueAllNew,
	})
	if err != nil {
		return nil, err
	}

	var updated Product
	if err := attributevalue.UnmarshalMap(output.Attributes, &updated); err != nil {
		return nil, err
	}
	return &updated, nil
}
