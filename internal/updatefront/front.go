// Package updatefront connects the application's view to MyGo's native updater
// session. Keep the version in this local module aligned with the root go.mod:
// the session interface is internal to the updater, not a stable public API.
package updatefront

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/internal/frontend"
	"github.com/egoist/mygo/plugins/updater/internal/markdown"
)

type (
	Session = frontend.Session
	View    = frontend.View
	Button  = frontend.Button
	Action  = frontend.Action
	Texts   = frontend.Texts
	Block   = markdown.Block
	Inline  = markdown.Inline
)

const (
	Heading  = markdown.Heading
	List     = markdown.List
	Quote    = markdown.Quote
	Code     = markdown.Code
	Rule     = markdown.Rule
	CodeSpan = markdown.CodeSpan
	Strong   = markdown.Strong
	Emphasis = markdown.Emphasis
	Link     = markdown.Link
)

func New(opts updater.Options, open func(Session)) mygo.Plugin { return frontend.Plugin(opts, open) }
func Show(win *mygo.Window, user bool)                         { frontend.Show(win, user) }
func Parse(notes string) []Block                               { return markdown.Parse(notes) }
