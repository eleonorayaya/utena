cd "$HOME/utena/workspaces/$1" || exit 8
n=$2; shift 2
f=.utena/park/$n
mkdir -p .utena/park && printf '%s\n' "$@" >"$f.tmp" && mv "$f.tmp" "$f" || exit 42
