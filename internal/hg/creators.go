package hg

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"douyin/internal/hg/hgsign"
)

// videoDetailPath is the single-series detail endpoint of the reading
// family. Its video_data.main_creator_users is the only place the cast and
// crew come with a portrait, a role ("饰 顾蔷薇", "编剧", "导演", "出品方")
// and the person's own introduction, as hongguo-desktop reads them.
const videoDetailPath = "/novel/player/video_detail/v1/"

// fetchSeriesCreators reads the detail endpoint and keeps its
// main_creator_users. It is best-effort: a failure leaves the series with
// the actors its other rows gave.
func (c *Client) fetchSeriesCreators(ctx context.Context, seriesID string) ([]Creator, error) {
	payload := map[string]any{
		"biz_param": map[string]any{
			"caller_scene":              "single_col",
			"detail_page_version":       1,
			"disable_digg_stat":         false,
			"disable_video_relate_book": false,
			"from_video_id":             "",
			"need_all_video_definition": false,
			"need_mp4_align":            false,
			"screen_width_px":           "1078",
			"source":                    4,
			"use_os_player":             false,
			"use_server_dns":            false,
			"video_id_type":             1,
		},
		"series_id": seriesID,
	}
	obj, err := c.readingPOST(ctx, videoDetailPath, payload)
	if err != nil {
		return nil, err
	}
	data := mapField(obj, "data")
	vd := mapField(data, "video_data")
	if vd == nil {
		if one := mapField(data, seriesID); one != nil {
			vd = mapField(one, "video_data")
		}
	}
	if vd == nil {
		return nil, errors.New("hg: detail has no video_data")
	}
	return parseCreators(vd), nil
}

// readingPOST sends one anonymous, gzipped, signed reading request.
func (c *Client) readingPOST(ctx context.Context, path string, payload any) (map[string]any, error) {
	dev, err := c.fallbackIdentity(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	wire, err := gzipBytes(raw)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	query, headers := hgsign.SignPOST(path, deviceQueryPairs(dev), now, dev.DeviceID, appVersionName, wire, nil)
	c.mu.RLock()
	base, hc := cmp.Or(c.fallbackBase, accountAPIBase), c.fallbackClient
	direct := c.cfg.Direct
	c.mu.RUnlock()
	if hc == nil {
		hc = newFallbackHTTPClient(direct)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+path+"?"+query, bytes.NewReader(wire))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	d := dev.Device
	req.Header.Set("User-Agent", fmt.Sprintf("%s/%s (Linux; U; Android %s; zh_CN; %s; Build/%s; Cronet/TTNetVersion:8d40f833 2026-03-03 QuicVersion:21ac1950 2025-11-18)",
		appPackage, appVersionCode, d.OSVersion, d.Model, d.Build))
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("x-ss-dp", appAID)
	req.Header.Set("lc", "101")
	req.Header.Set("x-reading-request", strconv.FormatInt(now, 10)+"-"+strconv.FormatInt(int64(mrand.Int32()), 10))
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hg: detail HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("hg: detail response too large")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("hg: detail response empty")
	}
	obj, err := decodeJSONObject(body)
	if err != nil {
		return nil, err
	}
	if code := jsonInt(obj, "code"); code != 0 {
		return nil, fmt.Errorf("hg: detail code %d: %s", code, stringField(obj, "message"))
	}
	return obj, nil
}

// parseCreators reads main_creator_users: base_info for the name, portrait
// and introduction, user_tag.sub_title_list[0].text for the role or job.
func parseCreators(vd map[string]any) []Creator {
	var out []Creator
	seen := map[string]struct{}{}
	for _, item := range jsonArr(vd, "main_creator_users") {
		base := mapField(item, "base_info")
		name := stringField(base, "user_name")
		if name == "" {
			name = stringField(item, "user_name")
		}
		if name == "" {
			continue
		}
		cr := Creator{
			UserID:    cmp.Or(stringField(base, "user_id"), stringField(item, "user_id")),
			Name:      name,
			AvatarURL: stringField(base, "user_avatar"),
			Intro:     strings.TrimSpace(stringField(base, "description")),
		}
		if tag := mapField(item, "user_tag"); tag != nil {
			for _, sub := range jsonArr(tag, "sub_title_list") {
				if text := stringField(sub, "text"); text != "" {
					cr.Role = text
					break
				}
			}
		}
		key := cr.UserID + "|" + cr.Name + "|" + cr.Role
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cr)
	}
	return out
}
