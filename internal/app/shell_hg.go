package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/hg"
)

// hgShellFits tells that the touch player shell draws hp: a 红果 player that
// is not in 小窗 and has not failed.
func (a *app) hgShellFits(hp *hgPlayer) bool {
	return a.playerShell && hp != nil && !a.pipOn && hp.errInfo.Kind == hg.ErrKindNone
}

// hgShell is the touch player shell's data for a 红果 drama (shell.go): laid
// out as Douyin's, the drama's name where the author is, its episode where
// the date is, and the episode's like on the rail.
func (a *app) hgShell(h *hgApp, hp *hgPlayer) shellData {
	a.hgSyncPlayerLike(h, hp)
	a.hgEnsureInteractionState(h)
	ep, _ := hp.currentEpisode()
	desc := strings.TrimSpace(hp.series.Abstract)
	if desc == "" {
		desc = strings.TrimSpace(ep.Title)
	}
	date := ""
	if n := len(hp.episodes); n > 0 && hp.epIdx >= 0 && hp.epIdx < n {
		date = fmt.Sprintf("第 %d/%d 集", hp.episodeNumber(hp.epIdx), n)
	} else if hp.series.EpisodeCount > 0 {
		date = fmt.Sprintf("全 %d 集", hp.series.EpisodeCount)
	}
	comments := 0
	if hp.epComments != nil {
		comments = int(hp.epComments.total)
		if comments == 0 {
			comments = len(hp.epComments.items)
		}
	}
	d := shellData{
		Author:     hgFirstNonEmpty(hp.series.Title, "红果短剧"),
		NoAt:       true,
		Date:       date,
		Desc:       desc,
		Avatar:     hp.series.CoverURL,
		Likes:      int(hp.likes),
		Comments:   comments,
		Liked:      hp.liked,
		Saves:      int(hp.series.FollowCount),
		Saved:      hgIsFavorited(h, hp.series.ID),
		Paused:     hp.paused,
		DanmakuOn:  !a.dmOff,
		HasDanmaku: true,
		Muted:      a.muted,
		Volume:     a.volume,
		Speed:      a.speedOf(modeHongguo),
		FullScreen: a.fullScreen(),

		DanmakuText:         &hp.dmDraft,
		DanmakuBox:          &hp.dmBox,
		DanmakuSettingsOpen: &hp.dmSettingsOpen,
		DanmakuPick:         func() (dmPicked, bool) { return hp.dm.pickedInfo(a, 0) },
		OnDanmakuDismiss:    hp.dm.unpick,
		Debug:               func() []shellInfoRow { return a.hgPlaybackInfo(hp) },

		DrawAvatar: func(c *ui.Context, size float32) {
			a.hgAvatar(c, h, hp.series.CoverURL, hp.series.Title, size)
		},
		SeekPreview: func() (float32, bool) {
			if !hp.dragging {
				return 0, false
			}
			return hp.dragAt, true
		},
		OnToggle: a.hgTogglePlay,
		OnSeek: func(at time.Duration, commit bool) {
			if !commit {
				hp.dragging, hp.dragAt = true, ratioOf(at, hp.duration())
				return
			}
			hp.dragging = false
			a.hgSeek(hp, at)
			a.indicateSeek(at)
		},
		OnLike: func() { a.hgToggleEpisodeLike(hp) },
		OnComment: func() {
			if hp.shellDrawer && hp.drawerOpen && hp.drawerTab == hgDrawerTabComments && a.shell.comments {
				a.shell.comments, hp.drawerOpen, hp.shellDrawer = false, false, false
				return
			}
			a.shell.comments, hp.drawerOpen, hp.drawerTab, hp.shellDrawer = true, true, hgDrawerTabComments, true
			a.hgEnsureActiveComments(hp)
		},
		OnShare: func() { a.hgOpenShare(hp.series, hp.episodeNumber(hp.epIdx)) },
		OnSave:  func() { a.hgToggleFavorite(hp.series) },
		OnAvatar: func() {
			a.hgOpenDetail(hp.series)
		},
		OnAuthor: func() {
			a.hgOpenDetail(hp.series)
		},
		OnCopyLink: func() {
			a.biliCopy("https://hongguoduanju.com/detail?series_id="+hp.series.ID, "已复制短剧链接")
		},
		OnVolume:     func(v float64) { a.setVolume(v, v == 0) },
		OnMute:       a.shellToggleMute,
		OnFullScreen: func() { a.toggleFullScreen() },
		OnDanmaku: func() {
			a.dmOff = !a.dmOff
			a.hgEnsureDanmaku(hp)
		},
		OnDanmakuSend: func() { a.hgSendDanmaku(hp) },
		OnSpeed:       func(v float64) { a.setSpeed(modeHongguo, v) },
		OnEpisodes: func() {
			if hp.shellEpisodes {
				hp.shellEpisodes = false
				return
			}
			a.shell.closePanels()
			hp.shellEpisodes = true
		},
		Panels: func(c *ui.Context) {
			if hp.feed && !hp.binge && (a.theater || a.fullScreen()) {
				labels := make([]string, len(hgFeedScopes))
				sel := 0
				for i, sc := range hgFeedScopes {
					labels[i] = sc.label
					if sc.value == a.hgFeedScope {
						sel = i
					}
				}
				ui.Row(c.Key("hg-shell-scope-row")).Absolute().Top(12).Left(16).PassThrough().Children(func() {
					if scope, _ := hgSegmented(c, "hg-feed-scope", "刷剧范围", labels, sel, false); scope >= 0 {
						a.hgSetFeedScope(hgFeedScopes[scope].value)
					}
				})
			}
			if hp.feed && hp.binge && (a.theater || a.fullScreen()) {
				// No top bar in full screen: the back arrow over the stage
				// returns to 刷剧.
				ui.Row(c.Key("hg-shell-binge-back-row")).Absolute().Top(10).Left(12).PassThrough().Children(func() {
					if iconButton(c.Key("hg-binge-back"), iconBack, 18, white, "返回刷剧").Clicked() {
						hp.binge = false
					}
				})
			}
			a.hgShellEpisodesPanel(c, h, hp)
		},
	}
	d.At, d.Of = hp.at(), hp.duration()
	// 清晰度: the definitions this episode has, the one in use marked.
	for _, q := range hp.qualityOptions() {
		if q == "" {
			continue
		}
		d.Qualities = append(d.Qualities, shellChoice{Label: q, On: q == hp.qualityShown()})
	}
	d.OnQuality = func(i int) {
		if i >= 0 && i < len(d.Qualities) {
			a.hgSetQuality(d.Qualities[i].Label)
		}
	}
	if n := len(hp.episodes); n > 0 {
		d.EpisodesName = fmt.Sprintf("选集 · 全%d集", n)
		d.Current = hp.epIdx
		d.BarEpisodes = true
	}
	if hp.feed {
		// Until 观看完整短剧 is pressed, the feed shows its way into the drama
		// centered above the synopsis. Pressing it enters the drama's player:
		// the button and the scope switch go, and the back arrow at the top
		// is what returns to 刷剧.
		if !hp.binge {
			d.CaptionTop = func(c *ui.Context) ui.Element {
				b := ui.ButtonBase(c.Key("hg-shell-watch-whole")).AlignSelf(ui.Center).Height(34).PaddingX(16).Gap(6).
					Radius(17).AlignItems(ui.Center).FocusRing(false).Label(tl("观看完整短剧")).
					Background(ui.RGBA(255, 255, 255, 0.16))
				if b.Hovered() {
					b.Background(ui.RGBA(255, 255, 255, 0.26))
				}
				b.Children(func() {
					ui.Icon(c, iconPlay).Size(13, 13).TextColor(white)
					ui.Text(c, tl("观看完整短剧")).FontSize(13).FontWeight(600).TextColor(white).SingleLine()
				})
				if b.Clicked() {
					hp.binge = true
					a.hgEnsurePlayerEpisodesForBinge(hp)
				}
				return b
			}
		}
	}
	return d
}

// hgEnsurePlayerEpisodesForBinge loads the drama's episode list when the
// player was opened without one, so the locked player has episodes to step
// through.
func (a *app) hgEnsurePlayerEpisodesForBinge(hp *hgPlayer) {
	if hp == nil || len(hp.episodes) > 0 || hp.listLoading || hp.listLoaded {
		return
	}
	a.hgFetchPlayerEpisodes(hp)
}

// hgShellEpisodesPanel is 红果's episode picker over the touch shell, as
// hongguo-desktop's player draws it: 选集 and 系列剧 tabs, the range of 30s as
// plain labels, a grid of 8 columns with the episode playing selected, and
// the season cards on the other tab.
func (a *app) hgShellEpisodesPanel(c *ui.Context, h *hgApp, hp *hgPlayer) {
	if hp == nil || !hp.shellEpisodes || a.shell.anyPanel() {
		return
	}
	winW, winH := a.roomSize(c)
	width := float32(460)
	if winW-24 < width {
		width = winW - 24
	}
	if width < 260 {
		width = 260
	}
	height := min(float32(winH)*0.62, float32(560))
	if height < 220 {
		height = 220
	}
	ui.Column(c.Key("hg-shell-episodes")).Absolute().Right(10).Bottom(52).Width(width).MaxHeight(height).
		Radius(12).Clip().Background(ui.Hex("#1d1e27")).Border(0.5, ui.RGBA(255, 255, 255, 0.14)).
		Shadow(0, 12, 32, -8, ui.RGBA(0, 0, 0, 0.55)).Children(func() {
		a.hgPickerBody(c, h, hp, width, true)
	})
}

// hgPickerBody is the episode picker both the shell's sheet and the player's
// side drawer show: the 选集 / 系列剧 tabs with the total, the range labels,
// and the grid or the season cards. dark selects the shell sheet's colours.
func (a *app) hgPickerBody(c *ui.Context, h *hgApp, hp *hgPlayer, width float32, dark bool) {
	ink, muted, hair := pal.strong, pal.muted, pal.hairline
	if dark {
		ink, muted, hair = ui.RGBA(255, 255, 255, 0.94), ui.RGBA(255, 255, 255, 0.62), ui.RGBA(255, 255, 255, 0.12)
	}
	eps := hp.episodes
	seasons := hp.seasons
	tab := func(key, label string, on bool, badge int, click func()) {
		b := ui.ButtonBase(c.Key(key)).Column().Gap(4).AlignItems(ui.Center).FocusRing(false).Label(tl(label))
		b.Children(func() {
			row := ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				col := muted
				if on {
					col = ink
				}
				ui.Text(c, tl(label)).FontSize(13.5).FontWeight(onOff(on, 700, 500)).TextColor(col).SingleLine()
				if badge > 0 {
					ui.Text(c, fmt.Sprintf("%d", badge)).FontSize(10.5).FontWeight(600).TextColor(vid.accent).SingleLine()
				}
			})
			_ = row
			bar := ui.Box(c).Width(18).Height(2.5).Radius(2)
			if on {
				bar.Background(vid.accent)
			}
		})
		if b.Clicked() {
			click()
		}
	}
	ui.Row(c).Padding(14, 14, 10, 14).Gap(18).AlignItems(ui.Center).Children(func() {
		tab("hg-picker-tab-episodes", "选集", !hp.epSeriesTab, 0, func() { hp.epSeriesTab = false })
		if len(seasons) > 1 {
			tab("hg-picker-tab-seasons", "系列剧", hp.epSeriesTab, len(seasons), func() { hp.epSeriesTab = true })
		}
		ui.Box(c).Grow(1)
		if !hp.epSeriesTab && len(eps) > 0 {
			ui.Text(c, tl(fmt.Sprintf("全%d集", len(eps)))).FontSize(12).TextColor(muted).SingleLine()
		}
		if iconButton(c.Key("hg-shell-episodes-close"), iconClose, 14, muted, "关闭选集").Clicked() {
			hp.shellEpisodes = false
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(hair)
	if hp.epSeriesTab && len(seasons) > 1 {
		a.hgSeasonCards(c, h, hp, width, dark)
		return
	}
	if len(eps) == 0 {
		msg := "暂无可播放剧集"
		switch {
		case hp.series.IsUpcoming():
			msg = hgEmptyEpisodesNotice(hp.series, len(seasons) > 1)
		case hp.listErr.Kind != hg.ErrKindNone:
			msg = "剧集列表加载失败"
		case hp.listLoading:
			msg = "正在加载剧集列表…"
		}
		ui.Text(c, tl(msg)).FontSize(12.5).TextColor(muted).Padding(16, 14)
		return
	}
	// Ranges of 30 as plain labels, the one showing selected.
	groups := (len(eps) + hgEpisodeGroupSize - 1) / hgEpisodeGroupSize
	if hp.epGroup < 0 || hp.epGroup >= groups {
		hp.epGroup = 0
	}
	if groups > 1 {
		ui.ScrollHorizontal(c.Key("hg-picker-ranges")).Height(36).PaddingX(14).Gap(18).AlignItems(ui.Center).Children(func() {
			for g := range groups {
				start := g * hgEpisodeGroupSize
				end := min(len(eps), start+hgEpisodeGroupSize)
				label := fmt.Sprintf("%d-%d", hgEpisodeNumber(eps, start), hgEpisodeNumber(eps, end-1))
				on := g == hp.epGroup
				b := ui.ButtonBase(c.Key(fmt.Sprintf("hg-picker-range:%d", g))).Column().Gap(3).AlignItems(ui.Center).
					FocusRing(false).Label(tl(label))
				b.Children(func() {
					col := muted
					if on {
						col = ink
					}
					ui.Text(c, tl(label)).FontSize(13).FontWeight(onOff(on, 700, 500)).TextColor(col).SingleLine()
					bar := ui.Box(c).Width(14).Height(2).Radius(1)
					if on {
						bar.Background(vid.accent)
					}
				})
				if b.Clicked() {
					hp.epGroup = g
				}
			}
		})
	}
	gridW := width - 28
	gap := float32(8)
	cellW := (gridW - 7*gap) / 8
	if cellW < 28 {
		cellW = 28
	}
	histEntry, _ := hgMergedProgress(h, hp.series.ID)
	start := hp.epGroup * hgEpisodeGroupSize
	end := min(len(eps), start+hgEpisodeGroupSize)
	ui.Scroll(c.Key(fmt.Sprintf("hg-picker-scroll:%d", hp.epGroup))).Grow(1).MinHeight(0).Padding(12, 14, 16, 14).Children(func() {
		ui.Column(c.Key(fmt.Sprintf("hg-picker-grid:%d", hp.epGroup))).FillWidth().Gap(gap).Children(func() {
			for rowStart := start; rowStart < end; rowStart += 8 {
				ui.Row(c).FillWidth().Shrink(0).Gap(gap).Children(func() {
					for i := rowStart; i < min(end, rowStart+8); i++ {
						ep := eps[i]
						num := hgEpisodeNumber(eps, i)
						active := i == hp.epIdx
						watched := !active && histEntry.HasWatched(ep.ID, num)
						eb := ui.ButtonBase(c.Key(fmt.Sprintf("hg-picker-ep:%s:%d", ep.ID, i))).Width(cellW).Height(36).Radius(8).
							Center().FocusRing(false).Label(tl(fmt.Sprintf("第%d集", num)))
						bg := ui.RGBA(255, 255, 255, 0.08)
						if !dark {
							bg = pal.pillBg
						}
						switch {
						case active:
							eb.Background(vid.accent)
						case watched:
							eb.Background(bg).Border(1, vid.accent.Alpha(0.4))
						default:
							eb.Background(bg)
						}
						eb.Children(func() {
							tc := ink
							if active {
								tc = white
							} else if watched {
								tc = muted
							}
							ui.Text(c, fmt.Sprintf("%d", num)).FontSize(13).FontWeight(onOff(active || watched, 700, 500)).TextColor(tc).SingleLine()
						})
						if eb.Clicked() {
							hp.shellEpisodes = false
							if hp.feed {
								hp.binge = true
							}
							if hp.preview != nil {
								a.hgPlayerSwitchSeason(hp.preview.season, false, eps, i)
							} else {
								a.hgSelectEpisode(hp, i)
							}
						}
					}
				})
			}
		})
	})
}

// hgSeasonCards lists the drama's seasons as hongguo-desktop's picker does:
// a 40×56 cover, the title and how many episodes, the one playing marked,
// an upcoming season a 预约 button.
func (a *app) hgSeasonCards(c *ui.Context, h *hgApp, hp *hgPlayer, width float32, dark bool) {
	ink, muted := pal.strong, pal.muted
	card := pal.pillBg
	if dark {
		ink, muted, card = ui.RGBA(255, 255, 255, 0.94), ui.RGBA(255, 255, 255, 0.62), ui.RGBA(255, 255, 255, 0.07)
	}
	ui.Scroll(c.Key("hg-picker-seasons")).Grow(1).MinHeight(0).Padding(10, 14, 14, 14).Gap(8).Children(func() {
		for i, sn := range hp.seasons {
			sn := sn
			i := i
			label := hgSeasonBaseLabel(sn, i)
			if sn.Title != "" {
				label = sn.Title
			}
			current := sn.SeriesID == hp.series.ID
			upcoming := sn.IsUpcoming()
			row := ui.Row(c.Key("hg-picker-season:" + sn.SeriesID)).FillWidth().Padding(10).Gap(10).
				Radius(10).AlignItems(ui.Center)
			row.Background(card)
			if current {
				row.Border(1, vid.accent.Alpha(0.7))
			}
			row.Children(func() {
				main := ui.ButtonBase(c.Key("hg-picker-season-main:" + sn.SeriesID)).Row().Grow(1).Shrink(1).MinWidth(0).
					Gap(10).AlignItems(ui.Center).FocusRing(false).Label(tl(label)).Disabled(current || upcoming)
				main.Children(func() {
					cover := ui.Box(c).Width(40).Height(56).Shrink(0).Radius(8).Clip().Background(pal.well)
					cover.Children(func() {
						if bmp := h.img.getSized(sn.CoverURL, coverEdge); bmp != nil {
							ui.Image(c, bmp).Fill().Fit(ui.Cover)
						}
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, tl(label)).FontSize(13).FontWeight(600).TextColor(ink).SingleLine()
						meta := ""
						if sn.EpisodeCount > 0 {
							meta = fmt.Sprintf("全%d集", sn.EpisodeCount)
						}
						if upcoming {
							meta = hgFirstNonEmpty("即将上线", meta)
						}
						if meta != "" {
							ui.Text(c, tl(meta)).FontSize(11.5).TextColor(muted).SingleLine()
						}
					})
				})
				if main.Clicked() && !current && !upcoming {
					hp.shellEpisodes = false
					if hp.feed {
						hp.binge = true
					}
					a.hgPlayerSwitchSeason(sn, false, nil, 0)
				}
				if current {
					ui.Text(c, tl("正在播放")).FontSize(11.5).FontWeight(600).TextColor(vid.accent).SingleLine()
				} else if upcoming {
					label := onOff(a.hgReserved(sn.SeriesID), "已预约", "预约")
					b := ui.ButtonBase(c.Key("hg-picker-reserve:" + sn.SeriesID)).Height(28).PaddingX(10).Radius(14).
						Center().FocusRing(false).Label(tl(label)).Background(vid.accent)
					b.Children(func() {
						ui.Text(c, tl(label)).FontSize(11.5).FontWeight(600).TextColor(white).SingleLine()
					})
					if b.Clicked() {
						a.hgToggleReservation(hg.Series{ID: sn.SeriesID, Title: sn.Title, CoverURL: sn.CoverURL,
							EpisodeCount: sn.EpisodeCount, ReleaseStatus: sn.ReleaseStatus, StatusText: sn.StatusText}, label)
					}
				}
			})
		}
	})
}
