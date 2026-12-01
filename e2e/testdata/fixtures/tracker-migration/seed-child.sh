#!/bin/sh
set -eu
created=$(nd create 'Find a box' --parent sample-01 --json)
child=$(printf '%s\n' "$created" | sed -n 's/^{"id":"\([^"]*\)"}$/\1/p')
test -n "$child"
nd update "$child" --follows sample-02
nd dep add sample-02 "$child"
nd defer "$child" --until 2099-01-02
nd close "$child" --reason 'Found a box.'
