#!/bin/sh
# Rebuilds font-name.json, the font of the selected channel's name box,
# from reference screenshots whose names are known.
# Run from the repo root: sh assets/templates/3.1.1.286/learn-name-font.sh
#
# The font is incomplete: it knows only the letters in these names.
# To add more, capture a screen with the name showing and add a line.
set -e
dir=assets/templates/3.1.1.286
screens=testdata/screens/3.1.1.286
font=$dir/font-name.json
venue=${VENUE:-bin/venue}
rm -f "$font"

learn() { # file label
	"$venue" font learn --font "$font" "$screens/$1" 12 64 276 98 "$2"
}

learn filing.png "Vox 1"
learn first.png "Acoustic"
learn inputs-ch28-box-entered.png "Ipod"
learn inputs.png "Hat"
learn outputs.png "Strings"
learn name-aco2.png "Aco2"
learn name-ch25.png "Ch 25"
learn name-subs.png "Subs"
learn name-ipod.png "ipod"
learn name-vox.png "vox"
learn name-guitar.png "Guitar"
