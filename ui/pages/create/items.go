package create

import (
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/xdg"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

func pageLayout(gtx layout.Context, e *env.Env, list *appkit.List, title string, body layout.Widget) layout.Dimensions {
	return list.Layout(gtx, e.Th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Top: 30, Right: 36, Bottom: 36, Left: 36}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
				layout.Rigid(kit.Text(e.Th, e.Th.T.Section, e.Th.R.Fg, title)),
				layout.Rigid(body),
			)
		})
	})
}

type fieldValidation struct {
	initialized bool
	focused     bool
	edited      bool
	left        bool
	text        string
}

func (v *fieldValidation) update(gtx layout.Context, field *kit.TextField) {
	text := field.Text()
	focused := gtx.Focused(&field.Editor)
	if !v.initialized {
		v.initialized = true
		v.focused = focused
		v.text = text
		return
	}
	if text != v.text {
		if v.focused || focused {
			v.edited = true
		}
		v.text = text
	}
	if v.focused && !focused && v.edited {
		v.left = true
	}
	v.focused = focused
}

func (v *fieldValidation) show(submitted bool) bool {
	return submitted || v.left
}

func (v *fieldValidation) reset() {
	*v = fieldValidation{}
}

func consumeDraftSubmit(gtx layout.Context, fields ...*kit.TextField) bool {
	submitted := false
	for _, field := range fields {
		field.Submit = true
		for {
			event, ok := field.Update(gtx)
			if !ok {
				break
			}
			if _, ok := event.(widget.SubmitEvent); ok {
				submitted = true
			}
		}
	}
	return submitted || appkit.Saved(gtx)
}

func draftMark(e *env.Env, osSlug, fallbackName string, fallback *widget.Icon) layout.Widget {
	if e != nil && e.Snap != nil && e.Logos != nil {
		if path := e.Snap.Catalog.Logos[osSlug]; path != "" {
			return e.Logos.Widget(path, 44, fallbackName, e.Th.R.Fg)
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		if e == nil || fallback == nil {
			return layout.Dimensions{}
		}
		size := min(gtx.Dp(44), gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(image.Pt(size, size))
		return fallback.Layout(gtx, e.Th.R.Fg)
	}
}

func machineSize(cores, memoryGB, diskGB int) string {
	if cores == 1 {
		return i18n.Tf("1 core, %d GB memory, %d GB disk", memoryGB, diskGB)
	}
	return i18n.Tf("%d cores, %d GB memory, %d GB disk", cores, memoryGB, diskGB)
}

func machineFolder(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return xdg.VMRoot()
	}
	return filepath.Join(xdg.VMRoot(), name)
}

type filePreview struct {
	path string
	name string
	size string
}

func (f *filePreview) refresh(e *env.Env, path string) {
	path = strings.TrimSpace(path)
	if path == f.path {
		return
	}
	f.path = path
	f.name = ""
	f.size = ""
	if path == "" {
		return
	}
	f.name = filepath.Base(path)
	f.size = i18n.T("Checking")
	if e == nil || e.Post == nil {
		f.size = i18n.T("Unavailable")
		return
	}
	post := e.Post
	go func() {
		size := i18n.T("Unavailable")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			size = format.Bytes(info.Size())
		}
		post(func() {
			if f.path == path {
				f.size = size
			}
		})
	}()
}

func fullWidth(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	}
}

func inset(top, right, bottom, left unit.Dp, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: top, Right: right, Bottom: bottom, Left: left}.Layout(gtx, w)
	}
}

func space(height unit.Dp) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(height))}
	})
}
