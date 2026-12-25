package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/updater/cloudmusic"
	"github.com/egoist/mygo/ui"
)

// Keep Markdown numbering and nested bullets, but let the spacing between
// top-level changes separate them without adding decoration.
func updateBlocks(c *ui.Context, p palette, blocks []updatefront.Block, top bool) {
	for _, block := range blocks {
		switch block.Kind {
		case updatefront.List:
			for i, item := range block.Items {
				ui.Row(c).AlignItems(ui.Start).Gap(10).Children(func() {
					if block.Ordered {
						ui.Text(c, fmt.Sprintf("%d.", i+1)).TextColor(p.muted)
					} else if !top {
						ui.Text(c, "•").TextColor(p.muted)
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() { updateBlocks(c, p, item, false) })
				})
			}
		case updatefront.Quote:
			ui.Column(c).BorderColor(p.accent).BorderWidth(0, 0, 0, 2).PaddingX(12).TextColor(p.muted).Gap(6).Children(func() { updateBlocks(c, p, block.Blocks, false) })
		case updatefront.Code:
			ui.ScrollHorizontal(c).Background(p.hover).Radius(radiusField).Children(func() {
				ui.Text(c, block.Text).Font("monospace").FontSize(13).Padding(8).NoWrap().Selectable()
			})
		case updatefront.Rule:
			ui.Divider(c)
		default:
			// A bold lead followed by an ideographic space is a changelog
			// title. Other Markdown stays inline, including leading links.
			runs := block.Inlines
			if len(runs) > 1 && runs[0].Kind == updatefront.Strong && strings.HasPrefix(runs[1].Text, "　") {
				ui.RichText(c).FontSize(15).LineHeight(1.35).FontWeight(600).Selectable().Children(func() { updateInlines(c, p, runs[0].Children) })
				lead := strings.TrimPrefix(runs[1].Text, "　")
				ui.RichText(c).FontSize(14).LineHeight(1.4).TextColor(p.muted).Selectable().Children(func() {
					ui.Text(c, lead)
					updateInlines(c, p, runs[2:])
				})
				continue
			}
			text := ui.RichText(c).FontSize(15).LineHeight(1.5).Selectable()
			if block.Kind == updatefront.Heading {
				text.FontSize(17).FontWeight(650).LineHeight(1.25).LetterSpacing(-0.3).Margin(8, 0, -6, 0)
			}
			text.Children(func() { updateInlines(c, p, block.Inlines) })
		}
	}
}

func updateInlines(c *ui.Context, p palette, runs []updatefront.Inline) {
	for _, run := range runs {
		children := func() { updateInlines(c, p, run.Children) }
		switch run.Kind {
		case updatefront.CodeSpan:
			ui.Text(c, run.Text).Font("monospace").FontSize(13).TextBackground(p.hover)
		case updatefront.Strong:
			ui.RichText(c).Bold().Children(children)
		case updatefront.Emphasis:
			ui.RichText(c).Italic().Children(children)
		case updatefront.Link:
			ui.Link(c, "", run.URL).TextColor(p.accentLabel()).Children(children)
		default:
			ui.Text(c, run.Text)
		}
	}
}
