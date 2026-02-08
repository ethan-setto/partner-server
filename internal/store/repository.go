package store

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
	StoresMerchantIDIndexName = "MerchantIDIndex"
	StoresUserIDIndexName     = "UserIDIndex" // Partner user_id 기반 조회
)

type Store struct {
	StoreID     string `json:"store_id" dynamodbav:"store_id"`
	UserID      string `json:"user_id" dynamodbav:"user_id"`         // Partner user_id (소유자) - Wallet user_id와 별개
	MerchantID  string `json:"merchant_id" dynamodbav:"merchant_id"` // Wallet merchant_id (결제 연동)
	Name        string `json:"name" dynamodbav:"name"`
	LogoURL     string `json:"logo_url,omitempty" dynamodbav:"logo_url,omitempty"`
	BannerURL   string `json:"banner_url,omitempty" dynamodbav:"banner_url,omitempty"`
	Description string `json:"description,omitempty" dynamodbav:"description,omitempty"`
	Category    string `json:"category,omitempty" dynamodbav:"category,omitempty"`
	Status      string `json:"status" dynamodbav:"status"`
	CreatedAt   int64  `json:"created_at" dynamodbav:"created_at"`
	UpdatedAt   int64  `json:"updated_at" dynamodbav:"updated_at"`
}

type CreateStoreRequest struct {
	UserID           string `json:"-"`                            // Partner user_id (handler에서 세션에서 추출하여 설정)
	MerchantID       string `json:"merchant_id"`                  // Wallet merchant_id (handler에서 설정)
	Name             string `json:"name"`                         // 상점명
	LogoURL          string `json:"logo_url,omitempty"`
	BannerURL        string `json:"banner_url,omitempty"`
	Description      string `json:"description,omitempty"`
	Category         string `json:"category,omitempty"`
	PayoutEVMAddress string `json:"payout_evm_address"`           // 정산받을 EVM 주소 (필수)
	PayoutSVMAddress string `json:"payout_svm_address,omitempty"` // Solana 정산 주소 (선택)
}

type UpdateStoreRequest struct {
	Name        *string `json:"name,omitempty"`
	LogoURL     *string `json:"logo_url,omitempty"`
	BannerURL   *string `json:"banner_url,omitempty"`
	Description *string `json:"description,omitempty"`
	Category    *string `json:"category,omitempty"`
	Status      *string `json:"status,omitempty"`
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

func (r *Repository) GetByID(ctx context.Context, storeID string) (*Store, error) {
	output, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"store_id": &types.AttributeValueMemberS{Value: storeID},
		},
	})
	if err != nil {
		return nil, err
	}

	if output.Item == nil {
		return nil, ErrStoreNotFound
	}

	var store Store
	if err := attributevalue.UnmarshalMap(output.Item, &store); err != nil {
		return nil, err
	}

	if store.Status == "deleted" {
		return nil, ErrStoreNotFound
	}

	return &store, nil
}

func (r *Repository) ListByMerchantID(ctx context.Context, merchantID string) ([]*Store, error) {
	output, err := r.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.tableName),
		IndexName:              aws.String(StoresMerchantIDIndexName),
		KeyConditionExpression: aws.String("merchant_id = :merchant_id"),
		FilterExpression:       aws.String("#status = :active"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":merchant_id": &types.AttributeValueMemberS{Value: merchantID},
			":active":      &types.AttributeValueMemberS{Value: "active"},
		},
	})
	if err != nil {
		return nil, err
	}

	var stores []*Store
	if err := attributevalue.UnmarshalListOfMaps(output.Items, &stores); err != nil {
		return nil, err
	}

	return stores, nil
}

// CountByUserID returns the count of active stores owned by a Partner user.
// Used for enforcing max stores per user limit.
func (r *Repository) CountByUserID(ctx context.Context, userID string) (int, error) {
	output, err := r.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.tableName),
		IndexName:              aws.String(StoresUserIDIndexName),
		KeyConditionExpression: aws.String("user_id = :user_id"),
		FilterExpression:       aws.String("#status = :active"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":user_id": &types.AttributeValueMemberS{Value: userID},
			":active":  &types.AttributeValueMemberS{Value: "active"},
		},
		Select: types.SelectCount,
	})
	if err != nil {
		return 0, err
	}

	return int(output.Count), nil
}

// ListByUserID returns all active stores owned by a Partner user.
// userID: Partner user_id (NOT Wallet user_id)
func (r *Repository) ListByUserID(ctx context.Context, userID string) ([]*Store, error) {
	output, err := r.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.tableName),
		IndexName:              aws.String(StoresUserIDIndexName),
		KeyConditionExpression: aws.String("user_id = :user_id"),
		FilterExpression:       aws.String("#status = :active"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":user_id": &types.AttributeValueMemberS{Value: userID},
			":active":  &types.AttributeValueMemberS{Value: "active"},
		},
	})
	if err != nil {
		return nil, err
	}

	var stores []*Store
	if err := attributevalue.UnmarshalListOfMaps(output.Items, &stores); err != nil {
		return nil, err
	}

	return stores, nil
}

func (r *Repository) Create(ctx context.Context, req *CreateStoreRequest) (*Store, error) {
	now := time.Now().UnixMilli()
	store := &Store{
		StoreID:     util.NewULID(),
		UserID:      req.UserID,     // Partner user_id (소유자)
		MerchantID:  req.MerchantID, // Wallet merchant_id (결제 연동)
		Name:        req.Name,
		LogoURL:     req.LogoURL,
		BannerURL:   req.BannerURL,
		Description: req.Description,
		Category:    req.Category,
		Status:      "active",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	item, err := attributevalue.MarshalMap(store)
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

	return store, nil
}

func (r *Repository) Update(ctx context.Context, storeID string, req *UpdateStoreRequest) (*Store, error) {
	// Build update expression dynamically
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
	if req.LogoURL != nil {
		updateExpr += ", logo_url = :logo_url"
		exprAttrValues[":logo_url"] = &types.AttributeValueMemberS{Value: *req.LogoURL}
	}
	if req.BannerURL != nil {
		updateExpr += ", banner_url = :banner_url"
		exprAttrValues[":banner_url"] = &types.AttributeValueMemberS{Value: *req.BannerURL}
	}
	if req.Description != nil {
		updateExpr += ", description = :description"
		exprAttrValues[":description"] = &types.AttributeValueMemberS{Value: *req.Description}
	}
	if req.Category != nil {
		updateExpr += ", category = :category"
		exprAttrValues[":category"] = &types.AttributeValueMemberS{Value: *req.Category}
	}
	if req.Status != nil {
		updateExpr += ", #status = :status"
		exprAttrValues[":status"] = &types.AttributeValueMemberS{Value: *req.Status}
	}

	output, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"store_id": &types.AttributeValueMemberS{Value: storeID},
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

	var store Store
	if err := attributevalue.UnmarshalMap(output.Attributes, &store); err != nil {
		return nil, err
	}

	return &store, nil
}

func (r *Repository) Delete(ctx context.Context, storeID string) error {
	_, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.tableName),
		Key: map[string]types.AttributeValue{
			"store_id": &types.AttributeValueMemberS{Value: storeID},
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
