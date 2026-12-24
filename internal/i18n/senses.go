package i18n

// Words this app means differently from the shared catalog's plain entry. The
// part after the \u0004 names the sense; it is never shown.
var senses = map[string]string{
	"Down":     "Down\u0004state",
	"Download": "Download\u0004step",
	"Look":     "Look\u0004open",
	"Mount":    "Mount\u0004volume",
	"Release":  "Release\u0004version",
	"Start":    "Start\u0004run",
	"Up":       "Up\u0004state",
	"Watch":    "Watch\u0004screen",
}
