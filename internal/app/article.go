package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"douyin/internal/dy"
)

// articleReaderState is 抖音文章's reader window: the post shown and the
// Markdown view's options, kept so the text keeps its state between frames.
type articleReaderState struct {
	open   bool
	v      dy.Video
	md     *markdown.Options
	scroll ui.ScrollState
	resume bool // this reader paused an article playing in the player
}

// openArticle expands v's whole article in the reader window, from the
// circled ellipsis at the lower right of the player's caption. The article
// plays as a 图文-style slideshow of its pictures while the caption shows
// only part of its text; the complete article is shown here. A list entry
// carries only Douyin's preview (its markdown ends in an ellipsis), so the
// detail is read again to show the whole article.
func (a *app) openArticle(v dy.Video) {
	if !v.IsArticle() {
		return
	}
	resume := false
	if s := a.shownVideo(); s != nil && s.v.IsArticle() && s.v.ID == v.ID && s.albumOpen() && !a.paused {
		a.paused = true
		a.sync()
		resume = true
	}
	a.article = articleReaderState{
		open: true, v: v, resume: resume,
		md: &markdown.Options{LoadImage: a.loadArticleImage},
	}
	a.readArticleBody(v.ID)
}

// readArticleBody replaces the preview shown for id with its full detail.
// The preview stays readable while the request runs, and if it fails.
func (a *app) readArticleBody(id string) {
	if id == "" || a.c == nil {
		return
	}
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

func (a *app) closeArticle() {
	if !a.article.open {
		return
	}
	a.article.open = false
	a.finishArticle()
}

// finishArticle lets the slideshow go on once the expanded reader closes.
func (a *app) finishArticle() {
	resume := a.article.resume
	a.article.v, a.article.md, a.article.resume = dy.Video{}, nil, false
	a.article.scroll = ui.ScrollState{}
	if resume {
		a.paused = false
		a.sync()
	}
}

const articleImageEdge = 1600

// loadArticleImage fetches and decodes one picture from an article for the
// Markdown view. Pictures are kept at up to 1600 px on the long side: sharp
// in the reader and on high-density displays without holding a 2340 px
// source's full decoded pixels for every inline picture.
func (a *app) loadArticleImage(rawURL string) (ui.ImageSource, error) {
	fetch := a.fetchImage
	if a.img != nil && a.img.fetch != nil {
		fetch = a.img.fetch
	}
	if fetch == nil {
		return nil, fmt.Errorf("文章图片加载不可用")
	}
	data, err := fetch(rawURL)
	if err != nil {
		return nil, err
	}
	bmp, _, err := decodePictureEdgeBytes(data, articleImageEdge)
	if err != nil {
		return nil, err
	}
	return bmp, nil
}

const articleIntroMax = 480

// articlePreviewText is the readable text of an article's Markdown: its
// headings and paragraphs, without pictures, list markers or emphasis. It is
// what the player's caption shows before the full article is expanded.
func articlePreviewText(md string) string {
	doc := parser.New(parser.Default)
	doc.Set(md)
	var out strings.Builder
	for i := 0; i < doc.Len(); i++ {
		switch doc.Block(i).Kind {
		case parser.Paragraph, parser.Heading:
		default:
			continue
		}
		in := doc.Inlines(i)
		var para strings.Builder
		for k := 0; k < len(in); k++ {
			if in[k].Kind == parser.Image {
				k = in[k].Next - 1
				continue
			}
			para.WriteString(parser.PlainText(in[k : k+1]))
		}
		text := strings.Join(strings.Fields(para.String()), " ")
		if text == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(text)
	}
	text := out.String()
	if runes := []rune(text); len(runes) > articleIntroMax {
		text = string(runes[:articleIntroMax]) + "…"
	}
	return text
}

// articleIntro is s's article as the player's caption shows it: part of the
// article itself, computed once from its complete text.
func (a *app) articleIntro(s *slot) string {
	if s == nil || !s.v.IsArticle() {
		return ""
	}
	if s.articleIntro != "" {
		return s.articleIntro
	}
	art := s.v.Article
	text := articlePreviewText(art.Markdown)
	if text == "" {
		text = strings.TrimSpace(art.Abstract)
	}
	if text == "" {
		text = videoDisplayTitle(s.v)
	}
	s.articleIntro = text
	return text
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
// date and reading time over the whole text, rendered as Markdown with its
// pictures and selectable. It opens from the article player's 更多 menu.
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
	if a.article.md == nil {
		a.article.md = &markdown.Options{LoadImage: a.loadArticleImage}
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
					markdown.View(c, body, a.article.md)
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
		a.finishArticle()
	}
}
