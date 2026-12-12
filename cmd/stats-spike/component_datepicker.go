package main

import (
	"time"
)

// The one calendar that chooses dates (aria.fm-wl67.18), after the Dates
// frame the owner approved on 2026-12-11: the month and the squares of the
// Overview's "Each day" card, Monday first, every square as tall as a
// finger with its date on it. It opens under the control that asked for it
// and closes on a choice, on Escape, or on a press outside. Days that have
// not happened, and days before the first play, cannot be chosen.
//
// It chooses one day, with a click, or a period: the first day chosen
// starts it and the second ends it, a third starts over, and Show hands
// the two back.

// dayStart and dayEnd are the instants a day begins and the next one does,
// unix milliseconds.
func dayStart(day time.Time) int64 {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location()).UnixMilli()
}

func dayEnd(day time.Time) int64 {
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, day.Location()).UnixMilli()
}

// dayWords names a day: "Dec 5", with its year when that is not this one.
func dayWords(day, today time.Time) string {
	if day.Year() != today.Year() {
		return day.Format("Jan 2, 2006")
	}
	return day.Format("Jan 2")
}

// periodWords names a period by its two days, "Dec 2 – Dec 9", and one
// day by itself.
func periodWords(from, to, today time.Time) string {
	if from.Equal(to) {
		return dayWords(from, today)
	}
	return dayWords(from, today) + " – " + dayWords(to, today)
}
