w="$HOME/utena/workspaces/$2"
[ -d "$w/docs" ] || exit 8
command -v perl >/dev/null && perl -MJSON::PP -e1 2>/dev/null || exit 24
p=$1 j=$3
set --
for d in "$w"/*/; do
  [ -f "${d}.git" ] && set -- "$@" "${d%/}"
done
mkdir -p "$w/.claude" || exit 22
perl -e "$p" "$j" "$w/.claude/settings.json" "$@"
c=$?
[ "$c" -eq 0 ] || { [ "$c" -eq 22 ] && exit 22; exit 21; }
