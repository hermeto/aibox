#!/usr/bin/env bash
# Verifies the Developer Certificate of Origin sign-off on every non-merge commit in
# <base>..<head>. Each commit must carry a "Signed-off-by:" trailer whose email matches
# the commit author's email. Commits authored by the automation bots listed in
# EXEMPT_AUTHORS are skipped: a bot cannot certify the DCO, and their sign-off trailer
# does not match the author email. Usage: dco-check.sh <base-ref> <head-ref>
set -euo pipefail

# Exact author emails, not a "[bot]" suffix match, so a new bot is exempted on purpose.
EXEMPT_AUTHORS=(
  "49699333+dependabot[bot]@users.noreply.github.com"      # Dependabot version updates
  "41898282+github-actions[bot]@users.noreply.github.com"  # release-please release PRs
)

is_exempt() {
  local email="$1" exempt
  for exempt in "${EXEMPT_AUTHORS[@]}"; do
    [[ "$email" == "$exempt" ]] && return 0
  done
  return 1
}

base="${1:?usage: dco-check.sh <base-ref> <head-ref>}"
head="${2:?usage: dco-check.sh <base-ref> <head-ref>}"

failed=0
checked=0
skipped=0
while IFS= read -r sha; do
  [[ -z "$sha" ]] && continue
  author_email="$(git show -s --format='%ae' "$sha")"
  subject="$(git show -s --format='%s' "$sha")"
  if is_exempt "$author_email"; then
    echo "skip  ${sha:0:12} ${subject} (exempt bot author ${author_email})"
    skipped=$((skipped + 1))
    continue
  fi
  checked=$((checked + 1))
  if grep -Eiq "^Signed-off-by: .+ <${author_email//./\\.}>\s*$" \
      <<<"$(git show -s --format='%B' "$sha")"; then
    echo "ok    ${sha:0:12} ${subject}"
  else
    echo "FAIL  ${sha:0:12} ${subject}"
    echo "      missing 'Signed-off-by: <name> <${author_email}>' (use: git commit -s)"
    failed=$((failed + 1))
  fi
done < <(git rev-list --no-merges "${base}..${head}")

echo "DCO: checked ${checked} commit(s), ${failed} without a valid sign-off, ${skipped} exempt bot commit(s) skipped."
if [[ "$failed" -ne 0 ]]; then
  echo "Fix with: git rebase --signoff ${base} && git push --force-with-lease" >&2
  exit 1
fi
