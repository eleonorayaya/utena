prog=$1; shift
cd "$HOME/utena" || exit 8
P=$(pwd -P)
command -v perl >/dev/null && perl -MJSON::PP -MTime::HiRes -e1 2>/dev/null || exit 24
#claudeDir
perl -e "$prog" "$HOME/.claude.json" "$P" || exit $?
[ -n "$r" ] || exit 0
g=$(cd "$r" && git rev-parse --git-common-dir 2>/dev/null) && [ -n "$g" ] || exit 0
G=$(cd "$r" && cd "$g" && pwd -P) || exit 0
exec perl -e "$prog" "$HOME/.claude.json" "$G"
