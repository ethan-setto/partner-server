// Partner user and session repository (DynamoDB).
package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	shareddb "github.com/setto-labs/server-modules-go/dynamodb"
	"github.com/setto-labs/server-modules-go/util"
)

// User represents a partner user.
type User struct {
	UserID          string `dynamodbav:"user_id"`
	FirebaseUID     string `dynamodbav:"firebase_uid"`
	Email           string `dynamodbav:"email"`
	DisplayName     string `dynamodbav:"display_name,omitempty"`
	PhotoURL        string `dynamodbav:"photo_url,omitempty"`
	SettoUID        string `dynamodbav:"setto_uid,omitempty"`
	IsPhoneVerified bool   `dynamodbav:"is_phone_verified,omitempty"`
	Status          string `dynamodbav:"status"`
	CreatedAt       int64  `dynamodbav:"created_at"`
	UpdatedAt       int64  `dynamodbav:"updated_at"`
}

const (
	UserStatusActive   = "active"
	UserStatusInactive = "inactive"
)

// RefreshTokenRecord represents a stored refresh token.
type RefreshTokenRecord struct {
	TokenHash string `dynamodbav:"token_hash"`
	UserID    string `dynamodbav:"user_id"`
	ExpiresAt int64  `dynamodbav:"expires_at"`
	CreatedAt int64  `dynamodbav:"created_at"`
	TTL       int64  `dynamodbav:"ttl"` // DynamoDB TTL
}

// Repository manages partner users and sessions.
type Repository struct {
	db                 *shareddb.Client
	usersTable         string
	refreshTokensTable string
}

const (
	FirebaseUIDIndexName = "FirebaseUIDIndex"
)

// NewRepository creates a new auth repository.
func NewRepository(db *shareddb.Client, usersTable, refreshTokensTable string) *Repository {
	return &Repository{
		db:                 db,
		usersTable:         usersTable,
		refreshTokensTable: refreshTokensTable,
	}
}

// GetUserByID retrieves a user by user_id (primary key).
func (r *Repository) GetUserByID(ctx context.Context, userID string) (*User, error) {
	output, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.usersTable),
		Key: map[string]types.AttributeValue{
			"user_id": &types.AttributeValueMemberS{Value: userID},
		},
	})
	if err != nil {
		return nil, err
	}
	if output.Item == nil {
		return nil, nil
	}

	var user User
	if err := attributevalue.UnmarshalMap(output.Item, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUserByFirebaseUID retrieves a user by Firebase UID (GSI).
func (r *Repository) GetUserByFirebaseUID(ctx context.Context, firebaseUID string) (*User, error) {
	output, err := r.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.usersTable),
		IndexName:              aws.String(FirebaseUIDIndexName),
		KeyConditionExpression: aws.String("firebase_uid = :uid"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":uid": &types.AttributeValueMemberS{Value: firebaseUID},
		},
		Limit: aws.Int32(1),
	})
	if err != nil {
		return nil, err
	}
	if len(output.Items) == 0 {
		return nil, nil
	}

	var user User
	if err := attributevalue.UnmarshalMap(output.Items[0], &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// CreateUser creates a new partner user.
func (r *Repository) CreateUser(ctx context.Context, user *User) error {
	item, err := attributevalue.MarshalMap(user)
	if err != nil {
		return err
	}

	_, err = r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.usersTable),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(user_id)"),
	})
	return err
}

// UpdateUser updates user profile fields.
func (r *Repository) UpdateUser(ctx context.Context, userID string, displayName, photoURL string) error {
	now := time.Now().UnixMilli()
	_, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.usersTable),
		Key: map[string]types.AttributeValue{
			"user_id": &types.AttributeValueMemberS{Value: userID},
		},
		UpdateExpression: aws.String("SET display_name = :name, photo_url = :photo, updated_at = :now"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":name":  &types.AttributeValueMemberS{Value: displayName},
			":photo": &types.AttributeValueMemberS{Value: photoURL},
			":now":   &types.AttributeValueMemberN{Value: strconv.FormatInt(now, 10)},
		},
	})
	return err
}

// LinkSettoAccount links a Setto Wallet account to a partner user.
func (r *Repository) LinkSettoAccount(ctx context.Context, userID, settoUID string, isPhoneVerified bool) error {
	now := time.Now().UnixMilli()
	_, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.usersTable),
		Key: map[string]types.AttributeValue{
			"user_id": &types.AttributeValueMemberS{Value: userID},
		},
		UpdateExpression:    aws.String("SET setto_uid = :sid, is_phone_verified = :pv, updated_at = :now"),
		ConditionExpression: aws.String("attribute_exists(user_id)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":sid": &types.AttributeValueMemberS{Value: settoUID},
			":pv":  &types.AttributeValueMemberBOOL{Value: isPhoneVerified},
			":now": &types.AttributeValueMemberN{Value: strconv.FormatInt(now, 10)},
		},
	})
	return err
}

// UpdatePhoneVerified updates the phone verification status for a user.
func (r *Repository) UpdatePhoneVerified(ctx context.Context, userID string, verified bool) error {
	now := time.Now().UnixMilli()
	_, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.usersTable),
		Key: map[string]types.AttributeValue{
			"user_id": &types.AttributeValueMemberS{Value: userID},
		},
		UpdateExpression: aws.String("SET is_phone_verified = :pv, updated_at = :now"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pv":  &types.AttributeValueMemberBOOL{Value: verified},
			":now": &types.AttributeValueMemberN{Value: strconv.FormatInt(now, 10)},
		},
	})
	return err
}

// --- Session Repository (implements SessionRepository interface for Issuer) ---

// StoreRefreshToken stores a hashed refresh token.
func (r *Repository) StoreRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	now := time.Now().UnixMilli()
	record := RefreshTokenRecord{
		TokenHash: tokenHash,
		UserID:    userID,
		ExpiresAt: expiresAt.UnixMilli(),
		CreatedAt: now,
		TTL:       expiresAt.Unix() + 86400, // TTL: expires + 1 day buffer
	}

	item, err := attributevalue.MarshalMap(record)
	if err != nil {
		return err
	}

	_, err = r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(r.refreshTokensTable),
		Item:      item,
	})
	return err
}

// ValidateAndRotateRefreshToken validates old token and replaces with new.
// Returns user_id if valid.
func (r *Repository) ValidateAndRotateRefreshToken(ctx context.Context, oldHash, newHash string, newExpiresAt time.Time) (string, error) {
	// 1. Get old token
	output, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.refreshTokensTable),
		Key: map[string]types.AttributeValue{
			"token_hash": &types.AttributeValueMemberS{Value: oldHash},
		},
	})
	if err != nil {
		return "", err
	}
	if output.Item == nil {
		return "", ErrRefreshTokenInvalid
	}

	var record RefreshTokenRecord
	if err := attributevalue.UnmarshalMap(output.Item, &record); err != nil {
		return "", err
	}

	// Check expiration
	if time.Now().UnixMilli() > record.ExpiresAt {
		// Clean up expired token
		_ = r.DeleteRefreshToken(ctx, oldHash)
		return "", ErrRefreshTokenExpired
	}

	// 2. Delete old token
	if err := r.DeleteRefreshToken(ctx, oldHash); err != nil {
		return "", fmt.Errorf("delete old refresh token: %w", err)
	}

	// 3. Store new token
	if err := r.StoreRefreshToken(ctx, record.UserID, newHash, newExpiresAt); err != nil {
		return "", fmt.Errorf("store new refresh token: %w", err)
	}

	return record.UserID, nil
}

// DeleteRefreshTokensByUserID removes all refresh tokens for a user.
func (r *Repository) DeleteRefreshTokensByUserID(ctx context.Context, userID string) error {
	// Query by UserID GSI, then batch delete
	output, err := r.db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.refreshTokensTable),
		IndexName:              aws.String("UserIDIndex"),
		KeyConditionExpression: aws.String("user_id = :uid"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":uid": &types.AttributeValueMemberS{Value: userID},
		},
	})
	if err != nil {
		return err
	}

	for _, item := range output.Items {
		tokenHash, ok := item["token_hash"].(*types.AttributeValueMemberS)
		if !ok {
			continue
		}
		_ = r.DeleteRefreshToken(ctx, tokenHash.Value)
	}
	return nil
}

// DeleteRefreshToken removes a specific refresh token.
func (r *Repository) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: aws.String(r.refreshTokensTable),
		Key: map[string]types.AttributeValue{
			"token_hash": &types.AttributeValueMemberS{Value: tokenHash},
		},
	})
	return err
}

// EnsureUserFromFirebase looks up a user by Firebase UID, creating one if not found.
// Updates profile fields (name, photo) on each login.
func (r *Repository) EnsureUserFromFirebase(ctx context.Context, claims *FirebaseClaims) (*User, error) {
	// Look up by Firebase UID
	user, err := r.GetUserByFirebaseUID(ctx, claims.UID)
	if err != nil {
		return nil, err
	}

	if user != nil {
		// Update profile on login (name/photo may change)
		if claims.Name != user.DisplayName || claims.Picture != user.PhotoURL {
			_ = r.UpdateUser(ctx, user.UserID, claims.Name, claims.Picture)
			user.DisplayName = claims.Name
			user.PhotoURL = claims.Picture
		}
		return user, nil
	}

	// Create new user
	now := time.Now().UnixMilli()
	newUser := &User{
		UserID:      generateUserID(),
		FirebaseUID: claims.UID,
		Email:       claims.Email,
		DisplayName: claims.Name,
		PhotoURL:    claims.Picture,
		Status:      UserStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := r.CreateUser(ctx, newUser); err != nil {
		// Concurrent creation — try lookup again
		var condErr *types.ConditionalCheckFailedException
		if errors.As(err, &condErr) {
			return r.GetUserByFirebaseUID(ctx, claims.UID)
		}
		return nil, err
	}

	return newUser, nil
}

// generateUserID creates a ULID for new users.
func generateUserID() string {
	return util.NewULID()
}
