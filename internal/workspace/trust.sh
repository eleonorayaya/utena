cd "$HOME/utena/workspaces/$1" || exit 8
P=$(pwd -P)
command -v perl >/dev/null && perl -MJSON::PP -MTime::HiRes -e1 2>/dev/null || exit 24
exec perl -e "$2" "$HOME/.claude.json" "$P"
