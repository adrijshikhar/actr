#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

echo "==> Running standalone install.sh integration test harness..."

TEST_DIR=$(mktemp -d)
trap 'rm -rf "$TEST_DIR"' EXIT INT TERM

# 1. Build test binary
mkdir -p "$TEST_DIR/bin"
go build -o "$TEST_DIR/bin/actr" ./cmd/actr

# 2. Package tarball
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported arch: $ARCH" && exit 1 ;;
esac

VERSION="0.99.0"
TARBALL="actr_${VERSION}_${OS}_${ARCH}.tar.gz"

mkdir -p "$TEST_DIR/fixture"
tar -czf "$TEST_DIR/fixture/$TARBALL" -C "$TEST_DIR/bin" actr

# 3. Create checksums.txt
if command -v shasum >/dev/null 2>&1; then
  HASH=$(shasum -a 256 "$TEST_DIR/fixture/$TARBALL" | awk '{print $1}')
else
  HASH=$(sha256sum "$TEST_DIR/fixture/$TARBALL" | awk '{print $1}')
fi
echo "$HASH  $TARBALL" > "$TEST_DIR/fixture/checksums.txt"

# 4. Start local HTTP server on an OS-assigned ephemeral port
PORT_FILE="$TEST_DIR/server.port"
python3 -c '
import functools, http.server, sys
port_file, directory = sys.argv[1], sys.argv[2]
class QuietHandler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, format, *args):
        pass
handler = functools.partial(QuietHandler, directory=directory)
server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
with open(port_file, "w") as f:
    f.write(str(server.server_address[1]))
server.serve_forever()
' "$PORT_FILE" "$TEST_DIR/fixture" &
SERVER_PID=$!
trap 'kill "$SERVER_PID" 2>/dev/null || true; wait "$SERVER_PID" 2>/dev/null || true; rm -rf "$TEST_DIR"' EXIT INT TERM

# Wait for server to start and report its port
PORT=""
for _ in {1..50}; do
  if [ -s "$PORT_FILE" ]; then
    PORT="$(cat "$PORT_FILE")"
    if curl -fs "http://127.0.0.1:$PORT/checksums.txt" >/dev/null 2>&1; then
      break
    fi
  fi
  sleep 0.1
done
if [ -z "$PORT" ]; then
  echo "Error: Test HTTP server failed to start" >&2
  exit 1
fi

# 5. Execute install.sh test
DEST_DIR="$TEST_DIR/dest"
FAKE_HOME="$TEST_DIR/fake_home"
mkdir -p "$DEST_DIR" "$FAKE_HOME"

ACTR_VERSION="v$VERSION" \
ACTR_DOWNLOAD_BASE_URL="http://127.0.0.1:$PORT" \
ACTR_INSTALL_DIR="$DEST_DIR" \
HOME="$FAKE_HOME" \
/bin/sh "$REPO_ROOT/install.sh"

# 6. Verify assertions
test -x "$DEST_DIR/actr"
PROBE_OUT=$("$DEST_DIR/actr" -v)
echo "Verified installed binary: $PROBE_OUT"

test -f "$FAKE_HOME/.zsh/completions/_actr"
test -f "$FAKE_HOME/.local/share/bash-completion/completions/actr"
test -f "$FAKE_HOME/.config/fish/completions/actr.fish"

echo "✓ Test Case 1: Clean install and completions passed."

# 7. Checksum failure rejection test
echo "corrupt_hash  $TARBALL" > "$TEST_DIR/fixture/checksums.txt"
BAD_DEST="$TEST_DIR/bad_dest"
mkdir -p "$BAD_DEST"

set +e
ACTR_VERSION="v$VERSION" \
ACTR_DOWNLOAD_BASE_URL="http://127.0.0.1:$PORT" \
ACTR_INSTALL_DIR="$BAD_DEST" \
HOME="$FAKE_HOME" \
/bin/sh "$REPO_ROOT/install.sh" 2>/dev/null
RESULT=$?
set -e

if [ "$RESULT" -eq 0 ]; then
  echo "Error: Installer succeeded despite corrupt checksum!" >&2
  exit 1
fi

if [ -f "$BAD_DEST/actr" ]; then
  echo "Error: Binary was installed despite checksum failure!" >&2
  exit 1
fi

echo "✓ Test Case 2: Corrupt checksum rejection passed."

# 8. Termux android/arm64 install + sv restart hint test
REAL_UNAME="$(command -v uname)"
MOCK_BIN="$TEST_DIR/mock_bin"
TERMUX_PREFIX="$TEST_DIR/termux_prefix"
mkdir -p "$MOCK_BIN" "$TERMUX_PREFIX/bin" "$TERMUX_PREFIX/var/service/actr-runner" "$TERMUX_PREFIX/var/service/actr-web"

cat > "$MOCK_BIN/uname" <<EOF
#!/bin/sh
case "\${1:-}" in
  -s) echo "Linux" ;;
  -m) echo "aarch64" ;;
  -o) echo "Android" ;;
  *) exec "$REAL_UNAME" "\$@" ;;
esac
EOF
chmod +x "$MOCK_BIN/uname"

cat > "$MOCK_BIN/sv" <<'EOF'
#!/bin/sh
exit 0
EOF
chmod +x "$MOCK_BIN/sv"

ANDROID_TARBALL="actr_${VERSION}_android_arm64.tar.gz"
tar -czf "$TEST_DIR/fixture/$ANDROID_TARBALL" -C "$TEST_DIR/bin" actr
if command -v shasum >/dev/null 2>&1; then
  ANDROID_HASH=$(shasum -a 256 "$TEST_DIR/fixture/$ANDROID_TARBALL" | awk '{print $1}')
else
  ANDROID_HASH=$(sha256sum "$TEST_DIR/fixture/$ANDROID_TARBALL" | awk '{print $1}')
fi
echo "$ANDROID_HASH  $ANDROID_TARBALL" > "$TEST_DIR/fixture/checksums.txt"

TERMUX_OUT=$(env -u ACTR_INSTALL_DIR -u SVDIR \
  ACTR_VERSION="v$VERSION" \
  ACTR_DOWNLOAD_BASE_URL="http://127.0.0.1:$PORT" \
  HOME="$FAKE_HOME" \
  TERMUX_VERSION="0.118.0" \
  PREFIX="$TERMUX_PREFIX" \
  PATH="$MOCK_BIN:$PATH" \
  /bin/sh "$REPO_ROOT/install.sh")

test -x "$TERMUX_PREFIX/bin/actr"
TERMUX_PROBE_OUT=$("$TERMUX_PREFIX/bin/actr" -v)
echo "Verified Termux installed binary: $TERMUX_PROBE_OUT"

if ! grep -qF "SVDIR=\"$TERMUX_PREFIX/var/service\" sv restart actr-runner actr-web" <<< "$TERMUX_OUT"; then
  echo "Error: Expected 'SVDIR=\"$TERMUX_PREFIX/var/service\" sv restart actr-runner actr-web' hint in Termux install output!" >&2
  printf '%s\n' "$TERMUX_OUT" >&2
  exit 1
fi

TERMUX_SVDIR_OUT=$(env -u ACTR_INSTALL_DIR \
  SVDIR="$TERMUX_PREFIX/var/service" \
  ACTR_VERSION="v$VERSION" \
  ACTR_DOWNLOAD_BASE_URL="http://127.0.0.1:$PORT" \
  HOME="$FAKE_HOME" \
  TERMUX_VERSION="0.118.0" \
  PREFIX="$TERMUX_PREFIX" \
  PATH="$MOCK_BIN:$PATH" \
  /bin/sh "$REPO_ROOT/install.sh")

if ! grep -qE '(^|[[:space:]])sv restart actr-runner actr-web' <<< "$TERMUX_SVDIR_OUT" || grep -qF "SVDIR=" <<< "$TERMUX_SVDIR_OUT"; then
  echo "Error: Expected plain 'sv restart actr-runner actr-web' hint when SVDIR is set!" >&2
  printf '%s\n' "$TERMUX_SVDIR_OUT" >&2
  exit 1
fi

echo "✓ Test Case 3: Termux android/arm64 install and sv hint passed."

# 9. Termux non-arm64 rejection test
MOCK_ARMV7_BIN="$TEST_DIR/mock_armv7_bin"
mkdir -p "$MOCK_ARMV7_BIN"
cat > "$MOCK_ARMV7_BIN/uname" <<EOF
#!/bin/sh
case "\${1:-}" in
  -s) echo "Linux" ;;
  -m) echo "armv7l" ;;
  -o) echo "Android" ;;
  *) exec "$REAL_UNAME" "\$@" ;;
esac
EOF
chmod +x "$MOCK_ARMV7_BIN/uname"

set +e
ARMV7_ERR=$(env -u ACTR_INSTALL_DIR -u SVDIR \
  ACTR_VERSION="v$VERSION" \
  ACTR_DOWNLOAD_BASE_URL="http://127.0.0.1:$PORT" \
  HOME="$FAKE_HOME" \
  TERMUX_VERSION="0.118.0" \
  PREFIX="$TERMUX_PREFIX" \
  PATH="$MOCK_ARMV7_BIN:$PATH" \
  /bin/sh "$REPO_ROOT/install.sh" 2>&1)
ARMV7_RESULT=$?
set -e

if [ "$ARMV7_RESULT" -eq 0 ]; then
  echo "Error: Installer succeeded for unsupported Android armv7l architecture!" >&2
  exit 1
fi

if ! grep -q "Unsupported Android architecture" <<< "$ARMV7_ERR"; then
  echo "Error: Expected 'Unsupported Android architecture' error message, got:" >&2
  printf '%s\n' "$ARMV7_ERR" >&2
  exit 1
fi

echo "✓ Test Case 4: Termux non-arm64 rejection passed."
echo "==> All install.sh test cases PASSED successfully."
