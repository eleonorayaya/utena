cd "$HOME/utena/workspaces/$1" || exit 8
n=$2; pid=$3; id=$4; shift 4
f=.utena/park/$n
[ -f "$f" ] && exit 41
case $pid in ''|*[!0-9]*) exit 40 ;; esac
ppid=$(ps -o ppid= -p "$pid" 2>/dev/null) || exit 40
ppid=$(echo $ppid)
comm=$(ps -o comm= -p "$ppid" 2>/dev/null) || exit 40
[ "${comm##*/}" = sh ] || exit 40
case "$(ps -o command= -p "$pid" 2>/dev/null) $(ps -o command= -p "$ppid" 2>/dev/null)" in *"$id"*) ;; *) exit 40 ;; esac
mkdir -p .utena/park && printf '%s\n' "$@" >"$f.tmp" && mv "$f.tmp" "$f" || exit 42
kill "$pid" || { rm -f "$f"; exit 43; }
