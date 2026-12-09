ext=$1 f=$2
case "$f" in *"$ext") ;; *) echo "fake editor: $f does not end in $ext" >&2; exit 3 ;; esac
[ -f "$f" ] || { echo "fake editor: $f is not a file" >&2; exit 4; }
printf 'half-done edit\n' >> "$f"
exit 1
