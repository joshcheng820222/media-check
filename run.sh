#!/bin/sh
set -eu

REPO="joshcheng820222/media-check"
VERSION="${MEDIA_CHECK_VERSION:-latest}"

detect_os() {
    case "$(uname -s)" in
        Linux*)  echo "linux" ;;
        Darwin*) echo "darwin" ;;
        *)
            echo "error: unsupported OS: $(uname -s)" >&2
            exit 1
            ;;
    esac
}

detect_arch() {
    case "$(uname -m)" in
        x86_64|amd64)   echo "amd64" ;;
        aarch64|arm64)  echo "arm64" ;;
        *)
            echo "error: unsupported architecture: $(uname -m)" >&2
            exit 1
            ;;
    esac
}

download() {
    url="$1"
    dest="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL -o "$dest" "$url"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$dest" "$url"
    else
        echo "error: neither curl nor wget is installed" >&2
        exit 1
    fi
}

verify_sha256() {
    file="$1"
    sums_file="$2"
    asset_name="$3"

    expected="$(awk -v name="$asset_name" '$2 == name { print $1; exit }' "$sums_file")"
    if [ -z "$expected" ]; then
        echo "error: checksum entry for $asset_name not found in SHA256SUMS.txt" >&2
        exit 1
    fi

    actual=""
    if command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "$file" | awk '{ print $1 }')"
    elif command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "$file" | awk '{ print $1 }')"
    else
        return 0
    fi

    if [ "$actual" != "$expected" ]; then
        echo "error: SHA256 verification failed for $asset_name" >&2
        echo "  expected: $expected" >&2
        echo "  actual:   $actual" >&2
        exit 1
    fi
}

OS="$(detect_os)"
ARCH="$(detect_arch)"
ASSET="media-check-${OS}-${ARCH}"

if [ "$VERSION" = "latest" ]; then
    BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
    BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMPDIR="$(mktemp -d 2>/dev/null || mktemp -d -t media-check)"
trap 'rm -rf "$TMPDIR"' EXIT INT TERM

BIN_PATH="${TMPDIR}/${ASSET}"
SUMS_PATH="${TMPDIR}/SHA256SUMS.txt"

download "${BASE_URL}/${ASSET}" "$BIN_PATH"
download "${BASE_URL}/SHA256SUMS.txt" "$SUMS_PATH"
verify_sha256 "$BIN_PATH" "$SUMS_PATH" "$ASSET"

chmod +x "$BIN_PATH"
"$BIN_PATH" "$@"
