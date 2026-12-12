#!/bin/bash
set -e

# The API URL is compiled into the front-end bundle. There is no fallback, so a
# build without it cannot sign up, log in or open a share link: every request
# fails. Refuse to deploy one.
#   VITE_API_URL=https://wishlist-api-xxxx-uw.a.run.app ./deploy-cloud-run.sh
if [ -z "${VITE_API_URL:-}" ]; then
  echo "❌ VITE_API_URL is not set." >&2
  echo "   Set it to the base URL of the Go API (api/deploy-cloud-run.sh prints it)." >&2
  exit 1
fi
case "${VITE_API_URL}" in
  https://*|http://localhost*|http://127.0.0.1*) ;;
  *) echo "❌ VITE_API_URL must be an https:// URL (got: ${VITE_API_URL})." >&2; exit 1 ;;
esac

# Configuration
PROJECT_ID="${GCP_PROJECT_ID:-your-project-id}"
REGION="${GCP_REGION:-us-central1}"
SERVICE_NAME="wishlist-app"
IMAGE_NAME="gcr.io/${PROJECT_ID}/${SERVICE_NAME}"

echo "🔧 Building and deploying to Google Cloud Run..."
echo "   Project: ${PROJECT_ID}"
echo "   Region: ${REGION}"
echo "   Service: ${SERVICE_NAME}"
echo "   API URL: ${VITE_API_URL}"

# The commit the version icon reports for this build.
COMMIT="$(git rev-parse HEAD 2>/dev/null || true)"

# Build and push the container image
echo "📦 Building container image..."
gcloud builds submit --config cloudbuild.yaml \
  --substitutions "_IMAGE=${IMAGE_NAME},_VITE_API_URL=${VITE_API_URL},_COMMIT=${COMMIT}" .

# Deploy to Cloud Run
echo "🚀 Deploying to Cloud Run..."
gcloud run deploy "${SERVICE_NAME}" \
  --image "${IMAGE_NAME}" \
  --platform managed \
  --region "${REGION}" \
  --allow-unauthenticated \
  --port 8080 \
  --memory 256Mi \
  --cpu 1 \
  --min-instances 0 \
  --max-instances 10

echo "✅ Deployment complete!"
echo "   Service URL: $(gcloud run services describe ${SERVICE_NAME} --region ${REGION} --format 'value(status.url)')"
