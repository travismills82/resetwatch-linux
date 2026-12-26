#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname -- "${BASH_SOURCE[0]}")/.."
tag=${1:?Usage: scripts/release-notes.sh vMAJOR.MINOR.PATCH}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
previous=$(git describe --tags --abbrev=0 --match 'v[0-9]*' --exclude 'v*-android.*' 2>/dev/null || true)
range=HEAD
if [[ -n $previous ]]; then
    range="$previous..HEAD"
fi

printf '# ResetWatch %s\n\n' "$tag"
printf "%s\n\n" "## What's New"
awk -v target="## $tag" '
    /^## / { section = $0; next }
    section == target || section == "## Unreleased" {
        notes[section] = notes[section] $0 "\n"
    }
    END {
        summary = notes[target] ? notes[target] : notes["## Unreleased"]
        sub(/^\n+/, "", summary)
        sub(/\n+$/, "", summary)
        if (summary) print summary
    }
' CHANGELOG.md
printf '\n## Changes'
if [[ -n $previous ]]; then
    printf ' since %s' "$previous"
fi
printf '\n\n'
git log --format='- %s (%h)' --no-merges "$range"
printf '\nSee the packaged installation guide and SHA256SUMS.\n'
