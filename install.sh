#!/bin/sh
# Install no403: curl -fsSL https://github.com/AysanZ/no403/raw/main/install.sh | sh
# Puts one binary in ~/.local/bin. No sudo. Checks the release checksum.
set -eu

repo="AysanZ/no403"
dir="${NO403_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "no403: on Windows, download the zip from https://github.com/$repo/releases" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "no403: unsupported CPU $(uname -m)" >&2; exit 1 ;;
esac

if command -v curl >/dev/null 2>&1; then get() { curl -fsSL --retry 3 -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then get() { wget -q -O "$2" "$1"; }
else echo "no403: needs curl or wget" >&2; exit 1; fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
file="no403_${os}_${arch}.tar.gz"
base="${NO403_URL:-https://github.com/$repo/releases/latest/download}"

echo "Downloading $file..."
get "$base/$file" "$tmp/$file"
get "$base/checksums.txt" "$tmp/checksums.txt"

want="$(grep " $file\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
if command -v sha256sum >/dev/null 2>&1; then got="$(sha256sum "$tmp/$file" | cut -d' ' -f1)"
else got="$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)"; fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then
  echo "no403: checksum mismatch, not installing (a broken download, or someone in the middle)" >&2
  exit 1
fi

tar -xzf "$tmp/$file" -C "$tmp" no403
mkdir -p "$dir"
mv "$tmp/no403" "$dir/no403"
chmod +x "$dir/no403"
echo "Installed $("$dir/no403" version) to $dir/no403"

case ":$PATH:" in
  *":$dir:"*) echo "Run: no403" ;;
  *) echo "Add it to your PATH (then open a new terminal):"
     echo "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.bashrc"
     echo "Or run it directly: $dir/no403" ;;
esac
