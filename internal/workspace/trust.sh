cd "$HOME/utena" || exit 8
P=$(pwd -P)
command -v perl >/dev/null && perl -MJSON::PP -MTime::HiRes -e1 2>/dev/null || exit 24
f=${CLAUDE_CONFIG_DIR:-$HOME}/.claude.json
perl -e "$1" "$f" "$P" || exit $?
[ -n "$2" ] || exit 0
w=$HOME/utena/workspaces/$2
for c in "$w"/ "$w"/*/; do
  [ "$c" = "$w"/ ] && [ -d "$c" ] || [ -f "${c}.git" ] || continue
  perl -e "$1" "$f" "$(cd "$c" && pwd -P)" || exit $?
done
