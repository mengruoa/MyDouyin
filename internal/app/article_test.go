package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"douyin/internal/dy"
)

const douyinArticleJSON = `{
	"aweme_id":"7721073052260020473",
	"aweme_type":163,
	"desc":"#找对象要找什么样的人",
	"preview_title":"找（老公）择偶标准！",
	"create_time":1797702436,
	"author":{"nickname":"洛洛","uid":"1043889080511322","sec_uid":"au"},
	"statistics":{"digg_count":93,"comment_count":82,"collect_count":1,"share_count":4},
	"article_info":{
		"article_id":"7721073052260020473",
		"article_title":"找（老公）择偶标准！",
		"read_time":1,
		"article_content":"{\"long_article_abstract\":\"第一段文章正文。\\n第二段文章正文。\",\"markdown\":\"第一段文章正文。\\n\\n第二段文章正文。\\n\\n第三段文章正文，只在全文里出现。\"}"
	},
	"video":{
		"cover":{"url_list":["https://img.example/cover.jpg"],"width":720,"height":1280},
		"origin_cover":{"url_list":["https://img.example/cover.jpg"]},
		"play_addr":{"url_list":["https://sf.example/background.mp3"],"width":720,"height":1280}
	}
}`

// douyinArticlePreviewJSON is douyinArticleJSON as an author's posts list
// returns it: article_content.markdown holds only Douyin's preview, cut short
// with an ellipsis, while the detail has the whole article.
func douyinArticlePreviewJSON() string {
	preview := strings.Replace(douyinArticleJSON, `\\n\\n第三段文章正文，只在全文里出现。`, `…`, 1)
	if preview == douyinArticleJSON {
		panic("article preview replacement did not match")
	}
	return preview
}

func articleTestVideo() dy.Video {
	return dy.Video{
		ID: "7721073052260020473", AwemeType: 163, Desc: "#找对象要找什么样的人", Author: "洛洛", AuthorID: "au",
		Created: time.Unix(1797702436, 0), Likes: 93, Comments: 82, Shares: 4, Collects: 1, W: 720, H: 1280,
		Cover: "https://img.example/cover.jpg",
		Article: &dy.Article{
			ID: "7721073052260020473", Title: "找（老公）择偶标准！", ReadTime: 1,
			Abstract: "第一段文章正文。\n第二段文章正文。",
			Markdown: "第一段文章正文。\n\n第二段文章正文。\n\n第三段文章正文，只在全文里出现。",
			Topics:   []string{"找对象要找什么样的人"},
			Images:   []dy.Photo{{URL: "https://img.example/article.jpg", FallbackURL: "https://img.example/article.jpg", W: 1080, H: 608}},
		},
	}
}

// A plain grid card of a 抖音文章 calls it 文章, shows its title instead of
// its hashtag caption, and opens in the 图文-style slideshow player. Its full
// text is not shown until 更多 → 展开全文 opens the reader.
func TestDouyinArticleGridCardOpensSlideshowPlayer(t *testing.T) {
	v := articleTestVideo()
	v.Article.Markdown = "开头简介文字，文章正文从这里开始。\n\n" +
		strings.Repeat("这是文章正文中的一段内容，用来确认播放器简介只展示文章的一部分。", 16) +
		"\n\n完整文章结尾标记。"
	p := &page{title: "作品", grid: true, done: true, covers: portraitCovers, list: []*slot{{v: v}}}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 32)})
	offline := func(string) ([]byte, error) { return nil, fmt.Errorf("offline") }
	a.img, a.photos = newImages(offline, a.post), newImages(offline, a.post)
	tt := newTester(a)
	tt.SetSize(1200, 860)
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("找（老公）择偶标准！") || !tt.HasText("文章") {
		t.Fatalf("the article card does not show its title and 文章 badge: %q", tt.Texts())
	}
	if err := tt.Click("找（老公）择偶标准！"); err != nil {
		t.Fatalf("click article card: %v", err)
	}
	tt.Frame()
	s := p.list[0]
	drain(t, a, func() bool { return s.albumOpen() })
	tt.Frame()
	if !p.playing || a.cur() != p || a.article.open {
		t.Fatalf("clicking the article should play it in the stage, not expand the reader: playing=%v page=%q reader=%v", p.playing, a.cur().title, a.article.open)
	}
	if !tt.HasText("开头简介文字，文章正文从这里开始。") || !tt.HasText("1 / 1") {
		t.Fatalf("the article slideshow caption does not show part of the article: %q", tt.Texts())
	}
	if tt.HasText("完整文章结尾标记。") {
		t.Fatalf("the whole article was shown in the caption before expanding: %q", tt.Texts())
	}
	more, ok := tt.Access("展开全文")
	if !ok || more.Bounds.W <= 0 {
		t.Fatalf("the article caption has no circled ellipsis to expand it: %q", tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("展开全文"); err != nil {
		t.Fatalf("click 展开全文: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.article.open || a.article.v.ID != v.ID || !a.paused {
		t.Fatalf("展开全文 did not open the full article and pause the slideshow: open=%v id=%q paused=%v", a.article.open, a.article.v.ID, a.paused)
	}
	for _, want := range []string{"开头简介文字，文章正文从这里开始。", "完整文章结尾标记。", "约 1 分钟", "#找对象要找什么样的人"} {
		if !tt.HasText(want) {
			t.Fatalf("the expanded article lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("<br/>") || tt.HasText("<br>") {
		t.Fatalf("the article reader shows a literal HTML break: %q", tt.Texts())
	}
	if err := tt.Click("关闭文章"); err != nil {
		t.Fatalf("click 关闭文章: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.article.open || a.paused || !p.playing {
		t.Fatalf("closing the reader should return to the playing slideshow: reader=%v paused=%v playing=%v", a.article.open, a.paused, p.playing)
	}
	if a.article.v.ID != "" {
		t.Fatalf("the closed reader kept its article: %q", a.article.v.ID)
	}
}

// articleTestPNG is a tiny picture of one colour for the article image loader.
func articleTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			im.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// An article's Markdown pictures are loaded through the app's image client
// and painted in the expanded reader, not left as ![](…) source text.
func TestArticleImagesRenderInExpandedReader(t *testing.T) {
	v := articleTestVideo()
	const picture = "https://p11-sign.douyinpic.com/tos-cn-i-0813c000-ce/example~tplv-dy-long-article:0:0.jpeg?lk3s=138a59ce&x-expires=1798938000&x-signature=example%3D&from=327834062"
	const quoted = "https://p26-sign.douyinpic.com/tos-cn-i-0813c000-ce/quoted~tplv-dy-long-article:0:0.jpeg?lk3s=138a59ce&x-expires=1798938000&x-signature=quoted%3D&from=327834062"
	v.Article.Markdown = "开头文字。\n\n![示例配图](" + picture + ")\n\n> ![](" + quoted + ")\n>\n> 引用里的文字。\n\n结尾文字。"
	v.Article.Images = []dy.Photo{{URL: picture, FallbackURL: picture, W: 2340, H: 1080}, {URL: quoted, FallbackURL: quoted, W: 1280, H: 720}}
	green := articleTestPNG(t, color.RGBA{20, 220, 40, 255})
	blue := articleTestPNG(t, color.RGBA{30, 80, 230, 255})
	fetched := make(chan string, 2)
	fetch := func(u string) ([]byte, error) {
		switch u {
		case picture:
			select {
			case fetched <- u:
			default:
			}
			return green, nil
		case quoted:
			select {
			case fetched <- u:
			default:
			}
			return blue, nil
		}
		return nil, fmt.Errorf("offline")
	}
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 32)})
	a.img = newImages(fetch, a.post)
	a.openArticle(v)
	tt := newTester(a)
	tt.SetSize(1200, 860)
	tt.Frame()
	colorPixels := func(want func(color.RGBA) bool) int {
		im := tt.Image()
		n := 0
		for y := im.Bounds().Min.Y; y < im.Bounds().Max.Y; y++ {
			for x := im.Bounds().Min.X; x < im.Bounds().Max.X; x++ {
				c := im.RGBAAt(x, y)
				if want(c) {
					n++
				}
			}
		}
		return n
	}
	greenPixels := func() int {
		return colorPixels(func(c color.RGBA) bool { return c.R >= 10 && c.G >= 180 && c.B <= 90 })
	}
	bluePixels := func() int {
		return colorPixels(func(c color.RGBA) bool { return c.R <= 80 && c.G <= 130 && c.B >= 180 })
	}
	waitFor(t, a, tt, func() bool { return greenPixels() > 100 && bluePixels() > 100 })
	got := map[string]bool{}
	for range 2 {
		select {
		case u := <-fetched:
			got[u] = true
		default:
		}
	}
	if !got[picture] || !got[quoted] {
		t.Fatalf("painted article pictures were fetched = %v, want both the top-level and quoted picture", got)
	}
	if !tt.HasText("开头文字。") || !tt.HasText("引用里的文字。") || !tt.HasText("结尾文字。") {
		t.Fatalf("the article text around the picture is missing: %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "![") || strings.Contains(text, "width=2340") {
			t.Fatalf("the reader shows Markdown image source: %q", text)
		}
	}
}

// A long article's body is bounded inside the expanded reader and scrolls all
// the way down; the title, topics and Close button stay in place.
func TestDouyinLongArticleReaderScrollsToEnd(t *testing.T) {
	v := articleTestVideo()
	v.Article.Title = "无标题"
	v.Article.ReadTime = 10
	var b strings.Builder
	for i := 1; i <= 90; i++ {
		fmt.Fprintf(&b, "第%d段：这是一段很长的文章正文，用来验证阅读窗口不会在中间截断，并且能够一直滚动到文章最后。\n\n", i)
	}
	b.WriteString("文章最后一行，感谢阅读。")
	v.Article.Markdown = b.String()
	v.Article.Topics = nil
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 32)})
	tt := newTester(a)
	tt.SetSize(1200, 860)
	a.openArticle(v)
	tt.Frame()
	tt.Frame()
	if !a.article.open {
		t.Fatal("the long article did not expand")
	}
	if a.article.scroll.MaxY <= 500 {
		t.Fatalf("the long article was not put in a bounded scroll view: MaxY=%v", a.article.scroll.MaxY)
	}
	body, ok := tt.Find("第1段：这是一段很长的文章正文，用来验证阅读窗口不会在中间截断，并且能够一直滚动到文章最后。")
	if !ok {
		t.Fatalf("the article body is not drawn: %q", tt.Texts())
	}
	tt.Scroll(body.X+body.W/2, body.Y+min(body.H/2, 120), 0, 600)
	tt.Frame()
	if a.article.scroll.Y <= 0 {
		t.Fatalf("scrolling over the article did not move it: Y=%v MaxY=%v", a.article.scroll.Y, a.article.scroll.MaxY)
	}
	// The end of the article is reachable, while the header and Close stay put.
	a.article.scroll.Y = a.article.scroll.MaxY
	tt.Frame()
	if a.article.scroll.Y < a.article.scroll.MaxY-1 {
		t.Fatalf("the article did not scroll to its end: Y=%v MaxY=%v", a.article.scroll.Y, a.article.scroll.MaxY)
	}
	if _, ok := tt.Find("文章最后一行，感谢阅读。"); !ok {
		t.Fatalf("the article's last paragraph is not drawn at the end: %q", tt.Texts())
	}
	if !tt.HasText("无标题") || !tt.HasText("关闭") {
		t.Fatalf("the reader header or Close button scrolled away: %q", tt.Texts())
	}
}

// The author's posts endpoint returns the article as aweme_type 163 beside
// the videos; TA的作品 keeps it, labels it 文章, and plays it as the same
// slideshow as a 图文 post, reading the detail for the complete text that
// 更多 → 展开全文 shows.
func TestDouyinArticleInAuthorWorksOpensPlayerAndExpandsFullText(t *testing.T) {
	const profilePath = "/aweme/v1/web/user/profile/other/"
	c, _ := fakeDouyin(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case profilePath:
			fmt.Fprint(w, `{"status_code":0,"user":{"sec_uid":"au","nickname":"洛洛","follower_count":216,"total_favorited":1000}}`)
		case "/aweme/v1/web/aweme/detail/":
			fmt.Fprint(w, `{"status_code":0,"aweme_detail":`+douyinArticleJSON+`}`)
		default:
			fmt.Fprint(w, `{"status_code":0,"has_more":0,"aweme_list":[`+douyinArticlePreviewJSON()+`,{"aweme_id":"w2","aweme_type":0,"desc":"普通视频","author":{"sec_uid":"au","nickname":"洛洛"},"video":{"play_addr":{"url_list":["https://x/aweme/v1/play/?id=w2"]}}}]}`)
		}
	})
	p := stub("推荐", 1)
	p.list[0].v = dy.Video{ID: "v", Author: "洛洛", AuthorID: "au"}
	a := withRoots(&app{c: c, me: dy.User{ID: "me"}, pages: []*page{p}, posted: make(chan func(), 128)})
	offline := func(string) ([]byte, error) { return nil, fmt.Errorf("offline") }
	a.img, a.photos = newImages(offline, a.post), newImages(offline, a.post)
	a.sheet = &sheet{done: true, v: p.list[0].v}
	a.showSheetTab(a.sheet, sheetTabAuthor)
	f := a.sheet.author
	drain(t, a, func() bool { return len(f.items) == 2 })
	tt := newTester(a)
	tt.SetSize(1200, 860)
	for range 4 {
		tt.Frame()
	}
	if !tt.HasText("找（老公）择偶标准！") || !tt.HasText("文章") {
		t.Fatalf("TA的作品 does not show the article: %q", tt.Texts())
	}
	if !tt.HasText("普通视频") {
		t.Fatalf("TA的作品 lost the ordinary video beside the article: %q", tt.Texts())
	}
	if err := tt.Click("找（老公）择偶标准！"); err != nil {
		t.Fatalf("click the article in TA的作品: %v", err)
	}
	tt.Frame()
	waitFor(t, a, tt, func() bool {
		s := a.shownVideo()
		return s != nil && s.v.ID == "7721073052260020473" && s.albumOpen()
	})
	s := a.shownVideo()
	if a.article.open || a.cur() == p || !a.cur().plays() || s.v.IsAlbum() {
		t.Fatalf("the works article did not open as an article slideshow: reader=%v page=%q plays=%v album=%v", a.article.open, a.cur().title, a.cur().plays(), s.v.IsAlbum())
	}
	if !strings.Contains(s.v.Article.Markdown, "第三段文章正文，只在全文里出现。") {
		t.Fatalf("the player did not read the article detail: %q", s.v.Article.Markdown)
	}
	if !tt.HasText("第一段文章正文。") || !tt.HasText("1 / 1") {
		t.Fatalf("the article player caption lacks the article's own text or its picture count: %q", tt.Texts())
	}
	if err := tt.Click("展开全文"); err != nil {
		t.Fatalf("click 展开全文: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.article.open || a.article.v.ID != s.v.ID {
		t.Fatalf("the expanded article did not open: open=%v id=%q", a.article.open, a.article.v.ID)
	}
	if !tt.HasText("第三段文章正文，只在全文里出现。") {
		t.Fatalf("the expanded reader lacks the full article text: %q", tt.Texts())
	}
	if tt.HasText("第二段文章正文。…") {
		t.Fatalf("the truncated preview is still drawn after the full article arrived: %q", tt.Texts())
	}
}

// In the touch player shell an article follows 图文's caption: the intro
// shows part of the article, cut over two lines, and its circled ellipsis at
// the lower right expands the whole article. The rail's 更多 is not where
// that lives.
func TestTouchShellArticleIntroEllipsisExpandsFullText(t *testing.T) {
	v := articleTestVideo()
	v.Article.Markdown = "开头简介文字，文章正文从这里开始。\n\n" +
		strings.Repeat("这是文章正文中的一段内容，用来确认播放器简介只展示文章的一部分。", 16) +
		"\n\n完整文章结尾标记。"
	a, tt, _ := newAlbumApp(t, v)
	a.playerShell = true
	tt.SetSize(1200, 900)
	for range 3 {
		tt.Frame()
	}
	s := a.cur().list[0]
	if !s.albumOpen() || s.v.IsAlbum() || !s.v.IsArticle() {
		t.Fatalf("the article did not open in the touch player as an article: open=%v album=%v article=%v", s.albumOpen(), s.v.IsAlbum(), s.v.IsArticle())
	}
	if !tt.HasText("开头简介文字，文章正文从这里开始。") || !tt.HasText("展开") {
		t.Fatalf("the touch caption does not show the article intro and 展开: %q", tt.Texts())
	}
	if tt.HasText("完整文章结尾标记。") {
		t.Fatalf("the touch caption shows the whole article before expanding: %q", tt.Texts())
	}
	more, ok := tt.Access("展开全文")
	if !ok || more.Bounds.W <= 0 {
		t.Fatalf("the article caption lacks its circled ellipsis: %q", tt.Texts())
	}
	if a.article.open || a.paused {
		t.Fatalf("the full article opened before pressing the ellipsis: open=%v paused=%v", a.article.open, a.paused)
	}
	if err := tt.Click("展开全文"); err != nil {
		t.Fatalf("click the caption's 展开全文: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.article.open || !a.paused || !tt.HasText("完整文章结尾标记。") {
		t.Fatalf("the caption ellipsis did not expand the full article: open=%v paused=%v texts=%q", a.article.open, a.paused, tt.Texts())
	}
	if err := tt.Click("关闭文章"); err != nil {
		t.Fatalf("close the full article: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.article.open || a.paused {
		t.Fatalf("closing the full article did not return to the playing slideshow: open=%v paused=%v", a.article.open, a.paused)
	}
}

// An /article/ link names the same post, and articles now take their turn
// in the player like any other post instead of being skipped when stepping.
func TestDouyinArticleLinkAndPlaybackSteps(t *testing.T) {
	v := articleTestVideo()
	if got := v.PageURL(); got != "https://www.douyin.com/article/7721073052260020473" {
		t.Fatalf("article PageURL = %q", got)
	}
	if !dyVideoLink.MatchString("https://www.douyin.com/article/7721073052260020473") {
		t.Fatal("an /article/ link is not recognised")
	}
	video := dy.Video{ID: "v", PlayURL: "https://x/v.mp4"}
	p := &page{title: "作品", playing: true, list: []*slot{{v: video}, {v: v}, {v: video}}}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 32)})
	a.img = newImages(func(string) ([]byte, error) { return nil, fmt.Errorf("offline") }, a.post)
	p.idx = 0
	a.moveVideo(p, 1, 1, time.Now())
	if p.idx != 1 || !p.playing {
		t.Fatalf("stepping onto an article landed at %d, playing=%v; want the article at 1", p.idx, p.playing)
	}
	a.moveVideo(p, 1, -1, time.Now())
	if p.idx != 1 || !p.playing {
		t.Fatalf("stepping back onto an article landed at %d, playing=%v; want the article at 1", p.idx, p.playing)
	}
}
