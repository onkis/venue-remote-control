package console

import (
	"strings"
	"testing"
)

func TestLatestDated(t *testing.T) {
	tests := []struct {
		name  string
		shows []string
		want  string
	}{
		{"newest by date, not list order",
			[]string{"Baseline 10.16.26", "Baseline 10.18.26", "Baseline 6.5.25", "Baseline 6.8.25", "Member Meeting"},
			"Baseline 10.18.26"},
		{"year beats month",
			[]string{"Baseline 12.30.25", "Baseline 1.4.26"},
			"Baseline 1.4.26"},
		{"day compared numerically, not as text",
			[]string{"Baseline 10.9.26", "Baseline 10.10.26"},
			"Baseline 10.10.26"},
		{"ignores names without a valid date",
			[]string{"Baseline 10.16.26", "Baseline draft", "Baseline 13.40.26", "Baseline 10.1?.26"},
			"Baseline 10.16.26"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LatestDated(tt.shows, "Baseline")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("LatestDated = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLatestDatedWithNoDatedShow(t *testing.T) {
	_, err := LatestDated([]string{"Member Meeting", "Baseline draft"}, "Baseline")
	if err == nil || !strings.Contains(err.Error(), "Baseline") {
		t.Fatalf("err = %v, want error naming the prefix", err)
	}
}

func TestLatestDatedRejectsSameDateTwice(t *testing.T) {
	// "Baseline 10.18.26" and "Baseline 10.18.26 " would be a guess.
	_, err := LatestDated([]string{"Baseline 10.18.26", "Baseline 10.18.2026"}, "Baseline")
	if err == nil {
		t.Fatal("two shows with the newest date were accepted")
	}
}
