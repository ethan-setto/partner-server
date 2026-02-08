#!/bin/bash
# Partner Server Local Development Environment Setup
#
# 사전 조건: setto-server/.scripts/local-run/local-run.sh 실행 완료
# (LocalStack, Redis, MinIO가 이미 떠있어야 함)
#
# Usage: ./.scripts/local-run/local-run.sh

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PARTNER_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
cd "$PARTNER_DIR"

echo "Setting up Partner Server Local Environment..."
echo ""

# =============================================================================
# 사전 조건 확인: LocalStack이 떠있는지
# =============================================================================
printf "Checking LocalStack (port 4566): "
if curl -sf http://localhost:4566/_localstack/health | grep -qE "\"dynamodb\": \"(available|running)\"" 2>/dev/null; then
  echo "OK"
else
  echo "NOT RUNNING"
  echo ""
  echo "LocalStack is not running. Start setto-server first:"
  echo "  cd ../setto-server && ./.scripts/local-run/local-run.sh"
  exit 1
fi

# MinIO 확인
printf "Checking MinIO (port 19000): "
if curl -sf http://localhost:19000/minio/health/live >/dev/null 2>&1; then
  echo "OK"
else
  echo "NOT RUNNING (image upload will not work)"
fi

# =============================================================================
# Partner 리소스 초기화
# =============================================================================
echo ""
echo "Initializing Partner Server resources..."
bash ./.scripts/localstack/init-localstack.sh

echo ""
echo "========================================"
echo "Partner Server Ready!"
echo "========================================"
echo ""
echo "Next: Run Partner Server (Local) from VSCode launch config"
echo "  or: CONFIG_PATH=config/local.yaml go run ./cmd/..."
