// Package semesters numbers academic semesters: a semester is 2*year
// (spring, "VT") or 2*year+1 (fall, "HT"), which sorts correctly as a
// plain integer. The frontend's semesters.ts does the same. Used by
// internal/medals, whose rules count semesters volunteered.
package semesters

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

type Semester int32

func FromYearAndTerm(year int, term string) Semester {
	s := Semester(year * 2)
	if term == "HT" {
		s++
	}
	return s
}

func Year(s Semester) int { return int(s) / 2 }

func isSpring(s Semester) bool { return s%2 == 0 }

func Term(s Semester) string {
	if isSpring(s) {
		return "VT"
	}
	return "HT"
}

// StartDate is when a semester starts: VT on 1 January, HT on 1 July, in
// the server's local time.
func StartDate(s Semester) time.Time {
	month := time.January
	if !isSpring(s) {
		month = time.July
	}
	return time.Date(Year(s), month, 1, 0, 0, 0, 0, time.Local)
}

// EndDate is when a semester ends (exclusive): VT on 1 July, HT on 1
// January the following year.
func EndDate(s Semester) time.Time {
	if isSpring(s) {
		return time.Date(Year(s), time.July, 1, 0, 0, 0, 0, time.Local)
	}
	return time.Date(Year(s)+1, time.January, 1, 0, 0, 0, 0, time.Local)
}

// FromDate is the semester a date is in: HT from July on.
func FromDate(t time.Time) Semester {
	s := Semester(t.Year() * 2)
	if t.Month() >= time.July {
		s++
	}
	return s
}

func Range(start, end Semester) []Semester {
	if end < start {
		return nil
	}
	out := make([]Semester, 0, end-start+1)
	for s := start; s <= end; s++ {
		out = append(out, s)
	}
	return out
}

// Covered is every semester between the two dates' semesters, inclusive.
func Covered(start, end time.Time) []Semester {
	return Range(FromDate(start), FromDate(end))
}

func String(s Semester) string {
	return fmt.Sprintf("%s %d", Term(s), Year(s))
}

var pattern = regexp.MustCompile(`^(VT|HT) (\d{4})$`)

func Parse(s string) (Semester, error) {
	m := pattern.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("invalid semester %q", s)
	}
	year, err := strconv.Atoi(m[2])
	if err != nil {
		return 0, fmt.Errorf("invalid semester %q", s)
	}
	return FromYearAndTerm(year, m[1]), nil
}
