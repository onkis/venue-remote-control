package console

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var datedName = regexp.MustCompile(`^(.*) (\d{1,2})\.(\d{1,2})\.(\d{2}|\d{4})$`)

// LatestDated returns the show named "<prefix> M.D.YY" (or M.D.YYYY) with
// the newest date, the convention used for weekly baselines
// ("Baseline 10.18.26"). Names without a valid date are ignored. Two
// shows with the newest date are an error rather than a guess.
func LatestDated(shows []string, prefix string) (string, error) {
	var best string
	var bestDate time.Time
	tie := false
	for _, name := range shows {
		d, ok := parseDated(name, prefix)
		if !ok {
			continue
		}
		switch {
		case best == "" || d.After(bestDate):
			best, bestDate, tie = name, d, false
		case d.Equal(bestDate):
			tie = true
		}
	}
	if best == "" {
		return "", fmt.Errorf("no show named %q followed by a date (M.D.YY)", prefix)
	}
	if tie {
		return "", fmt.Errorf("more than one %q show is dated %s", prefix, bestDate.Format("1.2.06"))
	}
	return best, nil
}

func parseDated(name, prefix string) (time.Time, bool) {
	m := datedName.FindStringSubmatch(name)
	if m == nil || !strings.EqualFold(m[1], prefix) {
		return time.Time{}, false
	}
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	year, _ := strconv.Atoi(m[4])
	if year < 100 {
		year += 2000
	}
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if d.Month() != time.Month(month) || d.Day() != day {
		return time.Time{}, false // e.g. 13.40.26
	}
	return d, true
}
