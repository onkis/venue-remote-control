#!/bin/sh
# Rebuilds font-list.json from list rows with known text in the reference
# screenshots. Letters that touch on screen are [bracketed].
# Run from the repo root: sh assets/templates/3.1.1.286/learn-font.sh
set -e
dir=assets/templates/3.1.1.286
screens=testdata/screens/3.1.1.286
font=$dir/font-list.json
venue=${VENUE:-bin/venue}
rm -f "$font"

learn() { # file x0 x1 y0 row label
	y=$(($4 + 20 * $5))
	"$venue" font learn --font "$font" "$screens/$1" "$2" "$y" "$3" $((y + 20)) "$6"
}

i=0
for label in "Andy O[rt]iz Setup" "Baseline" "Demo Sh[ow]s" "Nate Stu[ff]" "Se[rv]ices" \
	"Stephen Stay Out" "Stephen's Mixes" "You can come in and do whatever"; do
	learn filing-load.png 15 272 142 $i "$label"; i=$((i + 1))
done

i=0
for label in "Baseline 10.16.26" "Baseline 10.18.26" "Baseline 6.5.25" "Baseline 6.8.25" "Member Meeting"; do
	learn filing-load.png 330 587 142 $i "$label"; i=$((i + 1))
done

i=0
for label in "Acoustic" "Acoustic_1" "Bass" "E Guitar" "Godwin" "HandHeld" "josh" "Justin" "Justin_1" "Kick test"; do
	learn channel-presets.png 26 250 176 $i "$label"; i=$((i + 1))
done
