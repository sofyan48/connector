#!/usr/bin/env bash
# Print the version of a release tag: v1.2.3 gives 1.2.3, and v1.2.3-rc1 gives 1.2.3-rc1.
# The release workflows build it into the binary. Fails if the tag is not a version.
# Usage: release-version.sh <tag>
set -euo pipefail

tag="${1:?usage: $0 <tag>}"
if [[ ! "$tag" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "::error::Tag $tag is not a version such as v1.2.3 or v1.2.3-rc1" >&2
  exit 1
fi
echo "${tag#v}"
