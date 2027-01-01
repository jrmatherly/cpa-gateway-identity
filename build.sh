#!/usr/bin/env bash
# Builds the plugin for Linux on amd64 and arm64 into dist/, with the names and
# the checksums.txt that CPA's plugin store looks for.
#
#   build.sh <version>
#   build.sh 0.1.0
#
# It needs Go, Zig and zip.
set -euo pipefail
cd "$(dirname "$0")"

# The same rule as CPA's store, which takes the "v" off a release tag.
version=${1:-}
if ! [[ $version =~ ^[0-9][0-9A-Za-z.+-]*$ ]]; then
  echo "usage: $0 <version without a leading v, such as 0.1.0>" >&2
  exit 2
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
rm -rf dist
mkdir dist

for target in amd64:x86_64 arm64:aarch64; do
  arch=${target%%:*}
  # glibc 2.36 is the C library of CPA's image.
  CGO_ENABLED=1 GOOS=linux GOARCH=$arch CC="zig cc -target ${target##*:}-linux-gnu.2.36" \
    go build -buildmode=c-shared -trimpath -ldflags "-X main.version=$version" -o "$work/$arch/gateway-identity.so" .
  # Fixed times and modes give the same zip for the same library.
  files=("$work/$arch/gateway-identity.so" "$work/$arch/LICENSE" "$work/$arch/THIRD_PARTY_NOTICES.txt")
  cp LICENSE THIRD_PARTY_NOTICES.txt "$work/$arch/"
  chmod 755 "${files[0]}"
  chmod 644 "${files[1]}" "${files[2]}"
  TZ=UTC touch -t 198001010000 "${files[@]}"
  TZ=UTC zip -qXj "dist/gateway-identity_${version}_linux_$arch.zip" "${files[@]}"
done

(cd dist && shasum -a 256 ./*.zip | sed 's|\./||' > checksums.txt && cat checksums.txt)
