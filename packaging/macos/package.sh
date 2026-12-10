#!/usr/bin/env bash
# Builds RunTTD.app (universal, ad-hoc signed) and wraps it in a disk image.
# Usage, on macOS: packaging/macos/package.sh <version> [outdir], outdir relative to the repo root.
set -euo pipefail

version=${1:?usage: package.sh <version> [outdir]}
outdir=${2:-dist}
cd "$(dirname "$0")/../.."

# The bundle version must be numeric: a v1.8.0 tag gives 1.8.0, anything else 0.0.0.
plist_version=0.0.0
tag_re='^v([0-9]+\.[0-9]+\.[0-9]+)$'
if [[ $version =~ $tag_re ]]; then
	plist_version=${BASH_REMATCH[1]}
fi

staging=$(mktemp -d)
trap 'rm -rf "$staging"' EXIT
dmgdir="$staging/dmg"
app="$dmgdir/RunTTD.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

# Go 1.27 dropped macOS 12, so building with it raises the real minimum.
# Releases build with go.mod's Go; the README's Compatibility section states the result.
go_minor=$(go env GOVERSION | sed -nE 's/^go1\.([0-9]+).*/\1/p')
if [[ -z $go_minor ]]; then
	echo "package.sh: can't read the Go version from $(go env GOVERSION)" >&2
	exit 1
fi
minos=12.0
if ((go_minor >= 27)); then
	minos=13.0
fi
# Without this, clang targets the building Mac's macOS version, not LSMinimumSystemVersion.
export MACOSX_DEPLOYMENT_TARGET=$minos
for arch in amd64 arm64; do
	CGO_ENABLED=1 GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.Version=$version" -o "$staging/RunTTD-$arch" ./cmd/runttd
done
exe="$app/Contents/MacOS/RunTTD"
lipo -create -output "$exe" "$staging/RunTTD-amd64" "$staging/RunTTD-arm64"
lipo "$exe" -verify_arch x86_64 arm64
built_minos=$(vtool -show-build "$exe" | awk '$1 == "minos" { print $2 }' | sort -u)
if [[ $built_minos != "$minos" ]]; then
	echo "package.sh: built for macOS ${built_minos:-unknown}, expected $minos" >&2
	exit 1
fi

sed -e "s/@VERSION@/$plist_version/g" -e "s/@MINOS@/$minos/g" packaging/macos/Info.plist > "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"

iconset="$staging/RunTTD.iconset"
mkdir -p "$iconset"
for size in 16 32 128 256 512; do
	sips -z "$size" "$size" packaging/macos/icon.png --out "$iconset/icon_${size}x${size}.png" >/dev/null
	sips -z $((size * 2)) $((size * 2)) packaging/macos/icon.png --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/RunTTD.icns" "$iconset"

# A downloaded app without a valid signature over the whole bundle is reported as damaged.
codesign --force --sign - "$app"
codesign --verify --strict --verbose=2 "$app"
# Runs this Mac's slice; on CI's Apple silicon runners that is the arm64 one.
"$exe" --version

ln -s /Applications "$dmgdir/Applications"
mkdir -p "$outdir"
dmg="$outdir/RunTTD-macos-universal.dmg"
# hdiutil now and then fails with "Resource busy" on CI runners. Its default APFS
# image is sometimes sized too small for the app ("No space left on device").
for attempt in 1 2 3; do
	if hdiutil create -volname RunTTD -srcfolder "$dmgdir" -fs HFS+ -format UDZO -ov "$dmg"; then
		break
	fi
	if [[ $attempt == 3 ]]; then
		exit 1
	fi
	sleep 5
done
echo "$dmg"
