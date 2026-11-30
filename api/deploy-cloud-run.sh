#!/usr/bin/env bash
# Builds the API image and deploys it to Google Cloud Run.
#
# Prerequisites (one-off):
#   gcloud auth login && gcloud services enable run.googleapis.com cloudbuild.googleapis.com secretmanager.googleapis.com
#   Create two secrets (values are NEVER stored in this repo):
#     printf '%s' "$DATABASE_URL"        | gcloud secrets create wishlist-api-database-url --data-file=-
#     printf '%s' "$SUPABASE_JWT_SECRET" | gcloud secrets create wishlist-api-jwt-secret  --data-file=-
#   DATABASE_URL is the Supabase *transaction pooler* connection string (port 6543), because
#   Cloud Run starts many short-lived instances. Grant the Cloud Run runtime service account
#   roles/secretmanager.secretAccessor on both secrets.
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

for secret in wishlist-api-database-url wishlist-api-jwt-secret; do
  gcloud secrets describe "$secret" --project "$PROJECT_ID" >/dev/null 2>&1 \
    || { echo "Missing secret '$secret' in project $PROJECT_ID. See the header of this script." >&2; exit 1; }
done

echo "Project: ${PROJECT_ID}  Region: ${REGION}  Service: ${SERVICE_NAME}"

echo "Building container image..."
gcloud builds submit --project "$PROJECT_ID" --tag "$IMAGE" .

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
  --set-env-vars "SUPABASE_URL=${SUPABASE_URL},SUPABASE_ANON_KEY=${SUPABASE_ANON_KEY}" \
  --set-secrets "DATABASE_URL=wishlist-api-database-url:latest,SUPABASE_JWT_SECRET=wishlist-api-jwt-secret:latest"

url="$(gcloud run services describe "$SERVICE_NAME" --project "$PROJECT_ID" --region "$REGION" --format 'value(status.url)')"
echo "Deployed: ${url}"
echo "Next: run the contract suite against it, then build the front-end with VITE_API_URL=${url}"
