package dy

import (
	"encoding/json"
	"strings"
	"testing"
)

// Douyin returns 抖音文章 beside videos in an author's posts (aweme_type
// 163): article_info carries the title and a JSON string whose markdown is
// the text, while video.play_addr is only the background music. It is a
// readable post, not a playable video, and videos() must keep it.
func TestVideosKeepsDouyinArticle(t *testing.T) {
	raw := `{
		"aweme_id":"7721073052260020473",
		"aweme_type":163,
		"desc":"#找对象要找什么样的人",
		"preview_title":"找（老公）择偶标准！",
		"create_time":1797702436,
		"author":{"nickname":"洛洛","uid":"1043889080511322","sec_uid":"MS4wLjABAAAAexample"},
		"statistics":{"digg_count":93,"comment_count":82,"collect_count":1,"share_count":4},
		"text_extra":[{"type":1,"hashtag_name":"找对象要找什么样的人","start":0,"end":11}],
		"article_info":{
			"article_id":"7721073052260020473",
			"article_title":"找（老公）择偶标准！",
			"read_time":1,
			"article_content":"{\"long_article_abstract\":\"1.有上进心\\n2.体贴温柔\",\"markdown\":\"1.有上进心\\n\\n2.体贴温柔\\n\\n<br/>\"}"
		},
		"video":{
			"cover":{"url_list":["https://img.example/cover.jpg"],"width":720,"height":1280},
			"origin_cover":{"url_list":["https://img.example/cover.jpg"]},
			"play_addr":{"url_list":["https://sf.example/background.mp3"],"width":720,"height":1280},
			"duration":0
		}
	}`
	var a aweme
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}
	vs := videos([]aweme{a})
	if len(vs) != 1 {
		t.Fatalf("videos() kept %d entries for an article, want 1", len(vs))
	}
	v := vs[0]
	if !v.IsArticle() || v.IsAlbum() || v.AwemeType != 163 {
		t.Fatalf("article parsed as type=%d article=%v album=%v", v.AwemeType, v.IsArticle(), v.IsAlbum())
	}
	art := v.Article
	if art.ID != "7721073052260020473" || art.Title != "找（老公）择偶标准！" || art.ReadTime != 1 {
		t.Fatalf("article metadata = %+v", art)
	}
	if !strings.Contains(art.Markdown, "1.有上进心") || !strings.Contains(art.Markdown, "2.体贴温柔") || !strings.Contains(art.Abstract, "2.体贴温柔") {
		t.Fatalf("article text: markdown=%q abstract=%q", art.Markdown, art.Abstract)
	}
	if strings.Contains(strings.ToLower(art.Markdown), "<br") || strings.HasSuffix(art.Markdown, "\n") {
		t.Fatalf("the article's HTML break was left in its text: %q", art.Markdown)
	}
	if len(art.Topics) != 1 || art.Topics[0] != "找对象要找什么样的人" {
		t.Fatalf("article topics = %q", art.Topics)
	}
	if v.ID != "7721073052260020473" || v.Author != "洛洛" || v.Likes != 93 || v.Comments != 82 || v.Shares != 4 || v.Collects != 1 {
		t.Fatalf("article video fields = %+v", v)
	}
	if v.Cover != "https://img.example/cover.jpg" || v.W != 720 || v.H != 1280 {
		t.Fatalf("article cover %q %dx%d", v.Cover, v.W, v.H)
	}
	if got, want := v.PageURL(), "https://www.douyin.com/article/7721073052260020473"; got != want {
		t.Fatalf("PageURL = %q, want %q", got, want)
	}
}

// HTML breaks inside the body become line breaks, while the trailing one
// Douyin's editor appends leaves no literal tag and no blank tail.
func TestCleanArticleMarkdownBreaks(t *testing.T) {
	got := cleanArticleMarkdown("第一段<br>第二行<BR />\n\n第三段\n\n<br/>")
	if want := "第一段\n第二行\n\n\n第三段"; got != want {
		t.Fatalf("cleanArticleMarkdown = %q, want %q", got, want)
	}
	if strings.Contains(strings.ToLower(got), "<br") {
		t.Fatalf("a break tag survived: %q", got)
	}
}

// An article with plain (non-JSON) content or only a preview title still
// parses, taking its fallback title and body.
func TestArticlePlainContentAndFallbackTitle(t *testing.T) {
	var a aweme
	if err := json.Unmarshal([]byte(`{"aweme_id":"42","aweme_type":163,"desc":"一段标题","article_info":{"article_content":"第一段\n第二段"}}`), &a); err != nil {
		t.Fatal(err)
	}
	vs := videos([]aweme{a})
	if len(vs) != 1 || !vs[0].IsArticle() {
		t.Fatalf("plain article not kept: %+v", vs)
	}
	art := vs[0].Article
	if art.ID != "42" || art.Title != "一段标题" || art.Markdown != "第一段\n第二段" || art.Abstract != art.Markdown {
		t.Fatalf("plain article = %+v", art)
	}
}

// Douyin writes a picture's original size after its URL inside the Markdown
// destination: ![](https://… width=2340 height=1080). That is not valid
// Markdown until the size is removed; the pictures are also collected in
// reading order for the slideshow player, including one inside a quote.
// Text-only articles fall back to their cover for the player's single slide.
func TestArticleImagesAreCollectedAndNormalized(t *testing.T) {
	const first = "https://p3-sign.douyinpic.com/tos-cn-i-0813c000-ce/a~tplv-dy-long-article:0:0.jpeg?lk3s=138a59ce&x-expires=1798941600&x-signature=a%2Bb%3D&from=327834062"
	const second = "https://p26-sign.douyinpic.com/tos-cn-i-0813c000-ce/b~tplv-dy-long-article:0:0.jpeg?lk3s=138a59ce&x-expires=1798941600&x-signature=c%2Bd%3D&from=327834062"
	md := "![](" + first + " width=2340 height=1080)\n\n正文\n\n> ![](<" + second + "> width=1280 height=720)\n> 引用"
	raw, err := json.Marshal(map[string]any{
		"aweme_id": "42", "aweme_type": 163,
		"article_info": map[string]any{
			"article_id": "42", "article_title": "有图的文章",
			"article_content": mustJSON(t, map[string]any{"markdown": md}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var a aweme
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	vs := videos([]aweme{a})
	if len(vs) != 1 || !vs[0].IsArticle() {
		t.Fatalf("article with pictures not kept: %+v", vs)
	}
	art := vs[0].Article
	if strings.Contains(art.Markdown, "width=") || strings.Contains(art.Markdown, "height=") {
		t.Fatalf("picture sizes were left in the Markdown destination: %q", art.Markdown)
	}
	if !strings.Contains(art.Markdown, "![]("+first+")") || !strings.Contains(art.Markdown, ">\n> ![]("+second+")\n>\n> 引用") {
		t.Fatalf("normalized Markdown did not make each picture its own paragraph: %q", art.Markdown)
	}
	if len(art.Images) != 2 {
		t.Fatalf("article images = %+v, want 2", art.Images)
	}
	if art.Images[0].URL != first || art.Images[0].W != 2340 || art.Images[0].H != 1080 {
		t.Fatalf("first image = %+v", art.Images[0])
	}
	if art.Images[1].URL != second || art.Images[1].W != 1280 || art.Images[1].H != 720 {
		t.Fatalf("quoted second image = %+v", art.Images[1])
	}
	var plain aweme
	if err := json.Unmarshal([]byte(`{"aweme_id":"43","aweme_type":163,"article_info":{"article_title":"纯文字","article_content":"只有文字"},"video":{"cover":{"url_list":["https://img.example/cover.jpg"],"width":720,"height":1280}}}`), &plain); err != nil {
		t.Fatal(err)
	}
	if pv := videos([]aweme{plain}); len(pv) != 1 || len(pv[0].Article.Images) != 1 || pv[0].Article.Images[0].URL != "https://img.example/cover.jpg" {
		t.Fatalf("text-only article should fall back to its cover, got %+v", pv)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
