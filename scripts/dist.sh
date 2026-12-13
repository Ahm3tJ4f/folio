#!/bin/sh
# Builds the release archives of folio in dist/:
#
#   scripts/dist.sh v0.1.0
#
# Each archive has the binary, the README, and the license. SHA256SUMS
# lists the checksum of each archive.
set -eu

version="${1:?give the version, such as v0.1.0}"
commit="$(git rev-parse HEAD)"
targets="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64"

rm -rf dist
mkdir -p dist

for target in $targets; do
	os="${target%/*}"
	arch="${target#*/}"
	name="folio-$os-$arch"
	stage="dist/$name"
	exe=folio
	[ "$os" = windows ] && exe=folio.exe

	mkdir -p "$stage"
	CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
		-ldflags "-s -w -X main.Version=${version#v} -X main.CommitSHA=$commit" \
		-o "$stage/$exe" ./cmd/folio
	cp README.md LICENSE "$stage/"

	if [ "$os" = windows ]; then
		(cd "$stage" && zip -q "../$name.zip" "$exe" README.md LICENSE)
	else
		tar -czf "dist/$name.tar.gz" -C "$stage" "$exe" README.md LICENSE
	fi
	rm -rf "$stage"
	echo "dist/$name"
done

cd dist
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum -- * >SHA256SUMS
else
	shasum -a 256 -- * >SHA256SUMS
fi
