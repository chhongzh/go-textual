package pycompat

// files.go is a faithful Go port of textual/_files.py.

import (
	"fmt"
	"strings"
	"time"
)

// GenerateDatetimeFilename generates a filename which includes the current
// date and time (Python's generate_datetime_filename).
//
// Useful for ensuring a degree of uniqueness when saving files.
//
//   - prefix is attached to the start of the filename, before the timestamp.
//   - suffix is attached to the end of the filename, after the timestamp. It
//     should include the file extension.
//   - datetimeFormat is the strftime-style format of the datetime to include
//     in the filename. If empty, the ISO format is used.
//
// Characters reserved in filenames (' <>:"/\|?*.') are replaced with "_".
func GenerateDatetimeFilename(prefix, suffix, datetimeFormat string) string {
	return GenerateDatetimeFilenameAt(time.Now(), prefix, suffix, datetimeFormat)
}

// GenerateDatetimeFilenameAt is GenerateDatetimeFilename with an explicit
// time, for testing.
func GenerateDatetimeFilenameAt(now time.Time, prefix, suffix, datetimeFormat string) string {
	var dt string
	if datetimeFormat == "" {
		dt = pyDatetimeIsoformat(now)
	} else {
		dt = PyStrftime(now, datetimeFormat)
	}
	fileStem := prefix + " " + dt
	const reserved = ` <>:"/\|?*.`
	var builder strings.Builder
	builder.Grow(len(fileStem) + len(suffix))
	for _, r := range fileStem {
		if strings.ContainsRune(reserved, r) {
			builder.WriteByte('_')
		} else {
			builder.WriteRune(r)
		}
	}
	builder.WriteString(suffix)
	return builder.String()
}

// pyDatetimeIsoformat formats a time like Python's datetime.isoformat():
// "YYYY-MM-DDTHH:MM:SS" with ".ffffff" microseconds appended when non-zero.
func pyDatetimeIsoformat(t time.Time) string {
	microseconds := t.Nanosecond() / 1000
	base := t.Format("2006-01-02T15:04:05")
	if microseconds != 0 {
		return fmt.Sprintf("%s.%06d", base, microseconds)
	}
	return base
}

var (
	pyWeekdayAbbrev = [...]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	pyWeekdayFull   = [...]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	pyMonthAbbrev   = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	pyMonthFull     = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
)

// pyStrftime formats t using Python's datetime.strftime directives (C locale).
// Unknown directives are copied through unchanged.
func PyStrftime(t time.Time, format string) string {
	var builder strings.Builder
	runes := []rune(format)
	for index := 0; index < len(runes); index++ {
		r := runes[index]
		if r != '%' || index+1 >= len(runes) {
			builder.WriteRune(r)
			continue
		}
		index++
		directive := runes[index]
		noPad := false
		if directive == '-' && index+1 < len(runes) {
			noPad = true
			index++
			directive = runes[index]
		}
		switch directive {
		case '%':
			builder.WriteByte('%')
		case 'Y':
			builder.WriteString(fmt.Sprintf("%04d", t.Year()))
		case 'y':
			builder.WriteString(fmt.Sprintf("%02d", t.Year()%100))
		case 'C':
			builder.WriteString(fmt.Sprintf("%02d", t.Year()/100))
		case 'm':
			builder.WriteString(PyPadNumber(int(t.Month()), 2, noPad, '0'))
		case 'd':
			builder.WriteString(PyPadNumber(t.Day(), 2, noPad, '0'))
		case 'e':
			builder.WriteString(PyPadNumber(t.Day(), 2, noPad, ' '))
		case 'H':
			builder.WriteString(PyPadNumber(t.Hour(), 2, noPad, '0'))
		case 'I':
			hour := t.Hour() % 12
			if hour == 0 {
				hour = 12
			}
			builder.WriteString(PyPadNumber(hour, 2, noPad, '0'))
		case 'M':
			builder.WriteString(PyPadNumber(t.Minute(), 2, noPad, '0'))
		case 'S':
			builder.WriteString(PyPadNumber(t.Second(), 2, noPad, '0'))
		case 'f':
			builder.WriteString(fmt.Sprintf("%06d", t.Nanosecond()/1000))
		case 'p':
			if t.Hour() < 12 {
				builder.WriteString("AM")
			} else {
				builder.WriteString("PM")
			}
		case 'j':
			builder.WriteString(fmt.Sprintf("%03d", t.YearDay()))
		case 'a':
			builder.WriteString(pyWeekdayAbbrev[(int(t.Weekday())+6)%7])
		case 'A':
			builder.WriteString(pyWeekdayFull[(int(t.Weekday())+6)%7])
		case 'w':
			builder.WriteString(fmt.Sprintf("%d", int(t.Weekday())))
		case 'u':
			builder.WriteString(fmt.Sprintf("%d", (int(t.Weekday())+6)%7+1))
		case 'b', 'h':
			builder.WriteString(pyMonthAbbrev[int(t.Month())-1])
		case 'B':
			builder.WriteString(pyMonthFull[int(t.Month())-1])
		case 'z':
			_, offset := t.Zone()
			if offset == 0 {
				builder.WriteString("+0000")
			} else {
				sign := '+'
				if offset < 0 {
					sign = '-'
					offset = -offset
				}
				builder.WriteString(fmt.Sprintf("%c%02d%02d", sign, offset/3600, (offset%3600)/60))
			}
		case 'Z':
			name, _ := t.Zone()
			builder.WriteString(name)
		case 'x':
			builder.WriteString(fmt.Sprintf("%02d/%02d/%02d", int(t.Month()), t.Day(), t.Year()%100))
		case 'X':
			builder.WriteString(fmt.Sprintf("%02d:%02d:%02d", t.Hour(), t.Minute(), t.Second()))
		case 'c':
			builder.WriteString(fmt.Sprintf("%s %s %2d %02d:%02d:%02d %04d",
				pyWeekdayAbbrev[(int(t.Weekday())+6)%7], pyMonthAbbrev[int(t.Month())-1],
				t.Day(), t.Hour(), t.Minute(), t.Second(), t.Year()))
		default:
			builder.WriteByte('%')
			if noPad {
				builder.WriteByte('-')
			}
			builder.WriteRune(directive)
		}
	}
	return builder.String()
}

func PyPadNumber(value int, width int, noPad bool, pad byte) string {
	if noPad {
		return fmt.Sprintf("%d", value)
	}
	if pad == ' ' {
		return fmt.Sprintf("%*d", width, value)
	}
	return fmt.Sprintf("%0*d", width, value)
}
