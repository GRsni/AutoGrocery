# Build stage for Go binary
FROM golang:1.27.4-trixie AS go-builder

WORKDIR /src/go
COPY go/ .
RUN apt-get update && apt-get install -y --no-install-recommends \
    libleptonica-dev \
    libtesseract-dev \
    git \
    && rm -rf /var/lib/apt/lists/*
RUN go mod download

# Version metadata: deploy.sh/CI passes these via --build-arg. The git-based
# fallbacks never resolve inside the build context because .git is not copied.
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
RUN go build -ldflags "-X main.Version=${VERSION} -X main.Commit=${COMMIT} -X main.BuildDate=${BUILD_DATE}" -o /usr/local/bin/autogrocery ./cmd/autogrocery/

# Final stage: Python + Playwright + Go binary (Debian-based for Raspberry Pi OS compatibility)
FROM python:3.12-slim-bookworm

# Install Node.js (for npx) and Firefox's system dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    curl \
    && curl -fsSL https://deb.nodesource.com/setup_20.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && apt-get install -y --no-install-recommends \
    xvfb \
    chromium \
    chromium-driver \
    liblept5 \
    libtesseract5 \
    libgtk-3-0 \
    libdbus-1-3 \
    libnss3 \
    libx11-xcb1 \
    libxcomposite1 \
    libxdamage1 \
    libxrandr2 \
    libgbm1 \
    libasound2 \
    libatspi2.0-0 \
    libxshmfence1 \
    libatomic1 \
    && rm -rf /var/lib/apt/lists/*

# Set virtual display and Firefox sandbox settings for headless Docker
ENV DISPLAY=:99
ENV MOZ_ENABLE_WAYLAND=0
ENV MOZ_DISABLE_RDD_SANDBOX=1

# Set Rod cache dir (unused when CHROME_PATH points to system Chromium)
ENV ROD_CACHE_DIR=/root/.cache/rod

# Install Python dependencies and Playwright browser binaries
# invisible-core>=56 dropped ARM64 support; pin <56 for Raspberry Pi (ARM64)
RUN pip install --no-cache-dir playwright "invisible-playwright" "invisible-core<56" && \
    python -m playwright install --with-deps chromium firefox

# Copy Go binary from builder
COPY --from=go-builder /usr/local/bin/autogrocery /usr/local/bin/autogrocery

# Set working directory
WORKDIR /app

# Copy scripts only. config/ (credentials, known-items.json, excluded.json) is
# NEVER baked into the image — it is mounted at runtime by systemd/compose.
COPY scripts/ /app/scripts/

# Environment variables
ENV HEADLESS=1
ENV CHROME_PATH=/usr/bin/chromium
ENV PYTHONUNBUFFERED=1

# Entrypoint: start Xvfb, then run the cookie refresh script. Any args passed
# to `docker run` (e.g. --stores DIGITAL) are forwarded to full-flow.py.
ENTRYPOINT ["sh","-c","Xvfb :99 -screen 0 1280x720x24 &>/dev/null & sleep 1 && exec python /app/scripts/full-flow.py \"$@\"","--"]
