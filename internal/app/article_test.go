package app

import (
	"fmt"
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
		"article_content":"{\"long_article_abstract\":\"第一段文章正文。\\n第二段文章正文。\",\"markdown\":\"第一段文章正文。\\n\\n第二段文章正文。\"}"
	},
	"video":{
		"cover":{"url_list":["https://img.example/cover.jpg"],"width":720,"height":1280},
		"origin_cover":{"url_list":["https://img.example/cover.jpg"]},
		"play_addr":{"url_list":["https://sf.example/background.mp3"],"width":720,"height":1280}
	}
}`

func articleTestVideo() dy.Video {
	return dy.Video{
		ID: "7721073052260020473", AwemeType: 163, Desc: "#找对象要找什么样的人", Author: "洛洛", AuthorID: "au",
		Created: time.Unix(1797702436, 0), Likes: 93, Comments: 82, Shares: 4, Collects: 1, W: 720, H: 1280,
		Cover: "https://img.example/cover.jpg",
		Article: &dy.Article{
			ID: "7721073052260020473", Title: "找（老公）择偶标准！", ReadTime: 1,
			Abstract: "第一段文章正文。\n第二段文章正文。",
			Markdown: "第一段文章正文。\n\n第二段文章正文。",
			Topics:   []string{"找对象要找什么样的人"},
		},
	}
}

// A plain grid card of a 抖音文章 calls it 文章, shows its title instead of
// its hashtag caption, and opens the reader instead of trying to play it.
func TestDouyinArticleGridCardOpensReader(t *testing.T) {
	v := articleTestVideo()
	p := &page{title: "作品", grid: true, done: true, covers: portraitCovers, list: []*slot{{v: v}}}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 32)})
	a.img = newImages(func(string) ([]byte, error) { return nil, fmt.Errorf("offline") }, a.post)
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
	tt.Frame()
	if !a.article.open || a.article.v.ID != v.ID {
		t.Fatalf("article reader did not open: open=%v id=%q", a.article.open, a.article.v.ID)
	}
	if p.playing || a.cur() != p {
		t.Fatalf("opening an article started the video player: playing=%v page=%q", p.playing, a.cur().title)
	}
	if !tt.HasText("找（老公）择偶标准！") || !tt.HasText("第一段文章正文。") || !tt.HasText("第二段文章正文。") {
		t.Fatalf("the article reader lacks its title or text: %q", tt.Texts())
	}
	if !tt.HasText("约 1 分钟") {
		t.Fatalf("the article reader lacks its reading time: %q", tt.Texts())
	}
	if !tt.HasText("#找对象要找什么样的人") {
		t.Fatalf("the article reader lacks its topics after the text: %q", tt.Texts())
	}
	if tt.HasText("<br/>") || tt.HasText("<br>") {
		t.Fatalf("the article reader shows a literal HTML break: %q", tt.Texts())
	}
	if err := tt.Click("关闭文章"); err != nil {
		t.Fatalf("click 关闭文章: %v", err)
	}
	tt.Frame()
	if a.article.open {
		t.Fatal("closing the article reader left it open")
	}
	if !tt.HasText("文章") {
		t.Fatalf("closing the reader did not return to the works grid: %q", tt.Texts())
	}
}

// A long article's body is bounded inside the reader and scrolls all the
// way down; the title, topics and Close button stay in place.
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
	p := &page{title: "作品", grid: true, done: true, covers: portraitCovers, list: []*slot{{v: v}}}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 32)})
	tt := newTester(a)
	tt.SetSize(1200, 860)
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("无标题"); err != nil {
		t.Fatalf("click long article: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.article.open {
		t.Fatal("the long article did not open")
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

// Article text is drawn as plain selectable paragraphs, not rich-text
// paragraphs: a long paragraph with no blank line stays one whole block,
// so every line of it is laid out and shown. Headings, quotes and fenced
// code keep their own simple blocks.
func TestArticleBlocksKeepLongParagraphWhole(t *testing.T) {
	long := strings.Repeat("之后我俩也没顺理成章地聊起来，因为我那时候一直特别自卑，这个毛病怎么都改不了，但我还是想把整件事原原本本地说清楚。", 8)
	md := "# 小标题\n\n" + long + "\n\n> 第一行引用\n> 第二行引用\n\n```\nvar answer = 42\n```\n\n最后一段。"
	blocks := articleBlocks(md)
	if len(blocks) != 5 {
		t.Fatalf("articleBlocks returned %d blocks, want 5: %+v", len(blocks), blocks)
	}
	if blocks[0].kind != articleHeading || blocks[0].level != 1 || blocks[0].text != "小标题" {
		t.Fatalf("heading block = %+v", blocks[0])
	}
	if blocks[1].kind != articleParagraph || blocks[1].text != long {
		t.Fatalf("long paragraph was split or changed: got %d runes, want %d", len([]rune(blocks[1].text)), len([]rune(long)))
	}
	if blocks[2].kind != articleQuote || blocks[2].text != "第一行引用\n第二行引用" {
		t.Fatalf("quote block = %+v", blocks[2])
	}
	if blocks[3].kind != articleCode || blocks[3].text != "var answer = 42" {
		t.Fatalf("code block = %+v", blocks[3])
	}
	if blocks[4].kind != articleParagraph || blocks[4].text != "最后一段。" {
		t.Fatalf("last paragraph = %+v", blocks[4])
	}
}

// The author's posts endpoint returns the article as aweme_type 163 beside
// the videos; TA的作品 keeps it, labels it 文章, and opens its text when
// pressed rather than trying to play the background music as a video.
func TestDouyinArticleInAuthorWorksOpensReader(t *testing.T) {
	const profilePath = "/aweme/v1/web/user/profile/other/"
	c, _ := fakeDouyin(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == profilePath {
			fmt.Fprint(w, `{"status_code":0,"user":{"sec_uid":"au","nickname":"洛洛","follower_count":216,"total_favorited":1000}}`)
			return
		}
		fmt.Fprint(w, `{"status_code":0,"has_more":0,"aweme_list":[`+douyinArticleJSON+`,{"aweme_id":"w2","aweme_type":0,"desc":"普通视频","author":{"sec_uid":"au","nickname":"洛洛"},"video":{"play_addr":{"url_list":["https://x/aweme/v1/play/?id=w2"]}}}]}`)
	})
	p := stub("推荐", 1)
	p.list[0].v = dy.Video{ID: "v", Author: "洛洛", AuthorID: "au"}
	a := withRoots(&app{c: c, me: dy.User{ID: "me"}, pages: []*page{p}, posted: make(chan func(), 128)})
	a.img = newImages(func(string) ([]byte, error) { return nil, fmt.Errorf("offline") }, a.post)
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
	tt.Frame()
	if !a.article.open || a.article.v.ID != "7721073052260020473" {
		t.Fatalf("the works article did not open in the reader: open=%v id=%q", a.article.open, a.article.v.ID)
	}
	if p.playing || a.cur() != p || p.idx != 0 {
		t.Fatal("pressing an article in TA的作品 started a player")
	}
	if !tt.HasText("第一段文章正文。") {
		t.Fatalf("the works article's text is missing: %q", tt.Texts())
	}
}

// An /article/ link opens the same reader, and stepping through a list of
// works skips an article rather than opening it as a video.
func TestDouyinArticleLinkAndPlaybackSkip(t *testing.T) {
	v := articleTestVideo()
	if got := v.PageURL(); got != "https://www.douyin.com/article/7721073052260020473" {
		t.Fatalf("article PageURL = %q", got)
	}
	if !dyVideoLink.MatchString("https://www.douyin.com/article/7721073052260020473") {
		t.Fatal("an /article/ link is not recognised")
	}
	// moveVideo passes over an article when stepping towards it.
	video := dy.Video{ID: "v", PlayURL: "https://x/v.mp4"}
	p := &page{title: "作品", playing: true, list: []*slot{{v: v}, {v: video}, {v: v}}}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 32)})
	p.idx = 1
	a.moveVideo(p, 2, 1, time.Now())
	if p.idx != 1 {
		t.Fatalf("stepping onto a trailing article moved to %d, want to stay on the video at 1", p.idx)
	}
	p.idx = 3
	p.list = append(p.list, &slot{v: video})
	a.moveVideo(p, 2, -1, time.Now())
	if p.idx != 1 {
		t.Fatalf("stepping back over an article landed on %d, want the video at 1", p.idx)
	}
}
