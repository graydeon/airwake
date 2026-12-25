#!/usr/bin/env bash
# What docs/demo.gif shows. Types two commands and runs them for real; needs airwake on PATH.
#   airwake find 2026-09-23T07 N34W118 >/dev/null     # fetch the day first
#   asciinema rec --cols 92 --rows 18 -c docs/demo.sh demo.cast
#   agg --theme github-dark --font-size 16 --idle-time-limit 9 --last-frame-duration 5 demo.cast docs/demo.gif
pause() { read -rt "$1" <> <(:) || :; }
type() {
  local i
  for ((i = 0; i < ${#1}; i++)); do printf %s "${1:i:1}"; pause 0.025; done
}
say() { printf '\e[36m%s\e[0m\n' "$1"; }
run() {
  printf '\e[1;32m$\e[0m '; type "$1"; pause 0.4; echo
  eval "$1" 2>/dev/null
}

say '# Mojave Desert, 23 September 2026, 07:00 to 08:00 UTC. The FAA had announced a GPS test.'
run 'airwake find 2026-09-23T07 N34W118 gps-lost'
pause 1.5
echo
say '# 14 aircraft stopped sending a position, of 14 that could have shown it.'
say '# One is an Airbus A350, 899129. Print a line each time the source of its position changes:'
pause 1.5
run "airwake look 2026-09-23T07 N34W118 | grep 'evidence 899129' |
    awk '\$9 != src { print substr(\$3, 12, 8), \$4, \$5, \$6 \" ft\", src = \$9 }'"
pause 1
echo
say '# adsb_icao: the aircraft sends its own position. mlat: it does not, and'
say '# receivers on the ground measure where it is. Twice in 20 minutes it went silent.'
pause 1
