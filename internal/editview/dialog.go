package editview

import (
	"path/filepath"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// dialog is a question the editor asks in a box over the text: VS Code's
// "Do you want to save…?" and the like. Enter takes the first answer, Esc
// the last; each answer has its letter.
type dialog struct {
	title   string
	text    []string
	answers []answer
}

// answer is a dialog's button.
type answer struct {
	label string
	key   string // its letter
	do    func()
}

// askSave asks whether to save d's edits before its tab closes.
func (e *Editor) askSave(d *Doc) {
	name := filepath.Base(d.Path)
	e.ask = &dialog{
		title: i18n.T("editor.ask_save_title"),
		text:  []string{i18n.T("editor.ask_save", name), i18n.T("editor.ask_save_lost")},
		answers: []answer{
			{label: i18n.T("editor.btn_save"), key: "s", do: func() {
				if d.overDisk() {
					e.askConflict(d, true)
					return
				}
				if e.saveNow(d) {
					e.closeNow(e.indexOf(d))
				} else {
					e.closing = nil
				}
			}},
			{label: i18n.T("editor.btn_dont_save"), key: "n", do: func() {
				d.Buf.MarkSaved() // nothing to keep: no backup either
				e.closeNow(e.indexOf(d))
			}},
			{label: i18n.T("editor.btn_cancel"), key: "c", do: func() { e.closing = nil }},
		},
	}
}

// askConflict asks what to do when d's file changed on disk since it was
// read and the tab is saved over it; closing: its tab closes after.
func (e *Editor) askConflict(d *Doc, closing bool) {
	name := filepath.Base(d.Path)
	e.ask = &dialog{
		title: i18n.T("editor.conflict_title"),
		text:  []string{i18n.T("editor.conflict", name), i18n.T("editor.conflict_why")},
		answers: []answer{
			{label: i18n.T("editor.btn_overwrite"), key: "o", do: func() {
				switch ok := e.saveNow(d); {
				case ok && closing:
					e.closeNow(e.indexOf(d))
				case !ok:
					e.closing = nil
				}
			}},
			{label: i18n.T("editor.btn_reload"), key: "r", do: func() {
				e.reload(d)
				e.say(msgInfo, i18n.T("editor.reloaded", name))
				if closing {
					e.closeNow(e.indexOf(d))
				}
			}},
			{label: i18n.T("editor.btn_cancel"), key: "c", do: func() { e.closing = nil }},
		},
	}
}

// indexOf is d's tab.
func (e *Editor) indexOf(d *Doc) int {
	for i, o := range e.docs {
		if o == d {
			return i
		}
	}
	return -1
}

// askKey is a key while a question is asked.
func (e *Editor) askKey(ev event) {
	a := e.ask
	pick := -1
	switch ev.key {
	case "enter":
		pick = 0
	case "esc", "ctrl+c":
		pick = len(a.answers) - 1
	default:
		for i, an := range a.answers {
			if ev.key == an.key {
				pick = i
			}
		}
	}
	if pick >= 0 {
		e.answer(pick)
	}
}

// answer takes answer i of the question.
func (e *Editor) answer(i int) {
	a := e.ask
	if a == nil || i < 0 || i >= len(a.answers) {
		return
	}
	e.ask = nil
	if f := a.answers[i].do; f != nil {
		f()
	}
	if e.ask == nil && len(e.closing) > 0 {
		e.closeMore()
	}
}
