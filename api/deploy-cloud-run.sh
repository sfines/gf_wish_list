#!/usr/bin/env bash
# Builds the API image and deploys it to Google Cloud Run as a CANDIDATE.
#
# Production is deployed by .github/workflows/deploy-cloud-run.yml, not by this
# script. This script refuses the production service name, so it cannot switch
# the production API. Use it to rehearse a release on its own service, then verify
# that service with the contract suite (api/contract) before any promotion.
#
# Prerequisites (one-off):
#   gcloud auth login && gcloud services enable run.googleapis.com artifactregistry.googleapis.com
#   Docker running locally
#
# The service holds only the public Supabase URL and anon key, so there are no secrets to
# create. It never needs the database password, the JWT secret or the secret key.
#
# Usage:
#   GCP_PROJECT_ID=... GCP_REGION=... SERVICE_NAME=... SUPABASE_URL=... SUPABASE_ANON_KEY=... \
#     api/deploy-cloud-run.sh
#
# Env (all required, no defaults):
#   GCP_PROJECT_ID     Google Cloud project, e.g. gf-wishlist-6a406a
#   GCP_REGION         Region with the Artifact Registry repository `wishlist` (production uses us-central1)
#   SERVICE_NAME       Candidate Cloud Run service name; must not be the production name (wishlist-api)
#   SUPABASE_URL       Supabase project URL the candidate talks to
#   SUPABASE_ANON_KEY  Public anon key of that project
# Optional:
#   DRY_RUN=1          Print the resolved plan and exit without building or deploying
#   ALLOW_DIRTY=1      Build from uncommitted api/ changes (the image then reports the HEAD commit
#                      with a -dirty suffix); for rehearsal only
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

PRODUCTION_SERVICE="wishlist-api"
: "${GCP_PROJECT_ID:?Set GCP_PROJECT_ID (for example gf-wishlist-6a406a)}"
: "${GCP_REGION:?Set GCP_REGION (production uses us-central1)}"
: "${SERVICE_NAME:?Set SERVICE_NAME to a candidate service name}"
: "${SUPABASE_URL:?Set SUPABASE_URL}"
: "${SUPABASE_ANON_KEY:?Set SUPABASE_ANON_KEY (the public anon key)}"

if [ "$SERVICE_NAME" = "$PRODUCTION_SERVICE" ]; then
  echo "Refusing to deploy to the production service '${PRODUCTION_SERVICE}'. Production is deployed by the GitHub workflow." >&2
  exit 1
fi

REPOSITORY="${GCP_REGION}-docker.pkg.dev/${GCP_PROJECT_ID}/wishlist"
IMAGE="${REPOSITORY}/${SERVICE_NAME}"

# The release this image reports at GET /version: the version in the root
# package.json (the one number the app and the API share) and the commit.
VERSION="$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]+)".*/\1/p' ../package.json | head -n 1)"
COMMIT="$(git rev-parse HEAD 2>/dev/null || echo unknown)"
if [ -n "$(git status --porcelain -- . 2>/dev/null)" ]; then
  if [ "${ALLOW_DIRTY:-0}" != "1" ]; then
    echo "api/ has uncommitted changes; commit them or set ALLOW_DIRTY=1 for a rehearsal." >&2
    exit 1
  fi
  COMMIT="${COMMIT}-dirty"
fi

echo "Project: ${GCP_PROJECT_ID}  Region: ${GCP_REGION}  Service: ${SERVICE_NAME}  Supabase: ${SUPABASE_URL}"
echo "Release: ${VERSION:-dev} (${COMMIT:0:7})  Image repository: ${IMAGE}"

if [ "${DRY_RUN:-0}" = "1" ]; then
  echo "DRY_RUN=1: nothing built or deployed."
  exit 0
fi

echo "Building and pushing container image (same method as the production workflow)..."
gcloud auth configure-docker "$GCP_REGION-docker.pkg.dev" --quiet
docker build \
  --platform linux/amd64 \
  --build-arg "VERSION=${VERSION:-dev}" \
  --build-arg "COMMIT=${COMMIT}" \
  --tag "${IMAGE}:${COMMIT%-dirty}" .
docker push "${IMAGE}:${COMMIT%-dirty}"

# Deploy the digest, never the tag, so the revision is exactly the image that was built.
digest="$(gcloud artifacts docker images describe "${IMAGE}:${COMMIT%-dirty}" --project "$GCP_PROJECT_ID" --format 'value(image_summary.digest)')"
[ -n "$digest" ] || { echo "Could not resolve the image digest for ${IMAGE}" >&2; exit 1; }
echo "Image digest: ${digest}"

echo "Deploying candidate to Cloud Run..."
gcloud run deploy "$SERVICE_NAME" \
  --project "$GCP_PROJECT_ID" \
  --image "${IMAGE}@${digest}" \
  --platform managed \
  --region "$GCP_REGION" \
  --allow-unauthenticated \
  --port 8080 \
  --memory 256Mi \
  --cpu 1 \
  --concurrency 80 \
  --min-instances 0 \
  --max-instances 10 \
  --service-account "wishlist-runtime@${GCP_PROJECT_ID}.iam.gserviceaccount.com" \
  --set-env-vars "SUPABASE_URL=${SUPABASE_URL},SUPABASE_ANON_KEY=${SUPABASE_ANON_KEY}"

url="$(gcloud run services describe "$SERVICE_NAME" --project "$GCP_PROJECT_ID" --region "$GCP_REGION" --format 'value(status.url)')"
echo "Deployed candidate: ${url}"
echo "Next: run the contract suite against it (BASE_URL=${url}), then verify /version reports ${COMMIT}."
