#!/usr/bin/env bash
set -euo pipefail

stage=$(mktemp -d)
trap 'rm -f -- "$stage/"*; rmdir -- "$stage"' EXIT
assets_endpoint="repos/$GITHUB_REPOSITORY/releases/$RELEASE_ID/assets?per_page=100"

asset_sha256() {
  local name=$1 digest=$2
  if ! [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    printf '::error::GitHub did not report a valid SHA-256 digest for %s.\n' "$name" >&2
    return 1
  fi
  printf '%s\n' "${digest#sha256:}"
}

gh api --paginate "$assets_endpoint" \
  --jq '.[] | select(.state == "uploaded" or .name == "SHA256SUMS") | [.id, .name, (.digest // "unknown"), .state] | @tsv' > "$stage/assets"

existing_checksum=
existing_manifest_id=
: > "$stage/checksums"
while IFS=$'\t' read -r asset_id name digest state; do
  case "$name" in
    SHA256SUMS)
      existing_manifest_id=$asset_id
      if [[ "$state" == uploaded ]]; then
        existing_checksum=$(asset_sha256 "$name" "$digest")
      fi
      ;;
    *.sha256) ;;
    *)
      checksum=$(asset_sha256 "$name" "$digest")
      printf '%s  %s\n' "$checksum" "$name" >> "$stage/checksums"
      ;;
  esac
done < "$stage/assets"

if [[ ! -s "$stage/checksums" ]]; then
  echo 'No uploaded packages to include in SHA256SUMS.'
  exit 0
fi

LC_ALL=C sort -k2 "$stage/checksums" > "$stage/SHA256SUMS"
checksum=$(sha256sum "$stage/SHA256SUMS")
checksum=${checksum%% *}
if [[ "$existing_checksum" != "$checksum" ]]; then
  upload_args=()
  if [[ -n "$existing_manifest_id" ]]; then
    upload_args+=(--clobber)
  fi
  gh release upload --repo "$GITHUB_REPOSITORY" "${upload_args[@]}" -- "$RELEASE_TAG" "$stage/SHA256SUMS"
  published=$(gh api --paginate "$assets_endpoint" \
    --jq '.[] | select(.state == "uploaded" and .name == "SHA256SUMS") | [.id, (.digest // "unknown")] | @tsv')
  IFS=$'\t' read -r asset_id digest <<< "$published"
  if [[ -z "$asset_id" ]] || [[ "$(asset_sha256 SHA256SUMS "$digest")" != "$checksum" ]]; then
    echo '::error::The uploaded SHA256SUMS could not be verified.' >&2
    exit 1
  fi
fi
