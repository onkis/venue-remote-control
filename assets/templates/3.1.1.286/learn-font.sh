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

# Show lists of every folder, captured 2026-10-22 (folder-N.png).
# folder-1.png: Andy Ortiz Setup
i=0
while IFS= read -r label; do
	learn folder-1.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
1.31.17 Andy matrix
1.31.17 Andy1
1.31.17 delayed, eqd Andy
2.5.17 last save
Andy Matrix EQ'd
last
post tune
saturday
Sunday
ROWS
# folder-2.png: Demo Shows
i=0
while IFS= read -r label; do
	learn folder-2.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
48 Channel FOH LCR
48 Channel FOH LR+Mono
48 Channel Monitors
96 Channel FOH LCR
96 Channel FOH LR+Mono
96 Channel Monitors
Basic System with Plug-Ins
Clear Console with Plug-Ins
SC48 Console with Plug-Ins
SC48 FOH & Monitors
Tap Tempo Examples
VCA Spill Example
ROWS
# folder-3.png: Nate Stuff
i=0
while IFS= read -r label; do
	learn folder-3.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
Drum mix with new cage (bad..)
Nate Drum mix with In-ear
Nate Drums
n[ov] 29
Untitled 1
ROWS
# folder-4.png: Services
i=0
while IFS= read -r label; do
	learn folder-4.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
11-23-25
oct 5th
Sun 2-1-26 AB
Sunday 11-16-25
Sunday 9-25-25
ROWS
# folder-5.png: Stephen Stay Out
i=0
while IFS= read -r label; do
	learn folder-5.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
9.8.24
Sun 18
ROWS
# folder-6.png: Stephen's Mixes
i=0
while IFS= read -r label; do
	learn folder-6.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
I told you n[ot] to open Hinders
Mark's Last Sunday
Stephen 06.14.26
Stephen 07.26.26
Stephen 08.23.26
Stephen 09.20.26
ROWS
# folder-7.png: You can come in and do whatever
i=0
while IFS= read -r label; do
	learn folder-7.png 330 587 142 $i "$label"; i=$((i + 1))
done <<'ROWS'
08.2.26 sunday
Austen 10.11.26-don't reuse
Austen 5-10
Austen 8.9.26
Austen 9.6.26
Sup bro- [fr]om Austen 3-29
ROWS
