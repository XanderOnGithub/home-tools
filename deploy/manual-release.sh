#!/usr/bin/env bash
# From Git Bash, WSL, macOS or Linux. Only --push writes to GHCR.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
if (( $# > 1 )); then
  echo 'Usage: bash deploy/manual-release.sh [--push]' >&2
  exit 2
fi
case "${1:-}" in
  '') output=--load ;;
  --push) output=--push ;;
  *) echo 'Usage: bash deploy/manual-release.sh [--push]' >&2; exit 2 ;;
esac
if [[ -n "$(git status --porcelain --untracked-files=normal)" ]]; then
  echo 'Commit or stash your local changes first. Only committed files are built.' >&2
  exit 1
fi
sha=$(git rev-parse --verify HEAD)
image="ghcr.io/xanderongithub/home-tools:manual-amd64-$sha"
docker buildx version
# Both invocations use exactly the same committed tree. Local secrets,
# data and generated files never enter the Docker build context.
build() {
  git -c core.autocrlf=false archive --format=tar "$sha" | docker buildx build --platform linux/amd64 "$@" -
}
build --target checks --build-arg "SCAN_DATE=$(date -u +%F)"
build --build-arg "VERSION=$sha" \
  --label org.opencontainers.image.source=https://github.com/XanderOnGithub/home-tools \
  --label "org.opencontainers.image.revision=$sha" --tag "$image" "$output"
if [[ $output == --push ]]; then
  echo "Set the Home Tools image in ZimaOS to $image"
  echo "Expected /healthz response: ok $sha"
else
  echo "Built locally only: $image"
fi
