#!/usr/bin/env bash
# Builds the API image and deploys it to Google Cloud Run.
#
# Prerequisites (one-off):
#   gcloud auth login && gcloud services enable run.googleapis.com cloudbuild.googleapis.com
#
# The service holds only the public Supabase URL and anon key, so there are no secrets to
# create. It never needs the database password, the JWT secret or the secret key.
#
# Usage:  api/deploy-cloud-run.sh            (from anywhere)
# Env:    GCP_PROJECT_ID, GCP_REGION, SERVICE_NAME, SUPABASE_URL, SUPABASE_ANON_KEY (public key)
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

PROJECT_ID="${GCP_PROJECT_ID:-gen-lang-client-0031720583}"
# us-west2 (Los Angeles) is the Cloud Run region closest to the Supabase project (West US, N. California).
REGION="${GCP_REGION:-us-west2}"
SERVICE_NAME="${SERVICE_NAME:-wishlist-api}"
IMAGE="gcr.io/${PROJECT_ID}/${SERVICE_NAME}"
SUPABASE_URL="${SUPABASE_URL:-https://mlfypfplrgnxgioxndsv.supabase.co}"
: "${SUPABASE_ANON_KEY:?Set SUPABASE_ANON_KEY (the public anon key; see src/utils/supabase/info.tsx)}"

echo "Project: ${PROJECT_ID}  Region: ${REGION}  Service: ${SERVICE_NAME}"

# The release this image reports at GET /version: the version in the root
# package.json (the one number the app and the API share) and the commit.
VERSION="$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]+)".*/\1/p' ../package.json | head -n 1)"
COMMIT="$(git rev-parse HEAD 2>/dev/null || echo unknown)"
echo "Release: ${VERSION:-dev} (${COMMIT:0:7})"

echo "Building container image..."
gcloud builds submit --project "$PROJECT_ID" --config cloudbuild.yaml \
  --substitutions "_IMAGE=${IMAGE},_VERSION=${VERSION:-dev},_COMMIT=${COMMIT}" .

echo "Deploying to Cloud Run..."
gcloud run deploy "$SERVICE_NAME" \
  --project "$PROJECT_ID" \
  --image "$IMAGE" \
  --platform managed \
  --region "$REGION" \
  --allow-unauthenticated \
  --port 8080 \
  --memory 256Mi \
  --cpu 1 \
  --concurrency 80 \
  --min-instances 0 \
  --max-instances 10 \
  --set-env-vars "SUPABASE_URL=${SUPABASE_URL},SUPABASE_ANON_KEY=${SUPABASE_ANON_KEY}"

url="$(gcloud run services describe "$SERVICE_NAME" --project "$PROJECT_ID" --region "$REGION" --format 'value(status.url)')"
echo "Deployed: ${url}"
echo "Next: run the contract suite against it, then build the front-end with VITE_API_URL=${url}"
