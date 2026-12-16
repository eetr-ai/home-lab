#!/bin/sh

# Attach this terminal to the tmux session the browser tab named, or, called as
# `attach.sh --end NAME`, end that session: closing a tab in the panel means
# the shell is done with, and reopening the name should start a fresh one.
#
# The name arrives from a URL query string, so it is input from the browser and
# is checked as such: letters, digits, underscore and hyphen, 1 to 32 of them.
# That is the whole of what tmux needs, and it keeps the name out of every
# character tmux gives a meaning to in a target (`:` and `.`).
#
# A `case` with a negated class rather than grep, because grep matches line by
# line and would accept a name with a newline in it as long as one line passed.

set -eu

mode=attach
if [ "$#" -eq 2 ] && [ "$1" = "--end" ]; then
  mode=end
  shift
fi

if [ "$#" -gt 1 ]; then
  echo "console: expected one session name, got $#." >&2
  exit 2
fi

name=${1:-main}

case $name in
  *[!A-Za-z0-9_-]*)
    echo "console: '$name' is not a valid session name; use letters, digits, _ and -." >&2
    exit 2
    ;;
esac

if [ "${#name}" -gt 32 ]; then
  echo "console: session names are at most 32 characters." >&2
  exit 2
fi

if [ "$mode" = end ]; then
  # `=` makes the target an exact name rather than a prefix, so ending `shell-1`
  # can never take `shell-10` with it. A session that is already gone is the
  # outcome asked for, not an error.
  tmux kill-session -t "=$name" 2>/dev/null || true
  echo "console: ended '$name'."
  exit 0
fi

exec tmux new-session -A -s "$name"
