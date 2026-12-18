package hg

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestSetEpisodeLikePostsTheArticleAction(t *testing.T) {
	s, f := signedIn(t)
	s.likeBase = s.apiBase
	var body map[string]any
	f.handle("/novel/articleapi/do_action/v1/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		body = readGzipJSON(t, r)
		writeJSON(w, map[string]any{"code": 0, "data": nil, "action_cnt_data": map[string]any{"7400000000000000002": 0}})
	})
	if err := s.SetEpisodeLike(context.Background(), "7400000000000000002", "7300000000000000001", true); err != nil {
		t.Fatalf("like: %v", err)
	}
	if got := fmt.Sprint(body["action_type"]); got != "3" {
		t.Fatalf("like action_type = %s", got)
	}
	if fmt.Sprint(body["object_type"]) != "6" || body["object_id"] != "7400000000000000002" {
		t.Fatalf("object = %v / %v", body["object_type"], body["object_id"])
	}
	bp, _ := body["business_param"].(map[string]any)
	if bp["video_id"] != "7300000000000000001" || fmt.Sprint(bp["book_id"]) != "0" {
		t.Fatalf("business_param = %#v", bp)
	}
	shark, _ := bp["shark_param"].(map[string]any)
	if shark["enter_from"] != "MainFragmentActivity" {
		t.Fatalf("shark_param = %#v", shark)
	}
	if err := s.SetEpisodeLike(context.Background(), "7400000000000000002", "7300000000000000001", false); err != nil {
		t.Fatalf("unlike: %v", err)
	}
	if fmt.Sprint(body["action_type"]) != "4" {
		t.Fatalf("unlike action_type = %v", body["action_type"])
	}
}

func TestInteractionStateParsesLikedVideos(t *testing.T) {
	s, f := signedIn(t)
	s.likeBase = s.apiBase
	f.handle("/reading/ugc/action/mget/v", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("action_type") != "3" || q.Get("count") != "100" || q.Get("offset") != "0" || q.Get("object_type_list") != "6,15,10" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"mixed_data_list": []any{
			map[string]any{"video_data": map[string]any{
				"vid": "7400000000000000002", "series_id": "7300000000000000001",
				"user_digg": true, "digged_count": 42,
				"video_detail": map[string]any{"followed": true, "followed_cnt": 9, "series_title": "剧"},
			}},
			map[string]any{"video_data": map[string]any{
				"vid": "7400000000000000003", "series_id": "7300000000000000001",
				"user_digg": false, "digged_count": 7,
			}},
		}}})
	})
	items, err := s.InteractionState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || !items[0].Liked || items[0].DiggCount != 42 || !items[0].Followed || items[0].FollowCount != 9 || items[0].SeriesTitle != "剧" {
		t.Fatalf("items = %+v", items)
	}
	if items[1].Liked || items[1].DiggCount != 7 {
		t.Fatalf("second item = %+v", items[1])
	}
}
