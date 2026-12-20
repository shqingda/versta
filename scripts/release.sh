#!/bin/sh
# Push the release tag. Only GitHub Actions builds and uploads release files.
set -eu
cd "$(dirname "$0")/.."
repo=shqingda/versta
if [ "$#" -gt 1 ] || [ "${1:--upload}" != -upload ]; then
  echo 'Usage: scripts/release.sh [-upload]' >&2
  exit 2
fi

sha=$(git rev-parse HEAD)
version=$(sed -n 's/^  version: "\([0-9][0-9.]*\)",$/\1/p' mygo.config.ts)
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo 'Invalid version in mygo.config.ts' >&2; exit 1; }
tag=v$version
git diff --quiet HEAD -- || { echo 'Commit tracked changes first.' >&2; exit 1; }
grep -Fxq "## $version" CHANGELOG.md || { echo "Missing changelog for $tag" >&2; exit 1; }
main=$(gh api "repos/$repo/commits/main" --jq .sha)
[ "$sha" = "$main" ] || { echo 'Push the release commit to main first.' >&2; exit 1; }
ci=$(gh run list -R "$repo" -w ci.yml --commit "$sha" --branch main --event push -L 1 --json databaseId -q '.[0].databaseId')
[ -n "$ci" ] || { echo "No main CI run for $sha" >&2; exit 1; }
gh run watch "$ci" -R "$repo" --exit-status --interval 15
git push "https://github.com/$repo.git" "$sha:refs/tags/$tag"

for _ in $(seq 1 12); do
  run=$(gh run list -R "$repo" -w release.yml --commit "$sha" --branch "$tag" --event push -L 1 --json databaseId -q '.[0].databaseId')
  if [ -n "$run" ]; then
    echo "https://github.com/$repo/actions/runs/$run"
    exec gh run watch "$run" -R "$repo" --exit-status --interval 15
  fi
  sleep 5
done
echo "No Release run found for $tag. Check https://github.com/$repo/actions/workflows/release.yml" >&2
exit 1
