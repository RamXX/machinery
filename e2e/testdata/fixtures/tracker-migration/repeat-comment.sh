#!/bin/sh
set -eu
comment=$(sed -n '/^### /,$p' "$1")
test -n "$comment"
printf '\n%s\n' "$comment" >> "$1"
