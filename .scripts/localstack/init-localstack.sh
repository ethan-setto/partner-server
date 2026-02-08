#!/bin/bash
# Partner Server LocalStack Initialization Script
# setto-server의 LocalStack이 이미 실행 중인 상태에서 partner 리소스 추가
#
# 사전 조건: setto-server/.scripts/local-run/local-run.sh 실행 완료
# Usage: ./.scripts/localstack/init-localstack.sh

set -e

echo "Initializing Partner Server resources on LocalStack..."

# AWS CLI 설정
export AWS_DEFAULT_REGION=ap-southeast-1
export AWS_ACCESS_KEY_ID=test
export AWS_SECRET_ACCESS_KEY=test
ENDPOINT="http://localhost:4566"

# 스크립트 위치 기준으로 secrets 경로 결정
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SECRETS_DIR="$SCRIPT_DIR/../secrets"

# =============================================================================
# Helper Functions
# =============================================================================

table_exists() {
  aws dynamodb describe-table --table-name "$1" --endpoint-url "$ENDPOINT" >/dev/null 2>&1
}

create_table_if_not_exists() {
  local table_name="$1"
  shift
  if table_exists "$table_name"; then
    echo "  [SKIP] $table_name (already exists)"
  else
    echo "  [CREATE] $table_name"
    aws dynamodb create-table --table-name "$table_name" --endpoint-url "$ENDPOINT" "$@" >/dev/null
  fi
}

create_or_update_secret() {
  local secret_name="$1"
  local secret_value="$2"

  if aws secretsmanager describe-secret --secret-id "$secret_name" --endpoint-url "$ENDPOINT" >/dev/null 2>&1; then
    echo "  [SKIP] $secret_name (already exists)"
  else
    echo "  [CREATE] $secret_name"
    aws secretsmanager create-secret --name "$secret_name" --secret-string "$secret_value" --endpoint-url "$ENDPOINT" >/dev/null
  fi
}

# =============================================================================
# DynamoDB Tables
# =============================================================================
echo ""
echo "Creating DynamoDB tables..."

# partner-users
# PK: user_id
# GSI: FirebaseUIDIndex (firebase_uid)
create_table_if_not_exists "partner-users" \
  --key-schema AttributeName=user_id,KeyType=HASH \
  --attribute-definitions \
    AttributeName=user_id,AttributeType=S \
    AttributeName=firebase_uid,AttributeType=S \
  --global-secondary-indexes \
    '[{"IndexName":"FirebaseUIDIndex","KeySchema":[{"AttributeName":"firebase_uid","KeyType":"HASH"}],"Projection":{"ProjectionType":"ALL"}}]' \
  --billing-mode PAY_PER_REQUEST

# partner-refresh-tokens
# PK: token_hash
# GSI: UserIDIndex (user_id), TTL enabled
create_table_if_not_exists "partner-refresh-tokens" \
  --key-schema AttributeName=token_hash,KeyType=HASH \
  --attribute-definitions \
    AttributeName=token_hash,AttributeType=S \
    AttributeName=user_id,AttributeType=S \
  --global-secondary-indexes \
    '[{"IndexName":"UserIDIndex","KeySchema":[{"AttributeName":"user_id","KeyType":"HASH"}],"Projection":{"ProjectionType":"ALL"}}]' \
  --billing-mode PAY_PER_REQUEST

# partner-stores
# PK: store_id
# GSI: MerchantIDIndex (merchant_id), UserIDIndex (user_id)
create_table_if_not_exists "partner-stores" \
  --key-schema AttributeName=store_id,KeyType=HASH \
  --attribute-definitions \
    AttributeName=store_id,AttributeType=S \
    AttributeName=merchant_id,AttributeType=S \
    AttributeName=user_id,AttributeType=S \
  --global-secondary-indexes \
    '[{"IndexName":"MerchantIDIndex","KeySchema":[{"AttributeName":"merchant_id","KeyType":"HASH"}],"Projection":{"ProjectionType":"ALL"}},{"IndexName":"UserIDIndex","KeySchema":[{"AttributeName":"user_id","KeyType":"HASH"}],"Projection":{"ProjectionType":"ALL"}}]' \
  --billing-mode PAY_PER_REQUEST

# partner-products
# PK: product_id
# GSI: StoreIDIndex (store_id)
create_table_if_not_exists "partner-products" \
  --key-schema AttributeName=product_id,KeyType=HASH \
  --attribute-definitions \
    AttributeName=product_id,AttributeType=S \
    AttributeName=store_id,AttributeType=S \
  --global-secondary-indexes \
    '[{"IndexName":"StoreIDIndex","KeySchema":[{"AttributeName":"store_id","KeyType":"HASH"}],"Projection":{"ProjectionType":"ALL"}}]' \
  --billing-mode PAY_PER_REQUEST

# partner-ratelimits
# PK: key (TTL enabled)
create_table_if_not_exists "partner-ratelimits" \
  --key-schema AttributeName=key,KeyType=HASH \
  --attribute-definitions AttributeName=key,AttributeType=S \
  --billing-mode PAY_PER_REQUEST

# Enable TTL on ratelimits table
echo ""
echo "Enabling TTL..."
aws dynamodb update-time-to-live \
  --table-name "partner-ratelimits" \
  --time-to-live-specification "Enabled=true,AttributeName=ttl" \
  --endpoint-url "$ENDPOINT" >/dev/null 2>&1 && echo "  [TTL] partner-ratelimits" || echo "  [SKIP] partner-ratelimits TTL (already enabled)"

aws dynamodb update-time-to-live \
  --table-name "partner-refresh-tokens" \
  --time-to-live-specification "Enabled=true,AttributeName=ttl" \
  --endpoint-url "$ENDPOINT" >/dev/null 2>&1 && echo "  [TTL] partner-refresh-tokens" || echo "  [SKIP] partner-refresh-tokens TTL (already enabled)"

# =============================================================================
# Secrets Manager
# =============================================================================
echo ""
echo "Creating Secrets Manager secrets..."

# Partner API Key
if [ -f "$SECRETS_DIR/partner-key.json" ]; then
  # Extract key value from JSON
  KEY_VALUE=$(python3 -c "import json; print(json.load(open('$SECRETS_DIR/partner-key.json'))['key'])" 2>/dev/null || \
              grep -o '"key"[[:space:]]*:[[:space:]]*"[^"]*"' "$SECRETS_DIR/partner-key.json" | sed 's/.*"key"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/')
  create_or_update_secret "partner/partner-key" "$KEY_VALUE"
fi

# =============================================================================
# MinIO (S3) - Partner Images Bucket
# =============================================================================
echo ""
echo "Creating MinIO bucket..."

MINIO_ENDPOINT="http://localhost:19000"
MINIO_ALIAS="local"

# mc (MinIO Client) 설정
if command -v mc &>/dev/null; then
  mc alias set $MINIO_ALIAS $MINIO_ENDPOINT minioadmin minioadmin --api S3v4 2>/dev/null || true
  if mc ls $MINIO_ALIAS/partner-images-local >/dev/null 2>&1; then
    echo "  [SKIP] partner-images-local (already exists)"
  else
    echo "  [CREATE] partner-images-local"
    mc mb $MINIO_ALIAS/partner-images-local 2>/dev/null || true
    mc anonymous set download $MINIO_ALIAS/partner-images-local 2>/dev/null || true
  fi
else
  # mc 없으면 AWS CLI로 시도
  if aws s3 ls s3://partner-images-local --endpoint-url "$MINIO_ENDPOINT" >/dev/null 2>&1; then
    echo "  [SKIP] partner-images-local (already exists)"
  else
    echo "  [CREATE] partner-images-local"
    aws s3 mb s3://partner-images-local --endpoint-url "$MINIO_ENDPOINT" 2>/dev/null || echo "  [WARN] MinIO not available (start setto-server local-run first)"
  fi
fi

# =============================================================================
# Summary
# =============================================================================
echo ""
echo "Partner Server LocalStack initialization complete!"
echo ""
echo "Tables:"
aws dynamodb list-tables --endpoint-url "$ENDPOINT" --query "TableNames[?starts_with(@, 'partner-')]" --output text 2>/dev/null | tr '\t' '\n' | sed 's/^/  - /'
echo ""
echo "Secrets:"
aws secretsmanager list-secrets --endpoint-url "$ENDPOINT" --query "SecretList[?starts_with(Name, 'partner/')].Name" --output text 2>/dev/null | tr '\t' '\n' | sed 's/^/  - /'
