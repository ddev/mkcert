#!/usr/bin/env bash
# Checks a GoReleaser dist directory: the release asset names, SHA256SUMS, and
# the version the Linux binary reports. Usage: check-release-assets.sh <dist>
set -eu -o pipefail
export LC_ALL=C

dist=${1:?usage: $0 <dist directory>}
tag=$(jq -r .tag "$dist/metadata.json")

expected=$(for target in \
	darwin-amd64 darwin-arm64 \
	freebsd-amd64 freebsd-arm64 \
	linux-amd64 linux-arm linux-arm64 linux-riscv64 \
	windows-amd64.exe windows-arm64.exe; do
	echo "mkcert-$tag-$target"
done | sort)

# The binaries GoReleaser uploads, as name<TAB>path.
assets=$(jq -r '.[] | select(.type == "Binary" and (.name | startswith("mkcert-"))) | "\(.name)\t\(.path)"' "$dist/artifacts.json" | sort)

if [ "$(cut -f1 <<<"$assets" | sort)" != "$expected" ]; then
	echo "Release assets don't match the expected names." >&2
	diff <(echo "$expected") <(cut -f1 <<<"$assets" | sort) >&2 || true
	exit 1
fi

if [ "$(awk '{ print $2 }' "$dist/SHA256SUMS" | sort)" != "$expected" ]; then
	echo "SHA256SUMS doesn't list exactly the release assets:" >&2
	cat "$dist/SHA256SUMS" >&2
	exit 1
fi

while IFS=$'\t' read -r name path; do
	want=$(awk -v f="$name" '$2 == f { print $1 }' "$dist/SHA256SUMS")
	got=$(sha256sum "$path" | cut -d' ' -f1)
	if [ "$want" != "$got" ]; then
		echo "$name: SHA256SUMS has $want, but $path is $got" >&2
		exit 1
	fi
done <<<"$assets"

linux_amd64=$(awk -F'\t' -v f="mkcert-$tag-linux-amd64" '$1 == f { print $2 }' <<<"$assets")
version=$("$linux_amd64" -version)
if [ "$version" != "$tag" ]; then
	echo "mkcert -version printed $version, expected $tag" >&2
	exit 1
fi

echo "OK: $(wc -l <<<"$assets") assets for $tag, SHA256SUMS matches, -version prints $tag"
