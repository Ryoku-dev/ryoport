// Package format turns numbers and times into the short words the window
// shows: sizes, rates, durations and how long ago something happened.
package format

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"
)

var units = [...]string{"B", "KB", "MB", "GB", "TB", "PB"}

// Bytes uses powers of 1024 with the labels people read on disks and RAM.
func Bytes(n int64) string {
	if n < 0 {
		n = 0
	}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return number(v, i) + " " + units[i]
}

func Rate(bytesPerSecond float64) string {
	if bytesPerSecond < 0 || math.IsNaN(bytesPerSecond) {
		bytesPerSecond = 0
	}
	return Bytes(int64(bytesPerSecond)) + "/s"
}

// Progress reads "1.4 of 2.3 GB", naming the unit once.
func Progress(done, total int64) string {
	if total <= 0 {
		return Bytes(done)
	}
	t := float64(total)
	i := 0
	for t >= 1024 && i < len(units)-1 {
		t /= 1024
		i++
	}
	d := float64(done) / math.Pow(1024, float64(i))
	if done > 0 && d < .1 {
		return i18n.Tf("%s of %s", Bytes(done), Bytes(total)) // not "0 of 80 GB"
	}
	return i18n.Tf("%s of %s", number(d, i), number(t, i)+" "+units[i])
}

// ParseSize reads a size as machines are configured with it: "8G", "512 MiB",
// or a bare number of megabytes. It is 0 when it is not a size.
func ParseSize(value string) int64 {
	value = strings.TrimSpace(strings.ToUpper(value))
	digits := strings.TrimRight(value, "KMGTIB ")
	scale := int64(1) << 20
	switch unit := strings.TrimSpace(value[len(digits):]); {
	case strings.HasPrefix(unit, "T"):
		scale = 1 << 40
	case strings.HasPrefix(unit, "G"):
		scale = 1 << 30
	case strings.HasPrefix(unit, "K"):
		scale = 1 << 10
	}
	n, err := strconv.ParseFloat(digits, 64)
	if err != nil || n < 0 {
		return 0
	}
	return int64(n * float64(scale))
}

func number(v float64, unit int) string {
	if unit == 0 || v >= 100 {
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	}
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

func Percent(frac float64) string {
	if math.IsNaN(frac) {
		return "0%"
	}
	return strconv.Itoa(int(math.Round(max(0, min(1, frac))*100))) + "%"
}

// Duration is for lengths: "40 s", "3 min", "2 h 5 min", "12 days".
func Duration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return i18n.Tf("%d s", int(d.Round(time.Second)/time.Second))
	case d < time.Hour:
		return i18n.Tf("%d min", int(d.Round(time.Minute)/time.Minute))
	case d < 24*time.Hour:
		h := int(d / time.Hour)
		m := int((d % time.Hour).Round(time.Minute) / time.Minute)
		if m == 60 {
			h, m = h+1, 0
		}
		if m == 0 {
			return i18n.Tf("%d h", h)
		}
		return i18n.Tf("%d h %d min", h, m)
	}
	days := int(d / (24 * time.Hour))
	if days == 1 {
		return i18n.T("1 day")
	}
	return i18n.Tf("%d days", days)
}

// Left is for what remains: "about 3 min left", "less than a minute left".
func Left(d time.Duration) string {
	if d < time.Minute {
		return i18n.T("less than a minute left")
	}
	return i18n.Tf("about %s left", Duration(d))
}

// Ago reads "just now", "2 min ago", "yesterday", or a date past a week.
func Ago(t, now time.Time) string {
	if t.IsZero() {
		return i18n.T("never")
	}
	d := now.Sub(t)
	switch {
	case d < 10*time.Second:
		return i18n.T("just now")
	case d < time.Minute:
		return i18n.Tf("%d s ago", int(d/time.Second))
	case d < time.Hour:
		return i18n.Tf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return i18n.Tf("%d h ago", int(d/time.Hour))
	}
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.AddDate(0, 0, -1).Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return i18n.T("yesterday")
	}
	if d < 7*24*time.Hour {
		return weekday(t.Weekday())
	}
	if t.Year() == now.Year() {
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}

func Latency(ms int) string {
	if ms < 1 {
		return "<1 ms"
	}
	return strconv.Itoa(ms) + " ms"
}

func weekday(d time.Weekday) string {
	return [...]string{i18n.T("Sunday"), i18n.T("Monday"), i18n.T("Tuesday"), i18n.T("Wednesday"), i18n.T("Thursday"), i18n.T("Friday"), i18n.T("Saturday")}[d]
}
