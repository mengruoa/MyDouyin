package dy

import (
	"regexp"
	"strconv"
	"strings"
)

// Douyin's article editor writes each picture as Markdown with its original
// size after the address: ![](https://…jpeg?… width=2340 height=1080).
// CommonMark reads everything up to the closing parenthesis as the address,
// spaces included, so neither the picture nor the syntax is recognised.
// articleImage takes the address apart from that trailing size; an already
// valid Markdown picture, or one in <angle brackets>, matches too.
var articleImage = regexp.MustCompile(`!\[([^\]]*)\]\(\s*(?:<(https?://[^>]+)>|(https?://[^\s)]+))([^)]*)\)`)

var articleImageSize = regexp.MustCompile(`(?:width=(\d+)[\s,;]+height=(\d+))|(?:height=(\d+)[\s,;]+width=(\d+))`)

var (
	articleQuotePrefix     = regexp.MustCompile(`^((?:[ \t]*>[ \t]?)+)(.*)$`)
	articleStandaloneImage = regexp.MustCompile(`^!\[[^\]]*\]\([^)]+\)$`)
)

// normalizeArticleImages leaves each article picture as plain, valid
// Markdown, ![](address), which the Markdown view can draw through LoadImage.
// It also puts every picture in a paragraph of its own: Douyin's editor may
// put a picture line directly before text in a quote, and Markdown renders a
// picture sharing a paragraph with text only as its alt text.
func normalizeArticleImages(md string) string {
	md = articleImage.ReplaceAllStringFunc(md, func(raw string) string {
		m := articleImage.FindStringSubmatch(raw)
		url := m[2]
		if url == "" {
			url = m[3]
		}
		return "![" + m[1] + "](" + url + ")"
	})
	lines := strings.Split(md, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		prefix, content := "", line
		if m := articleQuotePrefix.FindStringSubmatch(line); m != nil {
			prefix, content = m[1], strings.TrimSpace(m[2])
		} else {
			content = strings.TrimSpace(line)
		}
		if !articleStandaloneImage.MatchString(content) {
			out = append(out, line)
			continue
		}
		if prefix != "" {
			blank := strings.TrimRight(prefix, " \t")
			out = append(out, blank, prefix+content, blank)
		} else {
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			out = append(out, content, "")
		}
	}
	return strings.Join(out, "\n")
}

// articlePhotos is the article's pictures in reading order, with the size
// Douyin wrote when present. A picture inside a quote or list is included.
func articlePhotos(md string) []Photo {
	var out []Photo
	for _, m := range articleImage.FindAllStringSubmatch(md, -1) {
		url := m[2]
		if url == "" {
			url = m[3]
		}
		url = strings.TrimSpace(url)
		if url == "" {
			continue
		}
		p := Photo{URL: url, FallbackURL: url, DownloadURL: url}
		if size := articleImageSize.FindStringSubmatch(m[4]); size != nil {
			if size[1] != "" {
				p.W, _ = strconv.Atoi(size[1])
				p.H, _ = strconv.Atoi(size[2])
			} else {
				p.W, _ = strconv.Atoi(size[4])
				p.H, _ = strconv.Atoi(size[3])
			}
		}
		out = append(out, p)
	}
	return out
}
