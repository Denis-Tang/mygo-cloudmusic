package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/updater/cloudmusic"
	"github.com/egoist/mygo/ui"
)

// Keep the updater's parsed Markdown and its link policy. Top-level changes
// get track numbers; nested lists retain their own numbering or bullets.
func updateBlocks(c *ui.Context, p palette, blocks []updatefront.Block, top bool) {
	for _, block := range blocks {
		switch block.Kind {
		case updatefront.List:
			for i, item := range block.Items {
				ui.Row(c).AlignItems(ui.Start).Gap(10).Children(func() {
					mark := "•"
					if top {
						mark = fmt.Sprintf("%02d", i+1)
					} else if block.Ordered {
						mark = fmt.Sprintf("%d.", i+1)
					}
					ui.Text(c, mark).Width(22).FontSize(14).LineHeight(1.5).FontFeatures("tnum").FontWeight(650).TextColor(p.accentLabel())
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
				ui.RichText(c).FontSize(15).LineHeight(1.35).Bold().Selectable().Children(func() { updateInlines(c, p, runs[0].Children) })
				lead := strings.TrimPrefix(runs[1].Text, "　")
				ui.RichText(c).FontSize(14).LineHeight(1.4).TextColor(p.muted).Selectable().Children(func() {
					ui.Text(c, lead)
					updateInlines(c, p, runs[2:])
				})
				continue
			}
			text := ui.RichText(c).FontSize(15).LineHeight(1.5).Selectable()
			if block.Kind == updatefront.Heading {
				text.FontSize(17).FontWeight(650)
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
			ui.Text(c, run.Text).Font("monospace").TextBackground(p.hover)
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
