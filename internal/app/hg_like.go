package app

import (
	"context"
	"time"

	"douyin/internal/hg"
)

// hgLikeAPI is the signed-in account's like and interaction-state side, as
// hg.AccountService has it (internal/hg/interact.go). It is asked for by
// interface so the account fakes of other tests need not grow it.
type hgLikeAPI interface {
	SetEpisodeLike(ctx context.Context, episodeID, seriesID string, like bool) error
	InteractionState(ctx context.Context) ([]hg.InteractionItem, error)
}

// hgEnsureInteractionState reads the account's liked episodes once when a
// player opens, so its heart shows 已赞 and its count. Best-effort: a guest or
// a failure leaves the player with what the episode list gave.
func (a *app) hgEnsureInteractionState(h *hgApp) {
	if h == nil || h.auth.api == nil || !h.auth.signedIn || h.likedLoading {
		return
	}
	if h.likedGen == h.auth.gen && h.likedVids != nil && time.Since(h.likedAt) < 30*time.Second {
		return
	}
	api, ok := h.auth.api.(hgLikeAPI)
	if !ok {
		return
	}
	h.likedLoading = true
	gen := h.auth.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		items, err := api.InteractionState(ctx)
		a.post(func() {
			if a.hg != h || h.auth.gen != gen {
				return
			}
			h.likedLoading = false
			h.likedGen, h.likedAt = gen, time.Now()
			if err != nil {
				return
			}
			liked := make(map[string]bool, len(items))
			for _, it := range items {
				if it.Liked && it.VideoID != "" {
					liked[it.VideoID] = true
				}
			}
			h.likedVids = liked
		})
	}()
}

// hgSyncPlayerLike points hp's like state at its current episode: the count
// the episode list gave when the episode changed, and whether the account's
// liked list has it.
func (a *app) hgSyncPlayerLike(h *hgApp, hp *hgPlayer) {
	if hp == nil {
		return
	}
	ep, ok := hp.currentEpisode()
	if !ok {
		hp.liked, hp.likes, hp.likesEpID = false, 0, ""
		return
	}
	if hp.likesEpID != ep.ID {
		hp.likesEpID, hp.likes = ep.ID, ep.Likes
	}
	if h != nil && h.likedVids != nil {
		hp.liked = h.likedVids[ep.ID]
	}
}

// hgToggleEpisodeLike likes or unlikes the episode playing through
// articleapi/do_action, as hongguo-desktop does: action_type 3 / 4, object
// type 6 and the episode's vid, the series id in business_param.video_id.
func (a *app) hgToggleEpisodeLike(hp *hgPlayer) {
	h := a.ensureHG()
	if h == nil || hp == nil {
		return
	}
	if h.auth.api == nil || !h.auth.signedIn {
		a.toast = "登录红果账号后才能点赞"
		a.hgOpenLogin()
		return
	}
	api, ok := h.auth.api.(hgLikeAPI)
	if !ok {
		a.toast = "当前红果账号不支持点赞"
		return
	}
	ep, ok := hp.currentEpisode()
	if !ok || ep.ID == "" || hp.likeBusy {
		return
	}
	want := !hp.liked
	hp.likeBusy = true
	gen, seriesID := h.auth.gen, hp.series.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := api.SetEpisodeLike(ctx, ep.ID, seriesID, want)
		a.post(func() {
			if a.hg != h || h.auth.gen != gen {
				return
			}
			hp.likeBusy = false
			if err != nil {
				a.toast = "点赞失败：" + err.Error()
				return
			}
			if h.likedVids == nil {
				h.likedVids = map[string]bool{}
			}
			h.likedVids[ep.ID] = want
			if cur, ok := hp.currentEpisode(); ok && cur.ID == ep.ID {
				hp.liked = want
				if want {
					hp.likes++
				} else if hp.likes > 0 {
					hp.likes--
				}
			}
			a.toast = onOff(want, "已点赞", "已取消点赞")
		})
	}()
}
