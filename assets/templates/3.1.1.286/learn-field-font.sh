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

# The Comp/Lim and Exp/Gate blocks and the C/L side-chain (specs 49
# and 50, captured 2026-12-30). A processor that is out shows its
# fields dimmer; the glyphs are the same.
THR="684 303 722 317"; ATT="772 303 810 317"; REL="860 303 898 317"
RAT="650 353 688 367"; KNEE="738 353 776 367"; GAIN="826 353 866 367"
GTHR="684 413 722 427"; GATT="772 413 810 427"; GREL="860 413 898 427"
GRAT="650 463 688 477"; GHOLD="738 463 776 477"; GRNG="826 463 866 477"
LPF="973 271 1011 285"; HPF="939 329 979 343"
dyn() { learn "dyn/$1" $2 $3 $4 $5 "$6"; }
dyn comp-in.png $THR "-5.1 dB"; dyn comp-in.png $ATT "5.00 ms"; dyn comp-in.png $REL "500 ms"
dyn comp-in.png $RAT "2.50:1"; dyn comp-in.png $KNEE "30"; dyn comp-in.png $GAIN "+0.9 dB"
dyn thresh-min.png $THR "-[40].0 dB"; dyn thresh-max.png $THR "+20.0 dB"
dyn attack-min.png $ATT "100 us"; dyn attack-max.png $ATT "200 ms"
dyn release-min.png $REL "10.0 ms"; dyn release-max.png $REL "[4.]00 s"
dyn ratio-min.png $RAT "1.25:1"; dyn ratio-max.png $RAT "100:1"; dyn ratio-4.png $RAT "[4:]1"
dyn knee-min.png $KNEE "0"; dyn knee-max.png $KNEE "100"
dyn gain-min.png $GAIN "-[40].0 dB"; dyn gain-max.png $GAIN "+20.0 dB"
dyn base.png $THR "-5.1 dB"; dyn base.png $ATT "5.00 ms"; dyn base.png $REL "500 ms"
dyn base.png $RAT "2.50:1"; dyn base.png $KNEE "30"; dyn base.png $GAIN "+0.9 dB"
dyn base.png $GTHR "-[48].4 dB"; dyn base.png $GATT "41.0 us"; dyn base.png $GREL "774 ms"
dyn base.png $GRAT "[4.][48]:1"; dyn base.png $GHOLD "2.00 s"; dyn base.png $GRNG "-28.5 dB"
dyn base.png $LPF "20.00 kHz"; dyn base.png $HPF "10 Hz"
dyn lpf-in.png $LPF "20.00 kHz"; dyn lpf-max.png $LPF "10 Hz"; dyn hpf-max.png $HPF "20.00 kHz"
dyn st-ch28.png $THR "-8.5 dB"; dyn st-ch28.png $ATT "10.0 ms"; dyn st-ch28.png $REL "250 ms"
dyn st-ch28.png $RAT "79.1:1"; dyn st-ch28.png $KNEE "100"; dyn st-ch28.png $GAIN "0.0 dB"
dyn st-ch28.png $GTHR "-[42].7 dB"; dyn st-ch28.png $GATT "1.00 ms"; dyn st-ch28.png $GREL "612 ms"
dyn st-ch28.png $GRAT "100:1"; dyn st-ch28.png $GHOLD "165 ms"; dyn st-ch28.png $GRNG "-20.0 dB"

# A 4 touches the digit after it (but not a 1): every pair, from the
# knee field (2026-12-30). Without them 43 read as 48.
for v in 40 42 43 44 45 46 47 49; do dyn knee-$v.png $KNEE "[$v]"; done

# The direct out level on the Patchbay page's channel strip (spec 51).
LEVEL="108 626 149 640"
learn patchbay/min.png $LEVEL "-INF"
