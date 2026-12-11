#!/usr/bin/env bash
# Build, transfer, and load Docker image on Raspberry Pi
# Usage: ./scripts/deploy.sh <user@host> [tag] [remote-dest] [--force]
# Example: ./scripts/deploy.sh user@192.168.1.x autogrocery:latest
#          ./scripts/deploy.sh user@192.168.1.x autogrocery:v1.2 /mnt/data
#          ./scripts/deploy.sh user@192.168.1.x --force       (rebuild even if source unchanged)

set -euo pipefail

# ---------------------------------------------------------------------------
# Parse flags first (before positional args), strip them from $@
# ---------------------------------------------------------------------------
FORCE_BUILD=0
CLEAN_ARGS=()
for arg in "$@"; do
    if [ "$arg" = "--force" ]; then
        FORCE_BUILD=1
    else
        CLEAN_ARGS+=("$arg")
    fi
done
set -- "${CLEAN_ARGS[@]}"

HOST="${1:?Usage: $0 <user@host> [tag] [remote-dest]}"
TAG="${2:-autogrocery:latest}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
# cd to project root up front: the source-hash pipeline hashes repo-relative
# paths, which only resolve from the repo root. Running the script from a
# subdirectory (e.g. scripts/) made every hash fail silently (xargs exit 123
# under `set -e`, with sha256sum's stderr discarded).
cd "$PROJECT_ROOT"
TAR_FILE="autogrocery-latest.tar"
CACHE_FILE="$PROJECT_ROOT/.deploy-cache"

# Extract username from user@host (defaults to 'pi' if no @)
REMOTE_USER="${HOST%%@*}"
if [ "$REMOTE_USER" = "$HOST" ]; then
    REMOTE_USER="pi"
fi

DEST_PATH="${3:-/home/${REMOTE_USER}/autogrocery}"

# ---------------------------------------------------------------------------
# Caching: skip build/transfer if source files haven't changed AND the image
# from this exact source is already on the remote. The cache hash is written
# only after a deploy fully succeeds (see below) — writing it earlier let a
# failed deploy be skipped on retry, since the remote could still hold an
# older image under the same tag.
# ---------------------------------------------------------------------------
compute_source_hash() {
    # Hash every file that affects the built image (Dockerfile + sources)
    # Exclude deploy.sh itself — not part of the image, only orchestrates builds
    local files
    if ! files="$(git -C "$PROJECT_ROOT" ls-files \
        docker/Dockerfile go/go.mod go/go.sum go/cmd/ scripts/ config/ go/internal/ go/pkg/ go/utils/ \
        -- ':!scripts/deploy.sh' 2>/dev/null)"; then
        echo "ERROR: 'git ls-files' failed while computing the source hash." >&2
        return 1
    fi
    if [ -z "$files" ]; then
        echo "ERROR: no tracked files found to hash (docker/, go/, scripts/, config/)." >&2
        return 1
    fi
    # -d '\n' keeps filenames with spaces intact. sha256sum's stderr is NOT
    # suppressed: a real failure (e.g. a tracked file missing on disk) must
    # be visible, not a silent exit.
    printf '%s\n' "$files" | sort | xargs -d '\n' sha256sum | sha256sum | cut -d' ' -f1
}

LAST_HASH=""
if [ -f "$CACHE_FILE" ]; then
    LAST_HASH="$(cat "$CACHE_FILE")"
fi
CURRENT_HASH="$(compute_source_hash)"

if [ "$FORCE_BUILD" -eq 0 ] && [ "$LAST_HASH" = "$CURRENT_HASH" ] && [ -n "$LAST_HASH" ]; then
    echo "=== No source changes since last deploy (hash: ${CURRENT_HASH:0:12}) ==="
    echo "Checking if image already exists on remote..."
    EXISTS="$(ssh "$HOST" "docker images --format '{{.Repository}}:{{.Tag}}' | grep -c '^$(echo "$TAG" | cut -d: -f1):$(echo "$TAG" | cut -d: -f2)$' || true")"
    if [ "$EXISTS" -gt 0 ]; then
        echo "Image '$TAG' already exists on remote. Nothing to do."
        exit 0
    else
        echo "Image not found on remote — will rebuild."
    fi
fi

# ---------------------------------------------------------------------------
# Build & export
# ---------------------------------------------------------------------------
echo "=== Building Docker image for ARM64 ==="
docker buildx build \
    --platform linux/arm64 \
    --build-arg "VERSION=$(git describe --tags --always --dirty 2>/dev/null || echo dev)" \
    --build-arg "COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo unknown)" \
    --build-arg "BUILD_DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    --tag "$TAG" \
    --load \
    -f docker/Dockerfile \
    .

echo "=== Exporting image to tar ==="
docker save -o "$TAR_FILE" "$TAG"
SIZE=$(du -h "$TAR_FILE" | cut -f1)
echo "Image exported: $TAR_FILE ($SIZE)"

# ---------------------------------------------------------------------------
# Pre-flight: check remote disk space
# ---------------------------------------------------------------------------
echo "=== Checking remote disk space at $DEST_PATH ==="
REMOTE_FREE_KB="$(ssh "$HOST" "df -k \"$DEST_PATH\" | awk 'NR==2{print \$4}'")"
REQUIRED_KB=$(( $(stat -c%s "$TAR_FILE") / 1024 + 51200 ))  # tar size + 50 MB margin

if [ "$REMOTE_FREE_KB" -lt "$REQUIRED_KB" ]; then
    echo "ERROR: Not enough space on remote at $DEST_PATH."
    echo "  Available: $(( REMOTE_FREE_KB / 1024 )) MB"
    echo "  Required:  $(( REQUIRED_KB / 1024 )) MB"
    echo "  Try a path on a larger filesystem, e.g.:"
    echo "    ./scripts/deploy.sh $HOST autogrocery:latest /mnt/data"
    exit 1
fi

echo "Remote $DEST_PATH has $(( REMOTE_FREE_KB / 1024 )) MB free — OK."

# ---------------------------------------------------------------------------
# Transfer (with retry)
# ---------------------------------------------------------------------------
MAX_SCP_RETRIES=3
SCP_RETRY=0
SCP_OK=0

while [ "$SCP_RETRY" -lt "$MAX_SCP_RETRIES" ]; do
    SCP_RETRY=$(( SCP_RETRY + 1 ))
    echo "=== Transferring to $HOST (attempt $SCP_RETRY/$MAX_SCP_RETRIES) ==="

    if scp "$TAR_FILE" "$HOST:$DEST_PATH/"; then
        SCP_OK=1
        break
    fi

    echo "WARNING: SCP failed. Retrying..."
    sleep 5
done

# Only fail when no attempt succeeded — checking SCP_RETRY alone would
# report a false error when the transfer succeeded on the final attempt.
if [ "$SCP_OK" -ne 1 ]; then
    echo "ERROR: SCP failed after $MAX_SCP_RETRIES attempts." >&2
    exit 1
fi

# ---------------------------------------------------------------------------
# Load on remote (clean up tar immediately)
# ---------------------------------------------------------------------------
echo "=== Loading image on remote ==="
echo "  (this may take a minute — progress streamed from docker)"
ssh -t "$HOST" "docker load -i $DEST_PATH/$TAR_FILE && rm -f $DEST_PATH/$TAR_FILE" || {
    echo "ERROR: docker load failed on remote." >&2
    exit 1
}
echo "  Image loaded and tar cleaned up."

echo "=== Verifying on remote ==="
ssh "$HOST" "docker images | grep '$(echo $TAG | cut -d: -f1)'"

# Deploy fully succeeded — record the source hash now, and only now, so a
# failed deploy is always retried instead of being skipped as "nothing to do".
echo "$CURRENT_HASH" > "$CACHE_FILE"

echo ""
echo "Deploy complete! Image '$TAG' is on the remote."
echo ""
echo "Next steps:"
echo "  1. Create config dir: ssh $HOST 'mkdir -p /home/${REMOTE_USER}/autogrocery/config'"
echo "  2. Copy credentials:  scp -r config/* $HOST:/home/${REMOTE_USER}/autogrocery/config/"
echo ""
echo "  3. Set up systemd (will be installed automatically below):"

CONFIG_DIR="/home/${REMOTE_USER}/autogrocery/config"

# Upload systemd files from repo (with path substitution)
SERVICE_FILE="${SCRIPT_DIR}/../systemd/autogrocery.service"
TIMER_FILE="${SCRIPT_DIR}/../systemd/autogrocery.timer"

echo "  Uploading systemd files..."
sed "s|<user>|${REMOTE_USER}|g" "$SERVICE_FILE" | ssh "$HOST" "sudo tee /etc/systemd/system/autogrocery.service"
cat "$TIMER_FILE" | ssh "$HOST" "sudo tee /etc/systemd/system/autogrocery.timer"

# OCR-only stores (runs at 10am when PC is likely on)
OCR_SERVICE_FILE="${SCRIPT_DIR}/../systemd/autogrocery-ocr.service"
OCR_TIMER_FILE="${SCRIPT_DIR}/../systemd/autogrocery-ocr.timer"
if [ -f "$OCR_SERVICE_FILE" ] && [ -f "$OCR_TIMER_FILE" ]; then
    sed "s|<user>|${REMOTE_USER}|g" "$OCR_SERVICE_FILE" | ssh "$HOST" "sudo tee /etc/systemd/system/autogrocery-ocr.service"
    cat "$OCR_TIMER_FILE" | ssh "$HOST" "sudo tee /etc/systemd/system/autogrocery-ocr.timer"
fi

echo "  Reloading systemd and enabling timers..."
ssh "$HOST" "sudo systemctl daemon-reload && sudo systemctl enable --now autogrocery.timer"
if [ -f "$OCR_SERVICE_FILE" ] && [ -f "$OCR_TIMER_FILE" ]; then
    ssh "$HOST" "sudo systemctl enable --now autogrocery-ocr.timer"
fi

echo ""
echo "Done! autoGrocery will run daily at 3:00 AM (DIGITAL stores only) and 10:00 AM (OCR stores only)."
echo "Check status: ssh $HOST 'systemctl list-timers autogrocery*'"
