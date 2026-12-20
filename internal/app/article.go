package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"douyin/internal/dy"
)

// articleReaderState is 抖音文章's reader window: the post shown and the
// Markdown view's options, kept so the text keeps its state between frames.
type articleReaderState struct {
	open   bool
	v      dy.Video
	md     markdown.Options
	scroll ui.ScrollState
}

// openArticle shows v's text in the reader window. An article from a list
// already carries its body; one without it is refreshed from its detail.
func (a *app) openArticle(v dy.Video) {
	if !v.IsArticle() {
		return
	}
	a.article.open, a.article.v, a.article.scroll = true, v, ui.ScrollState{}
	if strings.TrimSpace(v.Article.Markdown) == "" && v.ID != "" && a.c != nil {
		id := v.ID
		go func() {
			fresh, err := a.c.Video(id)
			if err != nil || !fresh.IsArticle() {
				return
			}
			a.post(func() {
				if a.article.open && a.article.v.ID == id {
					a.article.v = fresh
				}
			})
		}()
	}
}

func (a *app) closeArticle() {
	a.article.open, a.article.v = false, dy.Video{}
}

// videoDisplayTitle is a card's name for v: an article's title, which is
// what it is called, rather than its hashtag caption; a video's caption.
func videoDisplayTitle(v dy.Video) string {
	if v.IsArticle() && strings.TrimSpace(v.Article.Title) != "" {
		return v.Article.Title
	}
	return v.Desc
}

// articleDialog draws a 抖音文章 in a centred reader: its title, author,
// date and reading time over the whole text, rendered as Markdown and
// selectable. It opens from an author's posts grid and from article links.
func (a *app) articleDialog(c *ui.Context) {
	if !a.article.open {
		return
	}
	v := a.article.v
	if !v.IsArticle() {
		a.closeArticle()
		return
	}
	art := v.Article
	body := strings.TrimSpace(art.Markdown)
	if body == "" {
		body = strings.TrimSpace(art.Abstract)
	}
	w, h := c.Size()
	if w <= 0 {
		w = 960
	}
	if h <= 0 {
		h = 680
	}
	ui.DialogBase(c.Key("douyin-article"), &a.article.open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.55))
		panel.Width(min(float32(760), max(float32(300), w-32))).Height(min(float32(840), max(float32(260), h-32))).
			Radius(16).Padding(24, 22, 22, 20).Gap(12).Background(pal.raised).Border(1, pal.cardBorder).Label(tl(art.Title))
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c.Key("article-title"), tl(art.Title)).FontSize(22).FontWeight(700).TextColor(pal.strong)
				meta := ""
				if v.Author != "" {
					meta = "@" + v.Author
				}
				if !v.Created.IsZero() {
					if meta != "" {
						meta += " · "
					}
					meta += ago(v.Created, time.Now())
				}
				if art.ReadTime > 0 {
					if meta != "" {
						meta += " · "
					}
					meta += fmt.Sprintf("约 %d 分钟", art.ReadTime)
				}
				if meta != "" {
					ui.Text(c.Key("article-meta"), tl(meta)).FontSize(12.5).TextColor(pal.muted).SingleLine()
				}
			})
			if iconButton(c.Key("article-close-x"), iconClose, 15, pal.muted, "关闭文章").Clicked() {
				a.closeArticle()
			}
		})
		ui.Box(c).Height(1).FillWidth().Background(pal.hairline)
		ui.Scroll(c.Key("article-body")).Grow(1).MinHeight(0).FillWidth().TrackScroll(&a.article.scroll).Children(func() {
			ui.Column(c.Key("article-content")).FillWidth().Gap(18).Children(func() {
				if body != "" {
					markdown.View(c, body, &a.article.md)
				} else {
					ui.Text(c, tl("这篇文章没有正文。")).FontSize(14).TextColor(pal.muted)
				}
				if len(art.Topics) > 0 {
					ui.Row(c.Key("article-topics")).FillWidth().Wrap().Gap(8).Margin(0, 4, 0, 2).Children(func() {
						for _, topic := range art.Topics {
							ui.Box(c).Padding(5, 10).Radius(8).Background(pal.pillBg).Border(1, pal.pillBorder).Children(func() {
								ui.Text(c, "#"+tl(topic)).FontSize(13.5).FontWeight(500).TextColor(pal.accent)
							})
						}
					})
				}
			})
		})
		if ui.Button(c.Key("article-close"), tl("关闭")).Clicked() {
			a.closeArticle()
		}
	})
	if !a.article.open {
		a.article.v = dy.Video{}
	}
}
