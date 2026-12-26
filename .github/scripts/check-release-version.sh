#!/usr/bin/env bash
# Fail if the release tag does not match SYSTEM_VERSION in src/def.go.
# The "v" prefix and a suffix like "-rc1" are ignored, so v3.3.6-rc1 matches 3.3.6.
# Usage: check-release-version.sh <tag>
set -euo pipefail

tag="${1:?usage: $0 <tag>}"
def="$(dirname "$0")/../../src/def.go"

version="$(sed -nE 's/^[[:space:]]*SYSTEM_VERSION[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' "$def")"
if [ -z "$version" ]; then
  echo "::error::SYSTEM_VERSION not found in src/def.go"
  exit 1
fi

tag_version="${tag#v}"
tag_version="${tag_version%%-*}"
if [ "$tag_version" != "$version" ]; then
  echo "::error::Tag $tag does not match SYSTEM_VERSION $version in src/def.go. Update src/def.go, then tag the new commit."
  exit 1
fi
echo "Tag $tag matches SYSTEM_VERSION $version"
