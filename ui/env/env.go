// Package env is what every page gets for a frame: the theme, the snapshot,
// the actions, and where in the window the user is.
package env

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Class is the window's layout class; structure changes between classes,
// never by stretching.
type Class int

const (
	Compact Class = iota
	Medium
	Expanded
)

func ClassFor(width unit.Dp) Class {
	switch {
	case width >= 1280:
		return Expanded
	case width >= 760:
		return Medium
	}
	return Compact
}

type DraftKind string

const (
	DraftNone        DraftKind = ""
	DraftServer      DraftKind = "server"
	DraftConsole     DraftKind = "console"
	DraftImport      DraftKind = "import"
	DraftInstant     DraftKind = "instant"
	DraftPassthrough DraftKind = "passthrough"
	DraftSpawn       DraftKind = "spawn"
	// DraftRun sends one command to the servers chosen, and shows what each
	// of them answers.
	DraftRun DraftKind = "run"
	// DraftContainer makes a container out of an image.
	DraftContainer DraftKind = "container"
)

// Draft is a form shown in the detail pane in place of a resource. Target is
// the resource being edited, empty for a new one; Seed prefills the form (an
// OS slug, a template name).
type Draft struct {
	Kind   DraftKind
	Target model.ID
	Seed   string
	// Targets are the aliases a command goes to, one a line: a Draft stays
	// comparable that way.
	Targets string
	// Title names a page that shows what the command in Seed answered and
	// nothing else, and Follow is the command that keeps reading it.
	Title, Follow string
}

// Confirm is a destructive action waiting for an answer. When TypeToConfirm
// is set the action stays disabled until that text is typed.
type Confirm struct {
	Title         string
	Body          string
	Action        string
	TypeToConfirm string
	// Safe is a question about something nothing is lost by.
	Safe bool
	Run  func()
}

// Section is the section a draft opens in: servers and consoles under
// Servers, every machine flow under Machines.
func (d DraftKind) Section() store.Page {
	switch d {
	case DraftServer, DraftConsole, DraftRun:
		return store.PageServers
	case DraftContainer:
		return store.PageContainers
	}
	return store.PageMachines
}

// Nav is where the user is. Pages change it; the shell lays the window out
// from it and reports it to the store.
type Nav struct {
	Page store.Page
	// Selected is the resource open in the current section's work pane. It
	// is empty on every other page, so pollers never watch a resource the
	// window does not show.
	Selected model.ID
	Draft    Draft
	Palette  bool
	// Typing is what the open bar holds, and Query what the list on screen
	// stays narrowed to once the bar closed. Found is what that list made of
	// them when it was last drawn.
	Typing, Query string
	Found         Found
	Confirm       *Confirm
	Prompt        *Prompt
	Menu          *Menu
	// Help is the sheet of keys.
	Help bool

	// Cursor is the current row of the list on screen: the arrow keys move
	// it and the letter keys act on it. Rows are the list's rows in order, as
	// it last drew them, and Marked are the ones chosen together.
	Cursor model.ID
	Rows   []model.ID
	Marked map[model.ID]bool

	// past is where the reader was before, newest last.
	past               []place
	draftFrom          place
	tabs               map[model.Kind]string
	shown              model.ID
	focusSearch        bool
	system             string
	focusPassword      bool
	focusTunnel        bool
	draftFromCatalogue bool
	copied             [2]string
	reveal             bool
	scroll             float32
	opened             model.ID
	from               image.Rectangle
}

// Found is how many of the All rows on screen the bar's words find. All is 0
// on a page without a list.
type Found struct {
	Shown, All int
	// What names the rows, as in "Search servers".
	What string
}

// Find opens the bar, with what the list is narrowed to there to change.
func (n *Nav) Find() {
	if !n.Palette {
		n.Palette, n.Typing, n.Query = true, n.Query, ""
	}
}

// Words are what the list on screen is narrowed to now.
func (n *Nav) Words() string {
	if n.Palette {
		return n.Typing
	}
	return n.Query
}

// Sift says which rows the list shows: those found finds for the bar's words.
// While somebody types what no row holds, such as an act or the name of
// something elsewhere, the list stays whole.
func Sift[T any](n *Nav, what string, found func(words string) []T) []T {
	words, all := n.Words(), found("")
	rows := all
	if words != "" {
		rows = found(words)
	}
	n.Found = Found{Shown: len(rows), All: len(all), What: what}
	if n.Palette && len(rows) == 0 {
		return all
	}
	return rows
}

// Settle comes before a frame: words that found something in the list stay
// when the bar closed over them.
func (n *Nav) Settle() {
	if !n.Palette && n.Typing != "" {
		if n.Found.Shown > 0 && n.Query == "" {
			n.Query = n.Typing
		}
		n.Typing = ""
	}
	n.Found = Found{}
}

// Narrow goes to page p with its list narrowed to query.
func (n *Nav) Narrow(p store.Page, query string) {
	n.Go(p)
	n.Query = query
}

// place is a page and what is open in it.
type place struct {
	page     store.Page
	selected model.ID
}

const pastMost = 50

// leave remembers where the reader is, for Return.
func (n *Nav) leave() {
	here := place{n.Page, n.Selected}
	if len(n.past) > 0 && n.past[len(n.past)-1] == here {
		return
	}
	n.past = append(n.past, here)
	if len(n.past) > pastMost {
		n.past = n.past[1:]
	}
}

// Return goes to where the reader was before, whatever level that is.
func (n *Nav) Return() bool {
	for len(n.past) > 0 {
		last := n.past[len(n.past)-1]
		n.past = n.past[:len(n.past)-1]
		if last == (place{n.Page, n.Selected}) {
			continue
		}
		past := n.past
		n.enter(last.page)
		n.Selected, n.Cursor, n.past = last.selected, last.selected, past
		return true
	}
	return false
}

// enter moves to page p with nothing open in it. It closes the palette and
// any draft.
func (n *Nav) enter(p store.Page) {
	n.leave()
	n.Page = p
	n.Selected = ""
	n.Cursor = ""
	n.Rows, n.Marked = nil, nil
	n.Draft = Draft{}
	n.draftFromCatalogue = false
	n.Palette, n.Help, n.Menu = false, false, nil
	n.Typing, n.Query = "", ""
}

// Go changes page. Going to the section already shown returns it to its
// overview, so its destination is also the way back to the top.
func (n *Nav) Go(p store.Page) {
	if p == n.Page && p.Section() {
		if n.Selected == "" && n.Draft.Kind == DraftNone {
			n.Query = ""
		}
		n.Clear()
		n.Palette, n.Typing = false, ""
		return
	}
	n.enter(p)
}

// Home returns to the view from above.
func (n *Nav) Home() { n.Go(store.PageHome) }

// AskPassword selects a server and asks its view to focus the password field.
func (n *Nav) AskPassword(id model.ID) {
	n.Select(id)
	n.focusPassword = true
}

// FocusTunnel asks the tunnel form to focus its first field.
func (n *Nav) FocusTunnel() { n.focusTunnel = true }

// TakeFocusTunnel reports and clears that.
func (n *Nav) TakeFocusTunnel() bool {
	f := n.focusTunnel
	n.focusTunnel = false
	return f
}

// TakeFocusPassword reports and clears a pending password-field focus.
func (n *Nav) TakeFocusPassword() bool {
	f := n.focusPassword
	n.focusPassword = false
	return f
}

// Select opens a resource in its section's work pane, closing any draft.
func (n *Nav) Select(id model.ID) {
	if page := store.PageFor(id.Kind()); page != n.Page {
		n.enter(page)
	} else {
		n.leave()
		n.Draft, n.draftFromCatalogue, n.Palette = Draft{}, false, false
	}
	// another thing opens on its overview, which says how it is
	if n.shown != id {
		delete(n.tabs, id.Kind())
		n.shown = id
	}
	n.Selected, n.Cursor, n.Marked, n.from = id, id, nil, image.Rectangle{}
}

// SelectFrom is Select for something that was on screen at place in the
// window, so its page can grow out of there.
func (n *Nav) SelectFrom(id model.ID, at image.Rectangle) {
	n.Select(id)
	n.GrowFrom(at)
}

// GrowFrom says where in the window the open resource was a moment ago.
func (n *Nav) GrowFrom(at image.Rectangle) { n.from = at }

// TakeFrom reports and clears where the open resource grows from.
func (n *Nav) TakeFrom() image.Rectangle {
	from := n.from
	n.from = image.Rectangle{}
	return from
}

// Clear closes what the section has open, back to its full list.
func (n *Nav) Clear() {
	n.leave()
	n.Selected = ""
	n.Draft = Draft{}
	n.draftFromCatalogue = false
}

// Shows reports whether the work pane is showing resource id, so the list
// marks a row as where you are only while its detail is actually open.
func (n *Nav) Shows(id model.ID) bool {
	return id != "" && id == n.Selected && n.Page.Section() && n.Draft == (Draft{})
}

// Open shows a draft in the work pane of the section it belongs to.
func (n *Nav) Open(d Draft) {
	from := place{n.Page, n.Selected}
	if n.Draft.Kind == DraftRun {
		from = n.draftFrom
	}
	n.enter(d.Kind.Section())
	n.Draft, n.draftFrom = d, from
}

// OpenFromCatalogue remembers where to return if the user leaves the draft.
func (n *Nav) OpenFromCatalogue(d Draft) {
	n.Open(d)
	n.draftFromCatalogue = true
}

func (n *Nav) CloseDraft() {
	if n.draftFromCatalogue {
		n.enter(store.PageCreate)
		return
	}
	// a log or a command is a look aside: closing it goes back to what one had
	// open
	if from := n.draftFrom; n.Draft.Kind == DraftRun && from.page != "" {
		n.enter(from.page)
		n.Selected, n.Cursor = from.selected, from.selected
	}
	n.Draft = Draft{}
}

// Back undoes one level: an overlay, a draft, the catalogue (back to
// Machines), Activity or Settings (back Home), then the detail pane, which
// leaves the section's overview (or, on a compact window, its list). It
// reports false when there was nothing to go back from.
func (n *Nav) Back() bool {
	switch {
	case n.Confirm != nil:
		n.Confirm = nil
	case n.Prompt != nil:
		n.Prompt = nil
	case n.Menu != nil:
		n.Menu = nil
	case n.Help:
		n.Help = false
	case n.Palette:
		n.Palette, n.Typing = false, ""
	case n.Draft.Kind != DraftNone:
		n.CloseDraft()
	case n.Page == store.PageCreate:
		n.enter(store.PageMachines)
	case n.Query != "" && n.Selected == "" && len(n.Marked) == 0:
		n.Query = ""
	case n.Page == store.PageActivity || n.Page == store.PageSettings:
		n.enter(store.PageHome)
	case len(n.Marked) > 0:
		n.Marked = nil
	case n.Selected != "":
		// what a server runs may have been opened from the server's page
		if len(n.past) > 0 && n.past[len(n.past)-1].selected == model.NewID(model.KindServer, n.Selected.Host()) {
			return n.Return()
		}
		n.leave()
		n.Selected = ""
	default:
		return false
	}
	return true
}

// EngineTab keys the open tab of the Containers list beside those of the
// resource pages.
const EngineTab model.Kind = "engine"

func (n *Nav) Tab(k model.Kind) string { return n.tabs[k] }

func (n *Nav) SetTab(k model.Kind, tab string) {
	if n.tabs == nil {
		n.tabs = make(map[model.Kind]string)
	}
	n.tabs[k] = tab
}

func (n *Nav) Ask(c Confirm) { n.Confirm = &c }

// FocusSearch asks the page to focus its own search field on the next frame:
// a log's, or the catalogue's.
func (n *Nav) FocusSearch() { n.focusSearch = true }

// ReadingLog reports a log in front of the reader, which is then what a
// search is for.
func (n *Nav) ReadingLog() bool {
	if n.Draft.Kind != DraftNone {
		return n.Draft.Kind == DraftRun && n.Draft.Title != ""
	}
	kind := n.Selected.Kind()
	return (kind == model.KindContainer || kind == model.KindProject) && n.Tab(kind) == "Logs"
}

func (n *Nav) TakeFocusSearch() bool {
	f := n.focusSearch
	n.focusSearch = false
	return f
}

// Create opens the catalogue with a system chosen.
func (n *Nav) Create(system string) {
	n.Go(store.PageCreate)
	n.system = system
}

// TakeSystem is the system the catalogue was opened for, once.
func (n *Nav) TakeSystem() string {
	system := n.system
	n.system = ""
	return system
}

// Files opens the system file chooser. done runs on the UI goroutine.
type Files interface {
	ChooseFile(extensions []string, done func(path string, err error))
}

type Env struct {
	Th *theme.Theme
	// Desktop is set while Ryoport runs on a Ryoku desktop and wears its
	// style, colours and reduced motion rather than choices of its own.
	Desktop bool
	// Visible is false while the window is minimised: views that poll for
	// what they show (a container's logs) stop then, as the store does.
	Visible bool
	Focused bool
	Snap    *store.Snapshot
	Ops     store.Ops
	Nav     *Nav
	Logos   *appkit.Logos
	// Say shows one line on the bar for a while; wrong is for what can't be.
	Say   func(text string, wrong bool)
	Class Class
	Now   time.Time
	// Sheet is what the page tells the window about the plate it lies on.
	Sheet *Sheet
	// Dock is the room the bar takes from the page's foot, and Controls how
	// wide the window's own buttons are at its top right, in pixels.
	Dock     image.Rectangle
	Controls int
	// Bar is where Dock is while the bar rests: what a page keeps clear of.
	Bar image.Rectangle
	// At is where the page starts in the window.
	At image.Point
	// Frame counts the window's frames, so a view can tell it was not drawn
	// in the previous one and drop transient state such as open menus.
	Frame uint64
	// Under is how much of the page's foot is left to the bar. A page that
	// lays its own plates takes it back, and says with Sheet.Column which of
	// them stands over the bar.
	Under int

	Files Files
	// Post runs f on the UI goroutine before the next frame and wakes the window.
	Post func(f func())
}

// Sheet is the plate under a page. NW and NE are the room the page's title and
// tools take from its top corners: they stand on the window, and the plate
// rises between them.
type Sheet struct {
	NW, NE image.Point
	// Aside is how much of the page's right the plate leaves to others.
	Aside int
	// Own is set by a page that lays its plates on the window itself.
	Own bool
	// Rise is what a page wants where the plate rises, such as its tabs. Who
	// lays out the first line takes it.
	Rise layout.Widget
	// Column is from where to where on the page the bar at the foot stands and
	// fills: the page keeps BarRoom free there. Empty, it stands in the middle
	// in a notch of the plate.
	Column image.Point
}

// BarRoom is how much of a column's foot is the bar's, with the gap over it.
const BarRoom = unit.Dp(58)

// View is the shape of every page and pane.
type View interface {
	Layout(gtx layout.Context, e *Env) layout.Dimensions
}
