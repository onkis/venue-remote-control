#!/bin/sh
# Rebuilds font-field.json, the font of the number fields of the EQ
# block and the HPF on the selected channel's panel, from frames with
# known values (testdata/.../inputs.png and testdata/.../eq/*.png,
# captured 2026-12-18).
# Run from the repo root: sh assets/templates/3.1.1.286/learn-field-font.sh
set -e
dir=assets/templates/3.1.1.286
screens=testdata/screens/3.1.1.286
font=$dir/font-field.json
venue=${VENUE:-bin/venue}
rm -f "$font"

learn() { # file x0 y0 x1 y1 label
	"$venue" font learn --font "$font" -- "$screens/$1" "$2" "$3" "$4" "$5" "$6"
}
# One band: file, the top row of its gain text, of its Q text and of its
# frequency text, then the three values.
band() {
	learn "$1" 548 $(($2 - 4)) 592 $(($2 + 10)) "$5"
	learn "$1" 508 $(($3 - 4)) 551 $(($3 + 10)) "$6"
	learn "$1" 548 $(($4 - 4)) 592 $(($4 + 10)) "$7"
}
frame() { # file, then gain, Q, frequency for Hi, Hi Mid, Lo Mid, Lo, then the HPF
	band "$1" 102 136 175 "$2" "$3" "$4"
	band "$1" 201 236 268 "$5" "$6" "$7"
	band "$1" 294 329 361 "$8" "$9" "${10}"
	band "$1" 387 421 460 "${11}" "${12}" "${13}"
	learn "$1" 108 454 148 468 "${14}"
}

frame inputs.png "-0.6 dB" 0.64 "20.00 kHz" "+0.2 dB" 1.67 "3.[48] kHz" "-0.6 dB" "[4.]90" "412 Hz" "-1.1 dB" 0.81 "782 Hz" "500 Hz"
frame eq/a.png "+0.4 dB" 0.85 "5.81 kHz" "-0.2 dB" 2.20 "2.81 kHz" "+0.2 dB" 1.70 "606 Hz" "0.0 dB" 2.95 "175 Hz" "171 Hz"
frame eq/b.png "0.0 dB" 0.73 "8.89 kHz" "0.0 dB" 0.87 "3.96 kHz" "-2.2 dB" 0.99 "889 Hz" "+3.3 dB" "1.[49]" "2[47] Hz" "90 Hz"
frame eq/gain13.png "+13.2 dB" 10.00 "8.89 kHz" "0.0 dB" 0.87 "3.96 kHz" "-2.2 dB" 0.99 "889 Hz" "+3.3 dB" "1.[49]" "2[47] Hz" "90 Hz"
frame eq/gain15.png "+15.0 dB" 10.00 "11.25 kHz" "0.0 dB" 0.87 "3.96 kHz" "-2.2 dB" 0.99 "889 Hz" "+3.3 dB" "1.[49]" "200 Hz" "90 Hz"
learn eq/q402.png 508 132 551 146 "[4.]02"
learn eq/q091.png 508 132 551 146 0.91
learn eq/q010.png 508 132 551 146 0.10
learn eq/gain-18.png 548 98 592 112 "-18.0 dB"
learn eq/gain18.png 548 98 592 112 "+18.0 dB"

# The Input block (spec 48, captured 2026-12-30): gain, Right Offset and
# delay, which the console shows in feet ("282.5 f").
learn input/base.png 108 282 148 296 "+33.8 dB"
learn input/gain-max.png 108 282 148 296 "+60.0 dB"
learn input/st-base.png 143 264 183 278 "+1.0 dB"
learn input/st-offset-minus.png 108 331 148 345 "-6.0 dB"
learn input/base.png 108 390 148 404 "0.0 f"
learn input/delay-off-set.png 108 390 148 404 "10.0 f"
learn input/delay-max.png 108 390 148 404 "282.5 f"

# The pan box under the Pan knob ("<0>", "<100", "100>") and, on a
# stereo channel, the balance and width boxes ("Mono", "Stereo",
# "RvrStr", "+50").
learn input/base.png 220 463 258 477 "<0>"
learn input/pan-left.png 220 463 258 477 "<100"
learn input/pan-right.png 220 463 258 477 "100>"
learn input/st-base.png 196 463 236 477 "<0>"
learn input/st-width-mono.png 246 463 283 477 "Mono"
learn input/st-width-stereo.png 246 463 283 477 "S[te][re]o"
learn input/st-width-rwr-stereo.png 246 463 283 477 "Rv[rS][tr]"
learn input/st-width-50.png 246 463 283 477 "+50"
