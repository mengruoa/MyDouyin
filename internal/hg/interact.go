package hg

import (
	"context"
	"errors"
	"net/http"
)

// lqAPIBase is the reading-family origin of the like and interaction
// endpoints, as hongguo-desktop's hongguo-api uses for them.
var lqAPIBase = "https://api5-normal-lq.fqnovel.com"

func (s *AccountService) interactionBase() string {
	if s.likeBase != "" {
		return s.likeBase
	}
	return lqAPIBase
}

// InteractionItem is one video's interaction state as /reading/ugc/action/mget/v
// gives it: whether this account liked the episode, how many liked it, and
// whether the series is followed.
type InteractionItem struct {
	VideoID     string
	SeriesID    string
	Liked       bool
	DiggCount   int64
	Followed    bool
	FollowCount int64
	SeriesTitle string
}

// SetEpisodeLike likes (3) or unlikes (4) the episode of the series: the
// articleapi do_action shape hongguo-desktop sends. Only a signed-in account
// can write; the action is not retried, as a repeat could undo the first.
func (s *AccountService) SetEpisodeLike(ctx context.Context, episodeID, seriesID string, like bool) error {
	if episodeID == "" || seriesID == "" {
		return errors.New("缺少分集或剧集编号")
	}
	sess, _ := s.snapshot()
	if sess == nil {
		return ErrNotLoggedIn
	}
	action := 4
	if like {
		action = 3
	}
	payload := map[string]any{
		"action_category":      1,
		"action_reason_remark": "like_click",
		"action_type":          action,
		"business_param": map[string]any{
			"book_id":          0,
			"has_aigc_content": false,
			"modify_count":     0,
			"shark_param": map[string]any{
				"enter_from":    "MainFragmentActivity",
				"page_list":     "MainFragmentActivity",
				"previous_page": "",
			},
			"video_id": seriesID,
		},
		"object_id":   episodeID,
		"object_type": 6,
	}
	_, err := s.callWithBase(ctx, s.interactionBase(), sess, http.MethodPost, "/novel/articleapi/do_action/v1/", nil, payload, nil)
	return err
}

// InteractionState reads the account's interaction state list (liked
// episodes and followed series, the newest hundred) to show 已赞 / 已追 when
// a player opens. A guest has none.
func (s *AccountService) InteractionState(ctx context.Context) ([]InteractionItem, error) {
	sess, _ := s.snapshot()
	if sess == nil {
		return nil, ErrNotLoggedIn
	}
	params := [][2]string{
		{"action_type", "3"},
		{"count", "100"},
		{"offset", "0"},
		{"object_type_list", "6,15,10"},
	}
	obj, err := s.callWithBase(ctx, s.interactionBase(), sess, http.MethodGet, "/reading/ugc/action/mget/v", params, nil, nil)
	if err != nil {
		return nil, err
	}
	return parseInteractionState(obj), nil
}

func parseInteractionState(obj map[string]any) []InteractionItem {
	data := mapField(obj, "data")
	var out []InteractionItem
	for _, row := range jsonArr(data, "mixed_data_list") {
		vd := mapField(row, "video_data")
		if vd == nil {
			continue
		}
		vid := stringField(vd, "vid")
		if vid == "" {
			continue
		}
		detail := mapField(vd, "video_detail")
		liked := boolField(vd, "user_digg")
		if !liked {
			if ua := mapField(vd, "user_action"); ua != nil {
				liked = boolField(ua, "user_digg")
			}
		}
		followed := boolField(vd, "followed")
		if !followed && detail != nil {
			followed = boolField(detail, "followed")
			if !followed {
				if ua := mapField(detail, "user_action"); ua != nil {
					followed = boolField(ua, "followed")
				}
			}
		}
		out = append(out, InteractionItem{
			VideoID:     vid,
			SeriesID:    stringField(vd, "series_id"),
			Liked:       liked,
			DiggCount:   jsonInt(vd, "digged_count"),
			Followed:    followed,
			FollowCount: jsonInt(detail, "followed_cnt"),
			SeriesTitle: stringField(detail, "series_title"),
		})
	}
	return out
}
