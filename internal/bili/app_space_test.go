package bili

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAppSpacePlaceReadsSpaceTagLocation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/x/v2/space" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("vmid") != "3706959035369674" || q.Get("access_key") != "test-token" || q.Get("appkey") != tvAuthAppKey || q.Get("sign") == "" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent")
		}
		fmt.Fprint(w, `{"code":0,"message":"OK","data":{"card":{"name":"爱吃咸口菜","place":"","space_tag":[
			{"type":"school","title":"某大学"},
			{"type":"location","title":"IP属地：河南"}
		]}}}`)
	}))
	defer srv.Close()
	c := New(Config{AppBaseURL: srv.URL, ProfileDir: t.TempDir(), Direct: true})
	c.SetSession(Session{AccessKey: "test-token", AppTokenExpiresAt: time.Now().Add(time.Hour), DedeUserID: "1716435489"})
	place, err := c.appSpacePlace(context.Background(), 3706959035369674)
	if err != nil || place != "河南" {
		t.Fatalf("appSpacePlace = %q, %v", place, err)
	}
}
