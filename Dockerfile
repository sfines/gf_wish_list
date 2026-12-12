# Build stage
FROM node:24-alpine AS builder

WORKDIR /app

# Install pnpm
RUN corepack enable && corepack prepare pnpm@latest --activate

# Copy package files (pnpm-workspace.yaml holds the install policy)
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./

# Install dependencies
RUN pnpm install --frozen-lockfile

# Copy source files
COPY . .

# API base URL baked into the front-end build (required in production)
ARG VITE_API_URL
ENV VITE_API_URL=$VITE_API_URL

# Commit this image is built from, shown by the version icon. Optional: without
# it the app reports itself as a development build.
ARG VITE_APP_COMMIT
ENV VITE_APP_COMMIT=$VITE_APP_COMMIT

# Build the application
RUN pnpm run build

# Production stage
FROM nginx:alpine

# Copy built assets from builder
COPY --from=builder /app/build /usr/share/nginx/html

# Copy nginx configuration template
COPY nginx.conf.template /etc/nginx/templates/default.conf.template

# Cloud Run injects PORT env variable (default 8080)
ENV PORT=8080

# nginx:alpine uses envsubst to process templates in /etc/nginx/templates/
# and outputs to /etc/nginx/conf.d/

EXPOSE 8080

CMD ["nginx", "-g", "daemon off;"]
