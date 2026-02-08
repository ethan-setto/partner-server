// Package localseed provides local-only seed data management for Partner Server.
//
// SECURITY: All functions in this package only execute in "local" environment.
//
// Configuration is loaded from aws_resources.yaml - Single Source of Truth for:
// - Secrets Manager secret names
//
// Partner Server는 KMS를 직접 사용하지 않음 (Wallet Server가 관리)
// Secrets Manager 사용:
// - partner/partner-key: Wallet Server 호출용 API Key
package localseed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	smtypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	"github.com/setto-labs/server-modules-go/logger"
	"go.uber.org/zap"
)

// ErrNotLocalEnv is returned when attempting to run seed in non-local environment.
var ErrNotLocalEnv = errors.New("localseed: not local environment")

// SeedAll runs all seed functions for local development.
// SECURITY: Only runs in "local" environment.
func SeedAll(ctx context.Context, smClient *secretsmanager.Client, env string) error {
	// SECURITY: Double-check environment
	if env != "local" {
		return ErrNotLocalEnv
	}

	log := logger.Get()
	log.Info("localseed: starting Partner Server seed data setup")

	// Load AWS resources configuration from aws_resources.yaml
	resources, err := LoadAWSResources()
	if err != nil {
		return fmt.Errorf("load aws_resources.yaml: %w", err)
	}
	log.Debug("localseed: loaded aws_resources.yaml",
		zap.Int("secrets", len(resources.SecretsManager)))

	// Seed Partner key
	if err := seedPartnerKey(ctx, smClient); err != nil {
		return fmt.Errorf("seed partner key: %w", err)
	}

	log.Info("localseed: all seed data completed")
	return nil
}

// getSecretsDir returns the path to the secrets directory.
func getSecretsDir() (string, error) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("failed to get current file path")
	}
	return filepath.Join(filepath.Dir(filename), "secrets"), nil
}

// seedPartnerKey creates the partner-key secret from file.
func seedPartnerKey(ctx context.Context, smClient *secretsmanager.Client) error {
	log := logger.Get()
	secretName := "partner/partner-key"

	// Check if secret already exists
	exists, err := secretExists(ctx, smClient, secretName)
	if err != nil {
		return err
	}
	if exists {
		log.Info("localseed: secret already exists, skipping", zap.String("name", secretName))
		return nil
	}

	// Get secrets directory
	secretsDir, err := getSecretsDir()
	if err != nil {
		return err
	}

	// Read file
	filePath := filepath.Join(secretsDir, "partner-key.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read partner key file %s: %w", filePath, err)
	}

	// Parse JSON to get key value
	var keyData struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &keyData); err != nil {
		return fmt.Errorf("parse partner key JSON: %w", err)
	}

	// Create secret (store only the key value, not the JSON)
	_, err = smClient.CreateSecret(ctx, &secretsmanager.CreateSecretInput{
		Name:         aws.String(secretName),
		SecretString: aws.String(keyData.Key),
	})
	if err != nil {
		return fmt.Errorf("create secret: %w", err)
	}

	log.Info("localseed: secret created", zap.String("name", secretName))
	return nil
}

// secretExists checks if a secret exists in Secrets Manager.
func secretExists(ctx context.Context, smClient *secretsmanager.Client, name string) (bool, error) {
	_, err := smClient.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{
		SecretId: aws.String(name),
	})
	if err != nil {
		var notFound *smtypes.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
