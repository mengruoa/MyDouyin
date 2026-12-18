package hg

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseCreatorsReadsRolePortraitAndIntro(t *testing.T) {
	var vd map[string]any
	raw := `{"main_creator_users":[
		{"base_info":{"user_id":"1704676778841251","user_name":"史小叶","user_avatar":"https://p.example/a.jpg","description":"史小叶，2002年出生于四川，毕业于四川音乐学院表演系"},
		 "user_tag":{"sub_title_list":[{"text":"饰 顾蔷薇"}]}},
		{"base_info":{"user_id":"925166839279192","user_name":"一笔众生生","description":"资深编剧"},
		 "user_tag":{"sub_title_list":[{"text":"编剧"}]}},
		{"base_info":{"user_id":"1","user_name":""},"user_tag":{"sub_title_list":[{"text":"忽略"}]}}
	]}`
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&vd); err != nil {
		t.Fatal(err)
	}
	got := parseCreators(vd)
	if len(got) != 2 {
		t.Fatalf("creators = %+v", got)
	}
	if got[0].Name != "史小叶" || got[0].Role != "饰 顾蔷薇" || got[0].AvatarURL != "https://p.example/a.jpg" || got[0].UserID != "1704676778841251" || got[0].Intro == "" {
		t.Fatalf("actor = %+v", got[0])
	}
	if got[1].Name != "一笔众生生" || got[1].Role != "编剧" || got[1].Intro != "资深编剧" {
		t.Fatalf("writer = %+v", got[1])
	}
}
