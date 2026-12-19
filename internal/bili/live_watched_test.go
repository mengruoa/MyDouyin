package bili

import "testing"

func TestParseLiveWatchedChange(t *testing.T) {
	ev, ok := parseLiveCommand([]byte(`{"cmd":"WATCHED_CHANGE","data":{"num":12345,"text_small":"12345","text_large":"1.2万人看过"}}`))
	if !ok || ev.Kind != LiveEventWatched || ev.Text != "1.2万人看过" {
		t.Fatalf("WATCHED_CHANGE = %+v, %v", ev, ok)
	}
	if _, ok := parseLiveCommand([]byte(`{"cmd":"WATCHED_CHANGE","data":{}}`)); ok {
		t.Fatal("empty WATCHED_CHANGE decoded")
	}
}
