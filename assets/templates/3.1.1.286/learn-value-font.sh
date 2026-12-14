#!/bin/sh
# Rebuilds font-value.json, the font of the value an aux send's name
# field shows while its knob is held, from a recorded sweep of one knob
# (testdata/.../sends/knob-NN.png: the knob NN pixels up from -INF).
# Run from the repo root: sh assets/templates/3.1.1.286/learn-value-font.sh
#
# A 4 touches whatever follows it. Only the pairs in these values are
# known ([47] [42] [4.]); another reads as "?".
set -e
dir=assets/templates/3.1.1.286
sends=testdata/screens/3.1.1.286/sends
font=$dir/font-value.json
venue=${VENUE:-bin/venue}
rm -f "$font"
n=0
while IFS= read -r label; do
	"$venue" font learn --font "$font" -- "$sends/knob-$(printf %02d $n).png" 61 15 104 31 "$label"
	n=$((n + 1))
done <"$sends/values.txt"
