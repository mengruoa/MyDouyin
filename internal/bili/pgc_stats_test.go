package bili

import (
	"context"
	"testing"
)

// PGC puts engagement counters on the season (coins, likes, favorite, share,
// reply, views, danmakus), not on the episode archive. Keep them with the
// season so the players show real counts for 番剧 and 电影.
func TestPGCSeasonDetailReadsStat(t *testing.T) {
	body := `{"code":0,"result":{"season_id":47836,"media_id":1,"type":1,"title":"测试番剧","rating":{"score":9.7},"stat":{"coins":789,"danmakus":345,"favorite":23456,"favorites":99999,"likes":12345,"reply":678,"share":90,"views":987654},"episodes":[{"id":1001,"aid":1,"cid":2001,"bvid":"BV1ep1000001","title":"1","long_title":"第一话","duration":1440000}]}}`
	c, _ := pgcTestServer(t, map[string]string{"/pgc/view/web/season": body})
	s, err := c.PGCSeasonDetail(context.Background(), 47836, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := Stat{View: 987654, Danmaku: 345, Reply: 678, Like: 12345, Coin: 789, Favorite: 23456, Share: 90}
	if s.Stat != want {
		t.Fatalf("PGC stat = %+v, want %+v", s.Stat, want)
	}
	if s.Score != "9.7" {
		t.Fatalf("PGC score = %q, want 9.7", s.Score)
	}
}

// Every tier from 1080P+ upward is a 大会员 tier. NeedVIP still records
// whether this request lacks access to it, while RequiresVIP lets a picker
// keep the crown even when the viewer is a member or borrowed a VIP stream.
func TestPlayURLMarksVIPTiersForEveryone(t *testing.T) {
	const body = `{"quality":80,"timelength":1000,"accept_quality":[112,80,64],"accept_description":["高清 1080P+","高清 1080P","高清 720P"],"dash":{"video":[{"id":80,"baseUrl":"https://cdn/80.m4s","bandwidth":1,"segment_base":{"initialization":"0-9","index_range":"10-99"}}]}}`
	c := New(Config{})
	for _, tc := range []struct {
		name               string
		loggedIn, isVIP    bool
		needVIP, needLogin bool
	}{
		{"guest", false, false, true, true},
		{"signed in without VIP", true, false, true, false},
		{"VIP member", true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pb, err := c.parsePlayURLPayload([]byte(body), "BV1vip0000001", 1, 64, defaultReferer, tc.loggedIn, tc.isVIP, false)
			if err != nil {
				t.Fatal(err)
			}
			var vip, free *QualityOption
			for i := range pb.AcceptQualities {
				switch pb.AcceptQualities[i].QN {
				case 112:
					vip = &pb.AcceptQualities[i]
				case 64:
					free = &pb.AcceptQualities[i]
				}
			}
			if vip == nil || free == nil {
				t.Fatalf("qualities = %+v, want 112 and 64", pb.AcceptQualities)
			}
			if !vip.RequiresVIP || vip.NeedVIP != tc.needVIP || vip.NeedLogin != tc.needLogin {
				t.Fatalf("1080P+ = %+v, want RequiresVIP true NeedVIP %v NeedLogin %v", *vip, tc.needVIP, tc.needLogin)
			}
			if free.RequiresVIP || free.NeedVIP || free.NeedLogin {
				t.Fatalf("720P = %+v, want a free tier", *free)
			}
		})
	}
}
