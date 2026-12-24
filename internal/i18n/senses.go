package i18n

// Words this app means differently from the shared catalog's plain entry. The
// part after the \u0004 names the sense; it is never shown.
var senses = map[string]string{
	"Down":     "Down\u0004state",
	"Download": "Download\u0004step",
	"Home":     "Home\u0004page",
	"Image":    "Image\u0004container",
	"Images":   "Images\u0004container",
	"Look":     "Look\u0004open",
	"Mount":    "Mount\u0004volume",
	"Move":     "Move\u0004cursor",
	"Release":  "Release\u0004version",
	"Remote":   "Remote\u0004host",
	"Start":    "Start\u0004run",
	"Up":       "Up\u0004state",
	"Volume":   "Volume\u0004storage",
	"Watch":    "Watch\u0004screen",
}
