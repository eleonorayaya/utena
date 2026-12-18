w="$HOME/utena/workspaces/$2"
[ -d "$w/docs" ] || exit 8
command -v perl >/dev/null && perl -MJSON::PP -e1 2>/dev/null || exit 24
p=$1 j=$3
set --
for d in "$w"/*/; do
  [ -f "${d}.git" ] && set -- "$@" "${d%/}"
done
mkdir -p "$w/.claude" || exit 22
t=$w/.claude/settings.json.$$
perl -e "$p" "$j" "$@" >"$t" && [ -s "$t" ] || { rm -f "$t"; exit 21; }
mv -f "$t" "$w/.claude/settings.json" || { rm -f "$t"; exit 22; }
