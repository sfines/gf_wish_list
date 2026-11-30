# Build stage
FROM golang:1.26-alpine AS build
WORKDIR /src

# Download dependencies first so they are cached until go.mod / go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Runtime stage: static binary, no shell, non-root. The service makes HTTPS
# calls to Supabase, so the CA certificates in this image are required.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server

# Cloud Run injects PORT (default 8080).
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
