package app

import (
	"fmt"
	"strings"

	"douyin/internal/hg"
)

func infoTitle(s string) string {
	s = strings.TrimSpace(strings.Split(strings.TrimSpace(s), "\n")[0])
	r := []rune(s)
	if len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

// douyinPlaybackInfo describes the 抖音 slot's source and decoder for 视频信息.
func (a *app) douyinPlaybackInfo(s *slot) []shellInfoRow {
	if s == nil {
		return nil
	}
	v := s.v
	var rows []shellInfoRow
	if title := infoTitle(v.Desc); title != "" {
		rows = append(rows, shellInfoRow{Label: "视频标题", Value: title})
	}
	if v.ID != "" {
		rows = append(rows, shellInfoRow{Label: "视频 ID", Value: v.ID})
	}
	if v.Live != nil {
		rows = append(rows,
			shellInfoRow{Label: "直播状态", Value: fmt.Sprintf("房间 %s", v.Live.WebRID)},
			shellInfoRow{Label: "播放器后端", Value: fmt.Sprintf("%T", s.vp)},
		)
		return rows
	}
	state := "播放中"
	switch {
	case s.loading || s.vp == nil:
		state = "加载中"
	case a.paused:
		state = "已暂停"
	}
	rows = append(rows, shellInfoRow{Label: "加载状态", Value: state})
	q := videoQuality(v, a.quality)
	name := q.Name
	if name == "" {
		name = "智能"
	}
	rows = append(rows, shellInfoRow{Label: "实际清晰度", Value: name})
	if v.W > 0 && v.H > 0 {
		rows = append(rows, shellInfoRow{Label: "源视频尺寸", Value: fmt.Sprintf("%d × %d", v.W, v.H)})
	}
	if q.Size > 0 {
		rows = append(rows, shellInfoRow{Label: "视频文件大小", Value: infoBytes(q.Size)})
	}
	rawURL := strings.TrimSpace(q.URL)
	if rawURL == "" {
		rawURL = v.PlayURL
	}
	backups := len(q.BackupURLs)
	if backups == 0 {
		backups = len(v.PlayBackupURLs)
	}
	rows = append(rows,
		shellInfoRow{Label: "媒体地址", Value: infoURLHost(rawURL)},
		shellInfoRow{Label: "备用线路", Value: fmt.Sprintf("%d 条", backups)},
	)
	if s.vp != nil {
		rows = append(rows, videoBackendRows(s.vp)...)
	}
	dmState := "关闭"
	if !a.dmOff {
		dmState = "开启"
	}
	rows = append(rows, shellInfoRow{Label: "弹幕", Value: fmt.Sprintf("%s · 已载入 %d 条", dmState, len(s.danmaku))})
	return rows
}

// hgPlaybackInfo describes 红果's resolved stream and decoder.
func (a *app) hgPlaybackInfo(hp *hgPlayer) []shellInfoRow {
	if hp == nil {
		return nil
	}
	var rows []shellInfoRow
	if title := strings.TrimSpace(hp.series.Title); title != "" {
		rows = append(rows, shellInfoRow{Label: "短剧名称", Value: title})
	}
	if ep, ok := hp.currentEpisode(); ok {
		rows = append(rows, shellInfoRow{Label: "当前剧集", Value: fmt.Sprintf("第 %d 集 · %s", hp.episodeNumber(hp.epIdx), strings.TrimSpace(ep.Title))})
		if ep.ID != "" {
			rows = append(rows, shellInfoRow{Label: "剧集 ID", Value: ep.ID})
		}
	}
	state := "播放中"
	switch {
	case hp.errInfo.Kind != hg.ErrKindNone:
		state = "错误：" + hp.errInfo.Message
	case hp.loading || hp.pl.vp == nil:
		state = "加载中"
	case hp.paused:
		state = "已暂停"
	}
	rows = append(rows, shellInfoRow{Label: "加载状态", Value: state})
	streams := hg.PlayableStreams(hp.pb)
	var chosen hg.Stream
	if len(streams) > 0 {
		chosen = streams[0]
		want := strings.TrimSpace(hp.quality)
		if want != "" && want != "智能" {
			for _, st := range streams {
				if strings.EqualFold(st.Definition, want) || strings.EqualFold(st.Quality, want) {
					chosen = st
					break
				}
			}
		}
		transport := "直链"
		if chosen.HLS {
			transport = "HLS"
		} else if chosen.Dash {
			transport = "DASH"
		}
		if chosen.Protected {
			transport += " · 加密"
		}
		rows = append(rows, shellInfoRow{Label: "流类型", Value: transport})
		if label := strings.TrimSpace(hgFirstNonEmpty(chosen.Definition, chosen.Quality)); label != "" {
			rows = append(rows, shellInfoRow{Label: "实际清晰度", Value: label})
		}
		if chosen.Codec != "" {
			rows = append(rows, shellInfoRow{Label: "视频编码", Value: chosen.Codec})
		}
		if chosen.Width > 0 && chosen.Height > 0 {
			rows = append(rows, shellInfoRow{Label: "源视频尺寸", Value: fmt.Sprintf("%d × %d", chosen.Width, chosen.Height)})
		}
		if chosen.Bitrate > 0 {
			rows = append(rows, shellInfoRow{Label: "视频码率", Value: infoBitrate(int(chosen.Bitrate))})
		}
		if chosen.Size > 0 {
			rows = append(rows, shellInfoRow{Label: "视频文件大小", Value: infoBytes(chosen.Size)})
		}
		rows = append(rows,
			shellInfoRow{Label: "媒体地址", Value: infoURLHost(chosen.URL)},
			shellInfoRow{Label: "可选线路", Value: fmt.Sprintf("%d 条", len(streams))},
		)
	}
	if hp.pb.VideoID != "" {
		rows = append(rows, shellInfoRow{Label: "视频 ID", Value: hp.pb.VideoID})
	}
	if hp.pb.AudioURL != "" {
		rows = append(rows, shellInfoRow{Label: "音频地址", Value: infoURLHost(hp.pb.AudioURL)})
	}
	if hp.pl.vp != nil {
		rows = append(rows, videoBackendRows(hp.pl.vp)...)
	}
	dmState := "关闭"
	if !a.dmOff {
		dmState = "开启"
	}
	rows = append(rows, shellInfoRow{Label: "弹幕", Value: fmt.Sprintf("%s · 已载入 %d 条", dmState, len(hp.danmaku))})
	return rows
}

// biliPlaybackInfo describes B站's selected DASH / durl tracks, container,
// and the decoder actually presenting them.
func (a *app) biliPlaybackInfo(bp *biliPlayer) []shellInfoRow {
	if bp == nil {
		return nil
	}
	var rows []shellInfoRow
	if ep, ok := bp.currentPGCEpisode(); ok {
		rows = append(rows,
			shellInfoRow{Label: "当前剧集", Value: pgcEpisodeLabel(ep)},
			shellInfoRow{Label: "EPID", Value: fmt.Sprintf("%d", ep.EPID)},
		)
	}
	if bp.video.BVID != "" {
		rows = append(rows, shellInfoRow{Label: "BV 号", Value: bp.video.BVID})
	}
	if bp.video.AID > 0 || bp.video.CID > 0 {
		rows = append(rows, shellInfoRow{Label: "AID / CID", Value: fmt.Sprintf("%d / %d", bp.video.AID, bp.currentCID())})
	}
	state := "播放中"
	switch {
	case bp.errMsg != "":
		state = "错误：" + bp.errMsg
	case bp.loading || bp.pl.vp == nil:
		state = "加载中"
	case bp.seeking:
		state = "跳转中"
	case bp.paused:
		state = "已暂停"
	}
	rows = append(rows, shellInfoRow{Label: "加载状态", Value: state})
	pb := bp.pb
	if pb.Quality > 0 || pb.QualityLabel != "" {
		rows = append(rows, shellInfoRow{Label: "清晰度代码", Value: fmt.Sprintf("%d · %s", pb.Quality, strings.TrimSpace(pb.QualityLabel))})
	}
	switch {
	case pb.DASH != nil && len(pb.DASH.Video.URLs) > 0:
		v := pb.DASH.Video
		rows = append(rows,
			shellInfoRow{Label: "流类型", Value: "DASH（音视频分离）"},
			shellInfoRow{Label: "视频轨道", Value: fmt.Sprintf("qn=%d · %s", v.ID, v.Codecs)},
			shellInfoRow{Label: "视频码率", Value: infoBitrate(v.Bandwidth)},
		)
		if v.Width > 0 && v.Height > 0 {
			rows = append(rows, shellInfoRow{Label: "流分辨率", Value: fmt.Sprintf("%d × %d", v.Width, v.Height)})
		}
		if v.FrameRate != "" {
			rows = append(rows, shellInfoRow{Label: "视频帧率", Value: v.FrameRate})
		}
		rows = append(rows, shellInfoRow{Label: "视频地址", Value: fmt.Sprintf("%s · %d 条线路", infoURLHost(v.URLs[0]), len(v.URLs))})
		if au := pb.DASH.Audio; au != nil && len(au.URLs) > 0 {
			rows = append(rows, shellInfoRow{Label: "音频轨道", Value: fmt.Sprintf("id=%d · %s · %s", au.ID, au.Codecs, infoBitrate(au.Bandwidth))})
		} else {
			rows = append(rows, shellInfoRow{Label: "音频轨道", Value: "无独立音轨"})
		}
		if n := len(pb.FallbackDASH); n > 0 {
			rows = append(rows, shellInfoRow{Label: "备选轨道", Value: fmt.Sprintf("%d 条降级 DASH", n)})
		}
	case pb.DurlURL != "":
		rows = append(rows,
			shellInfoRow{Label: "流类型", Value: "DURL（单文件回退）"},
			shellInfoRow{Label: "媒体地址", Value: infoURLHost(pb.DurlURL)},
		)
	case pb.URL != "":
		rows = append(rows, shellInfoRow{Label: "流类型", Value: "直链 / 直播"}, shellInfoRow{Label: "媒体地址", Value: infoURLHost(pb.URL)})
	default:
		rows = append(rows, shellInfoRow{Label: "流类型", Value: "尚未解析"})
	}
	if pb.AudioQualityLabel != "" {
		rows = append(rows, shellInfoRow{Label: "音质", Value: fmt.Sprintf("%d · %s", pb.AudioQuality, pb.AudioQualityLabel)})
	}
	if pb.VIPProviderName != "" {
		rows = append(rows, shellInfoRow{Label: "大会员线路", Value: pb.VIPProviderName})
	}
	if bp.pl.vp != nil {
		rows = append(rows, videoBackendRows(bp.pl.vp)...)
	}
	dmState := "关闭"
	if !a.dmOff {
		dmState = "开启"
	}
	rows = append(rows, shellInfoRow{Label: "弹幕", Value: fmt.Sprintf("%s · 已载入 %d 条", dmState, len(bp.danmaku))})
	return rows
}
