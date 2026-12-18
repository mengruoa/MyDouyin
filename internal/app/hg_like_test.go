package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"douyin/internal/hg"
)

type likeHGAccount struct {
	*fakeHGAccount
	mu    sync.Mutex
	state []hg.InteractionItem
	calls []string
}

func (f *likeHGAccount) InteractionState(context.Context) ([]hg.InteractionItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]hg.InteractionItem(nil), f.state...), nil
}

func (f *likeHGAccount) SetEpisodeLike(_ context.Context, episodeID, seriesID string, like bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, episodeID+"|"+seriesID+"|"+onOff(like, "like", "unlike"))
	return nil
}

func TestHGShellLikeUsesTheArticleAction(t *testing.T) {
	svc := &playerStubHGService{
		resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
			return hg.Playback{EpisodeID: epID, Duration: 120 * time.Second,
				Streams: []hg.Stream{{Definition: "1080p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4"}}}, nil
		},
	}
	a, tt, _, _ := newHGPlayerTestEnv(t, svc, 120*time.Second)
	base := &fakeHGAccount{loggedIn: true, account: hg.Account{UserID: "1", BizUserID: "7001", Name: "甲"}}
	acct := &likeHGAccount{fakeHGAccount: base, state: []hg.InteractionItem{{VideoID: "e1", Liked: true, DiggCount: 5}}}
	a.newHGAccount = func(hg.Service) hgAccountAPI { return acct }
	a.switchMode(modeHongguo)
	tt.Frame()
	a.hgRestoreAuth()
	a.hgOpenPlayer(hg.Series{ID: "s", Title: "剧", EpisodeCount: 2}, []hg.Episode{
		{ID: "e1", Index: 1, Duration: 120 * time.Second, Likes: 5},
		{ID: "e2", Index: 2, Duration: 120 * time.Second},
	}, 0)
	waitUntil(t, a, tt, "episode playing", func() bool {
		return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading
	})
	a.playerShell = true
	hp := a.hg.player
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	tt.Frame()
	waitUntil(t, a, tt, "the liked state read", func() bool { return hp.liked })
	if hp.likes != 5 {
		t.Fatalf("likes = %d, want the episode's 5", hp.likes)
	}
	if err := tt.Click("取消点赞"); err != nil {
		t.Fatalf("click the like button: %v %q", err, tt.Texts())
	}
	waitUntil(t, a, tt, "the unlike call", func() bool {
		acct.mu.Lock()
		defer acct.mu.Unlock()
		return len(acct.calls) == 1
	})
	acct.mu.Lock()
	call := acct.calls[0]
	acct.mu.Unlock()
	if call != "e1|s|unlike" {
		t.Fatalf("call = %q", call)
	}
	waitUntil(t, a, tt, "the unlike applied", func() bool { return !hp.liked && hp.likes == 4 })
	if hp.liked || hp.likes != 4 {
		t.Fatalf("after unlike: liked=%v likes=%d", hp.liked, hp.likes)
	}
}
