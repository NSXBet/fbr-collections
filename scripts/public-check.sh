#!/bin/sh
# public-check: fails when the tree or the commits hold something that must
# not be published. CI runs it on every push and pull request.
#
#   scripts/public-check.sh            check the tracked files
#   scripts/public-check.sh BASE_REF   also check the commits in BASE_REF..HEAD
set -eu
cd "$(git rev-parse --show-toplevel)"
fail=0
report() { printf 'public-check: %s\n' "$1" >&2; printf '%s\n' "$2" | sed 's/^/  /' >&2; fail=1; }

# Text only: build outputs and binaries stay out of the repository.
binaries=$(git ls-files -z | xargs -0 file -N --mime-encoding | awk -F': ' '$2 == "binary" {print $1}')
[ -z "$binaries" ] || report "binary files are tracked; keep build outputs untracked" "$binaries"

# bun.lock resolves against the default npm registry, so it holds no URLs.
urls=$(grep -n 'https\{0,1\}://' bun.lock || true)
[ -z "$urls" ] || report "bun.lock names a registry; reinstall with NPM_CONFIG_REGISTRY=https://registry.npmjs.org/ BUN_CONFIG_REGISTRY=https://registry.npmjs.org/ bun install" "$urls"

# E-mail addresses: only GitHub noreply and example domains.
mails=$(git grep -n -I -E '[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}' -- . ':!*.svg' |
  grep -v -E '@users\.noreply\.github\.com|noreply@github\.com|@example\.(com|org|net)' || true)
[ -z "$mails" ] || report "e-mail addresses in tracked files" "$mails"

# Paths from someone's machine.
paths=$(git grep -n -I -E '/Users/[A-Za-z]|/home/[a-z]|[A-Z]:\\Users\\|/private/tmp/|/var/folders/' -- . ':!scripts/public-check.sh' || true)
[ -z "$paths" ] || report "local machine paths in tracked files" "$paths"

# Commit identities: GitHub noreply addresses only, trailers included.
if [ $# -gt 0 ]; then
  ids=$(git log --format='%h %ae%n%h %ce%n%(trailers:key=Co-authored-by,valueonly,separator=%n)' "$1..HEAD" |
    grep -E '@' | grep -v -E 'users\.noreply\.github\.com|noreply@github\.com' || true)
  [ -z "$ids" ] || report "commits carry a non-noreply e-mail; set user.email to your GitHub noreply address and rewrite them" "$ids"
fi

[ "$fail" -eq 0 ] && echo "public-check: ok"
exit "$fail"
