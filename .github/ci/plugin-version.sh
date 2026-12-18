#!/bin/sh
# Fails when files under plugins/NAME/ changed against the base but NAME's version in
# .claude-plugin/plugin.json did not: claude plugin update only fetches on a version change.
# Usage: plugin-version.sh BASE_REF   (a commit-ish; compared from its merge base with HEAD)
set -eu
base=$(git merge-base "$1" HEAD)
status=0
for dir in plugins/*/; do
  name=${dir#plugins/}; name=${name%/}
  git diff --quiet "$base" HEAD -- "$dir" && continue
  old=$(git show "$base:plugins/$name/.claude-plugin/plugin.json" 2>/dev/null | jq -r .version) || old=
  [ -n "$old" ] || continue # a new plugin has no version to raise
  new=$(jq -r .version "plugins/$name/.claude-plugin/plugin.json")
  if [ "$old" = "$new" ]; then
    echo "plugin $name: files under plugins/$name/ changed but its version is still $old; raise it in plugins/$name/.claude-plugin/plugin.json" >&2
    status=1
  fi
done
exit $status
