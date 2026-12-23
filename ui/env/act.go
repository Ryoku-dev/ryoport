package env

import (
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoport/internal/model"
)

// Place is where a page shows an act besides the menu, which lists them all.
type Place uint8

const (
	// InMenu acts show in the menu only.
	InMenu Place = iota
	// AsButton acts also stand in the page's header.
	AsButton
	// AsMain is the one act the resource is there for: the filled button, and
	// what a double click or Ctrl Enter does.
	AsMain
)

// Act is one thing that can be done to a resource. The header's buttons, the
// menus, the keys, the palette and the bar for several chosen rows all read
// the same acts, so they never offer different things.
type Act struct {
	ID    string
	Label string
	Icon  *widget.Icon
	// Key runs it while the resource is the current row or the open page.
	Key    string
	Place  Place
	Danger bool
	// Why says what has to happen first; an act with a reason is greyed.
	Why string
	// Group parts the menu: a line stands between two groups.
	Group int
	// Ask is what the reader confirms first when a key or a bar for several
	// rows runs it, where a slip is easy. Acts that always ask do so in Run.
	Ask string
	Run func()
}

// Tip is what a button says under the pointer: nothing while something else
// lies over the page, where it would speak from below.
func (n *Nav) Tip(says string) string {
	if n.Palette || n.Confirm != nil || n.Prompt != nil || n.Menu != nil || n.Help {
		return ""
	}
	return says
}

// Off reports whether the act cannot run now.
func (a Act) Off() bool { return a.Why != "" }

// Menu is a menu of acts opened at the pointer, or in the middle of the
// window when a key opened it.
type Menu struct {
	Acts []Act
	// Title is what the acts are on, where the menu may hide it.
	Title   string
	FromKey bool
	// Top puts it under the New button, at the window's top right.
	Top bool
}

// Prompt asks for one line of text before an action.
type Prompt struct {
	Title, Body        string
	Label, Placeholder string
	Value              string
	Action             string
	// Check returns what is wrong with the text, or nothing.
	Check func(string) string
	Run   func(string)
}

// OpenMenu shows acts at the pointer.
func (n *Nav) OpenMenu(acts []Act) { n.Menu = &Menu{Acts: acts} }

// AskText asks for a line of text.
func (n *Nav) AskText(p Prompt) { n.Prompt = &p }

// Copy puts text on the clipboard; what names it in the note that follows.
func (n *Nav) Copy(what, text string) { n.copied = [2]string{what, text} }

// TakeCopy returns the text a page asked to copy, once.
func (n *Nav) TakeCopy() (what, text string, ok bool) {
	what, text = n.copied[0], n.copied[1]
	n.copied = [2]string{}
	return what, text, text != ""
}

// Mark adds a row to those chosen together, or takes it out.
func (n *Nav) Mark(id model.ID) {
	if n.Marked[id] {
		delete(n.Marked, id)
		return
	}
	if n.Marked == nil {
		n.Marked = make(map[model.ID]bool)
	}
	n.Marked[id] = true
}

// MarkTo chooses every row from the current one to id.
func (n *Nav) MarkTo(id model.ID) {
	from, to := -1, -1
	for i, row := range n.Rows {
		if row == n.Cursor {
			from = i
		}
		if row == id {
			to = i
		}
	}
	if to < 0 {
		return
	}
	if from < 0 {
		from = to
	}
	if n.Marked == nil {
		n.Marked = make(map[model.ID]bool)
	}
	for _, row := range n.Rows[min(from, to) : max(from, to)+1] {
		n.Marked[row] = true
	}
}

// Move puts the current row delta rows further down the list on screen and
// asks the list to show it.
func (n *Nav) Move(delta int) {
	if len(n.Rows) == 0 {
		return
	}
	at := -1
	for i, row := range n.Rows {
		if row == n.Cursor {
			at = i
			break
		}
	}
	switch {
	case at < 0 && delta < 0:
		at = len(n.Rows) - 1
	case at < 0:
		at = 0
	default:
		at = max(0, min(len(n.Rows)-1, at+delta))
	}
	n.Cursor = n.Rows[at]
	n.reveal = true
}

// TakeReveal reports once that the list should scroll to the current row.
func (n *Nav) TakeReveal() bool {
	reveal := n.reveal
	n.reveal = false
	return reveal
}

// ScrollBy asks the page on screen to scroll by pages of its own height.
func (n *Nav) ScrollBy(pages float32) { n.scroll = pages }

// TakeScroll returns the scroll a key asked for, once.
func (n *Nav) TakeScroll() float32 {
	pages := n.scroll
	n.scroll = 0
	return pages
}

// OpenRow opens a row of a table that gives way to the page it opens, and
// notes it so the second half of a double click still means that row.
func (n *Nav) OpenRow(id model.ID) {
	n.Select(id)
	n.opened = id
}

// TakeOpened returns the row a table just opened, once.
func (n *Nav) TakeOpened() (model.ID, bool) {
	id := n.opened
	n.opened = ""
	return id, id != ""
}

// Targets are the rows a key acts on: those chosen together, or the current
// one.
func (n *Nav) Targets() []model.ID {
	if len(n.Marked) > 0 {
		var out []model.ID
		for _, id := range n.Rows {
			if n.Marked[id] {
				out = append(out, id)
			}
		}
		return out
	}
	id := n.Cursor
	if id == "" {
		id = n.Selected
	}
	if id == "" {
		return nil
	}
	return []model.ID{id}
}
