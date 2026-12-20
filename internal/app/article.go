package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/dy"
)

// articleReaderState is 抖音文章's reader window: the post shown and the
// Markdown view's options, kept so the text keeps its state between frames.
type articleReaderState struct {
	open   bool
	v      dy.Video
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

type articleBlockKind uint8

const (
	articleParagraph articleBlockKind = iota
	articleHeading
	articleQuote
	articleCode
)

type articleBlock struct {
	kind  articleBlockKind
	level int
	text  string
}

// articleBlocks splits an article's Markdown into the pieces it reads in:
// paragraphs, headings, quotes and fenced code. The text itself is drawn
// with ordinary selectable Text elements rather than a rich-text paragraph:
// some Windows renderers cut a long rich paragraph short with an ellipsis,
// while plain text lays every line out in full.
func articleBlocks(md string) []articleBlock {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	var out []articleBlock
	var para []string
	flush := func() {
		if len(para) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(para, "\n"))
		para = para[:0]
		if text == "" {
			return
		}
		kind := articleParagraph
		if strings.HasPrefix(text, "> ") {
			kind = articleQuote
			lines := strings.Split(text, "\n")
			for i := range lines {
				lines[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">"))
			}
			text = strings.Join(lines, "\n")
		}
		out = append(out, articleBlock{kind: kind, text: text})
	}
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			flush()
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			if text := strings.TrimRight(strings.Join(code, "\n"), "\n"); text != "" {
				out = append(out, articleBlock{kind: articleCode, text: text})
			}
			continue
		}
		if trim == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trim, "#") {
			level := 0
			for level < len(trim) && trim[level] == '#' {
				level++
			}
			if level <= 6 && level < len(trim) && (trim[level] == ' ' || trim[level] == '\t') {
				flush()
				if text := strings.TrimSpace(trim[level:]); text != "" {
					out = append(out, articleBlock{kind: articleHeading, level: level, text: text})
				}
				continue
			}
		}
		para = append(para, line)
	}
	flush()
	return out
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
					for i, block := range articleBlocks(body) {
						text := block.text
						switch block.kind {
						case articleHeading:
							size := float32(22)
							switch block.level {
							case 1:
								size = 22
							case 2:
								size = 20
							case 3:
								size = 18
							default:
								size = 16.5
							}
							ui.Text(c.Key(fmt.Sprintf("article-heading-%d", i)), tl(text)).FontSize(size).FontWeight(700).
								TextColor(pal.strong).Margin(4, 0, 0, 0).Selectable()
						case articleQuote:
							ui.Text(c.Key(fmt.Sprintf("article-quote-%d", i)), tl(text)).FontSize(15).TextColor(pal.muted).
								BorderStartWidth(3).BorderColor(pal.accent).PaddingStart(12).Selectable()
						case articleCode:
							ui.Column(c.Key(fmt.Sprintf("article-code-%d", i))).FillWidth().Padding(12).Radius(8).
								Background(pal.well).Children(func() {
								ui.Text(c, tl(text)).Font("monospace").FontSize(13.5).TextColor(pal.text).Selectable()
							})
						default:
							ui.Text(c.Key(fmt.Sprintf("article-para-%d", i)), tl(text)).FontSize(15).TextColor(pal.text).Selectable()
						}
					}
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
