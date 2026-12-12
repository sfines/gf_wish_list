# Build stage
FROM golang:1.27-alpine AS build
WORKDIR /src

# Download dependencies first so they are cached until go.mod / go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Which release this is, reported by GET /version. Without them the binary says
# "dev" / "unknown". After the dependency layers so a new commit does not redo them.
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/server ./cmd/server

# Runtime stage: static binary, no shell, non-root. The service makes HTTPS
# calls to Supabase, so the CA certificates in this image are required.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server

# Cloud Run injects PORT (default 8080).
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
