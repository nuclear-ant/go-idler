# Multi-stage Dockerfile for go-idler
# This uses two stages to create a minimal final image

# Stage 1: Builder
# Use the official Go image based on Alpine Linux for building
# Alpine is chosen for its small size (~5MB base)
FROM golang:1.23-alpine AS builder

# Install build dependencies
# git: Required for fetching Go modules from git repositories
# ca-certificates: Needed for HTTPS connections during build
RUN apk add --no-cache git ca-certificates

# Set the working directory inside the container
# All subsequent commands will run from this directory
WORKDIR /build

# Copy go.mod and go.sum first (if they exist)
# This is done before copying the source code to leverage Docker's layer caching
# If dependencies don't change, Docker will reuse the cached layer
COPY go.mod go.sum* ./

# Download all dependencies
# This will be cached unless go.mod or go.sum changes
RUN go mod download

# Copy the entire source code into the container
COPY . .

# Build the application binary
# CGO_ENABLED=0: Disable CGO to create a statically-linked binary (no C dependencies)
# GOOS=linux: Target OS is Linux
# -ldflags="-w -s": Strip debug information to reduce binary size
#   -w: Omit DWARF symbol table
#   -s: Omit symbol table and debug info
# -o: Output binary name
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o idler ./cmd/idler

# Stage 2: Runtime
# Use a minimal Alpine image for the final container
# This stage only contains what's needed to run the application
FROM alpine:latest

# Install runtime dependencies
# ca-certificates: Required for HTTPS connections (IMAP over TLS)
# tzdata: Timezone data for proper timestamp handling
RUN apk --no-cache add ca-certificates tzdata

# Create a non-root user to run the application
# Running as non-root is a security best practice
# -D: Don't assign a password
# -g: GECOS field (user description)
RUN adduser -D -g '' appuser

# Set the working directory for the application
WORKDIR /app

# Copy the binary from the builder stage
# --from=builder: Copy from the builder stage, not from the build context
# --chown: Set ownership to appuser
COPY --from=builder --chown=appuser:appuser /build/idler .

# Copy any config files (if they exist)
# This is optional - you might pass config via env vars instead
COPY --chown=appuser:appuser config*.yaml* ./

# Switch to the non-root user
USER appuser

# Expose the WebSocket port
# This is documentation; actual port mapping happens in docker-compose
EXPOSE 8080

# Add a health check
# This allows Docker/Compose to monitor if the app is healthy
# Adjust the URL based on your actual health endpoint
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# Use ENTRYPOINT instead of CMD for proper signal handling
# This ensures SIGTERM signals are passed to the Go application
ENTRYPOINT ["/app/idler"]
