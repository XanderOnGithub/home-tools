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
image=ghcr.io/xanderongithub/home-tools
docker buildx version
check_main() {
  local remote
  remote=$(git ls-remote --exit-code origin refs/heads/main)
  if [[ $(git branch --show-current) != main || ${remote%%[[:space:]]*} != "$sha" ]]; then
    echo 'Publishing requires current main. Run git switch main and git pull --ff-only, then retry.' >&2
    exit 1
  fi
}

# Use a dedicated multi-platform builder without changing the user's default.
builder=home-tools-release
if [[ $output == --push ]]; then
  check_main
  if ! docker buildx inspect "$builder" >/dev/null 2>&1; then
    docker buildx create --name "$builder" --driver docker-container
  fi
fi

build() {
  git -c core.autocrlf=false archive --format=tar "$sha" | docker buildx build "$@" -
}
args=(
  --build-arg "VERSION=$sha"
  --label org.opencontainers.image.source=https://github.com/XanderOnGithub/home-tools
  --label "org.opencontainers.image.revision=$sha"
)
checks=(--target checks --build-arg "SCAN_DATE=$(date -u +%F)")
if [[ $output == --push ]]; then
  build --builder "$builder" "${checks[@]}" --output type=cacheonly
  build --builder "$builder" --platform linux/amd64,linux/arm64 "${args[@]}" \
    --tag "$image:sha-$sha" --push
  # A newer main may have landed during the build. Promote the same index
  # only if this commit is still current.
  check_main
  docker buildx imagetools create --tag "$image:latest" "$image:sha-$sha"
  echo "Published $image:latest and $image:sha-$sha"
  echo "Expected /healthz response: ok $sha"
else
  build "${checks[@]}"
  build --platform linux/amd64 "${args[@]}" --tag "$image:manual-amd64-$sha" --load
  echo "Built locally only: $image:manual-amd64-$sha"
fi
