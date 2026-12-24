package bili

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// appSpacePlace reads a user's IP属地 from the App space API PiliPlus uses
// (GET app.bilibili.com/x/v2/space): data.card.space_tag has a location tag
// whose title is "IP属地：河南". The endpoint only includes that tag when
// the request carries a valid App access_key signed with the App key the
// token was issued for (our TV/HD QR login uses tvAuthAppKey), so a Web
// cookie alone or the old /x/space/wbi/acc/info ip_location field (no longer
// returned) cannot show it.
func (c *Client) appSpacePlace(ctx context.Context, mid int64) (string, error) {
	if mid <= 0 {
		return "", errors.New("bili: invalid uploader mid")
	}
	accessKey := c.ensureAppToken(ctx)
	if accessKey == "" {
		return "", errors.New("bili: no App access_key")
	}
	params := map[string]string{
		"build":      "8430300",
		"version":    "8.43.0",
		"c_locale":   "zh_CN",
		"channel":    "master",
		"mobi_app":   "android",
		"platform":   "android",
		"s_locale":   "zh_CN",
		"statistics": `{"appId":1,"platform":3,"version":"8.43.0","abtest":""}`,
		"vmid":       strconv.FormatInt(mid, 10),
		"access_key": accessKey,
		"ts":         strconv.FormatInt(c.now().Unix(), 10),
	}
	endpoint := strings.TrimRight(c.appBaseURL, "/") + "/x/v2/space?" + signAppParams(params, tvAuthAppKey, tvAuthAppSec)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", appFeedUA)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", errors.New("bili: space HTTP " + strconv.Itoa(resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONBodyBytes))
	if err != nil {
		return "", err
	}
	var env struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Card struct {
				Place    string `json:"place"`
				SpaceTag []struct {
					Type  string `json:"type"`
					Title string `json:"title"`
				} `json:"space_tag"`
			} `json:"card"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return "", err
	}
	if env.Code != 0 {
		return "", &apiError{Code: env.Code, Message: strings.TrimSpace(env.Message)}
	}
	for _, tag := range env.Data.Card.SpaceTag {
		title := strings.TrimSpace(tag.Title)
		if tag.Type == "location" || strings.Contains(title, "IP属地") {
			place := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(title, "IP属地："), "IP属地:"))
			if place != "" {
				return place, nil
			}
		}
	}
	return strings.TrimSpace(env.Data.Card.Place), nil
}
