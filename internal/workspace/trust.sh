cd "$HOME/utena" || exit 8
P=$(pwd -P)
command -v perl >/dev/null && perl -MJSON::PP -MTime::HiRes -e1 2>/dev/null || exit 24
exec perl -e "$1" "$HOME/.claude.json" "$P"
