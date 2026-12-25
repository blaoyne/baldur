#!/bin/sh
# Baldur – update guard (ExecStartPre). Lives next to the program (/var/lib/baldur/bin).
# If a new version fails to start 3 times in a row, the previous one (baldur.prev) comes back.
d="$(dirname "$(readlink -f "$0")")"
m="$d/update-pending"
[ -f "$m" ] || exit 0
n="$(cat "$m" 2>/dev/null | tr -cd 0-9)"
n=$(( ${n:-0} + 1 ))
if [ "$n" -gt 3 ] && [ -f "$d/baldur.prev" ]; then
	mv -f "$d/baldur.prev" "$d/baldur"
	rm -f "$m"
	echo "$(date '+%d.%m %H:%M')" > "$d/update-rolledback"
	echo "Baldur: the new version did not start – previous one restored" >&2
	exit 0
fi
echo "$n" > "$m"
exit 0
