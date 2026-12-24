package model

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/bjarneo/cliamp/favorites"
)

const spotifyDoubleClickWindow = 450 * time.Millisecond

// handleSidebarKey handles keyboard navigation when the left Spotify sidebar
// has focus. Unrecognized keys return handled=false so handleKey falls through
// to handleMainKey and every global/playback shortcut keeps working.
func (m *Model) handleSidebarKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	sp := m.ensureSpotify()
	items := m.spotifySidebarItems()
	if len(items) == 0 {
		m.focus = focusPlaylist
		return nil, false
	}
	if sp.sidebarCursor >= len(items) {
		sp.sidebarCursor = len(items) - 1
	}
	if sp.sidebarCursor < 0 {
		sp.sidebarCursor = 0
	}

	switch msg.String() {
	case "q":
		return m.quit(), true
	case "space":
		return m.togglePlayPause(), true
	case "tab":
		m.focus = m.nextMainFocus(m.focus)
		return nil, true
	case "shift+tab":
		m.focus = m.previousMainFocus(m.focus)
		return nil, true
	case "right", "esc":
		m.focus = focusPlaylist
		return nil, true
	case "up", "k":
		if sp.sidebarCursor > 0 {
			sp.sidebarCursor--
			m.adjustSpotifySidebarScroll(items)
		}
		return nil, true
	case "down", "j":
		if sp.sidebarCursor < len(items)-1 {
			sp.sidebarCursor++
			m.adjustSpotifySidebarScroll(items)
		}
		return nil, true
	case "enter":
		return m.activateSidebarItem(sp.sidebarCursor), true
	default:
		return nil, false
	}
}

func (m *Model) adjustSpotifySidebarScroll(items []spotifySidebarItem) {
	sp := m.ensureSpotify()
	navCount := m.spotifyNavItemCount(items)
	if sp.sidebarCursor < navCount {
		sp.sidebarScroll = 0
		return
	}
	plIdx := sp.sidebarCursor - navCount
	avail := max(1, sp.geom.sidebarRect.h-navCount-5)
	if plIdx < sp.sidebarScroll {
		sp.sidebarScroll = plIdx
	}
	if plIdx >= sp.sidebarScroll+avail {
		sp.sidebarScroll = plIdx - avail + 1
	}
	if sp.sidebarScroll < 0 {
		sp.sidebarScroll = 0
	}
}

func (m *Model) clearSpotifyOverlays() {
	m.fileBrowser.visible = false
	m.queue.visible = false
	m.plManager.visible = false
	m.search.active = false
	m.searchOverlay.visible = false
	m.netSearch.active = false
	m.keymap.visible = false
	m.info.visible = false
	m.lyrics.visible = false
	m.subs.visible = false
	m.themePicker.visible = false
	m.visPicker.visible = false
	m.plPicker.visible = false
	m.navBrowser.visible = false
	m.fullVis = false
}

// activateSidebarItem executes the action for the idx-th item in the Spotify
// left sidebar, delegating directly to existing cliamp screens and commands.
func (m *Model) activateSidebarItem(idx int) tea.Cmd {
	items := m.spotifySidebarItems()
	if idx < 0 || idx >= len(items) {
		return nil
	}
	it := items[idx]
	m.ensureSpotify().sidebarCursor = idx
	m.clearSpotifyOverlays()
	m.focus = focusPlaylist

	switch it.kind {
	case sidebarItemNowPlaying:
		m.refreshChrome()
		return nil
	case sidebarItemYouTubeSearch:
		m.openProviderSearch()
		m.refreshChrome()
		return nil
	case sidebarItemFilter:
		m.search.active = true
		m.search.query = ""
		m.search.results = nil
		m.search.cursor = 0
		m.search.scroll = 0
		m.prevFocus = focusPlaylist
		m.focus = focusSearch
		m.refreshChrome()
		return nil
	case sidebarItemFiles:
		m.openFileBrowser()
		m.refreshChrome()
		return nil
	case sidebarItemFavorites:
		if m.localProvider != nil {
			m.openPlaylistManager()
			m.refreshChrome()
			return m.requestLocalTracks(favorites.PlaylistName, false)
		}
		return nil
	case sidebarItemQueue:
		m.queue.visible = true
		m.queue.cursor = 0
		m.queue.scroll = 0
		m.queue.confirmClear = false
		m.refreshChrome()
		return nil
	case sidebarItemProviders:
		m.focus = focusProvider
		m.refreshChrome()
		return nil
	case sidebarItemPlaylist:
		if m.localProvider != nil {
			m.openPlaylistManager()
			m.refreshChrome()
			return m.requestLocalTracks(it.name, false)
		}
		return nil
	case sidebarItemNewPlaylist:
		if m.localProvider != nil {
			m.openPlaylistManager()
			m.plManager.screen = plMgrScreenNewName
			m.plManager.newName = ""
			m.plManager.inputErr = ""
			m.refreshChrome()
		}
		return nil
	}
	return nil
}

// handleSpotifyMouse dispatches mouse clicks and wheel events in Spotify
// layout mode against the geometry stored in m.spotifyGeom.
func (m *Model) handleSpotifyMouse(msg tea.Msg) tea.Cmd {
	if !m.spotifyLayout || m.spotifyGeometry().tooSmall || m.fullVis {
		return nil
	}
	switch ev := msg.(type) {
	case tea.MouseClickMsg:
		if ev.Button != tea.MouseLeft {
			return nil
		}
		return m.handleSpotifyLeftClick(ev.X, ev.Y)
	case tea.MouseWheelMsg:
		delta := 1
		if ev.Button == tea.MouseWheelUp {
			delta = -1
		} else if ev.Button != tea.MouseWheelDown {
			return nil
		}
		return m.handleSpotifyWheel(ev.X, ev.Y, delta)
	}
	return nil
}

func (m *Model) handleSpotifyLeftClick(x, y int) tea.Cmd {
	sl := m.spotifyGeometry()

	// 1. Bottom Player Bar controls
	if sl.playerRect.contains(x, y) {
		switch {
		case sl.favRect.contains(x, y):
			if track, _ := m.currentPlaybackTrack(); track.Path != "" {
				return m.favoriteTrackKey(track)
			}
			return nil
		case sl.shuffleRect.contains(x, y):
			if m.playlist != nil {
				return m.setShuffle(!m.playlist.Shuffled())
			}
			return nil
		case sl.prevRect.contains(x, y):
			return m.skipPrev()
		case sl.playRect.contains(x, y):
			return m.togglePlayPause()
		case sl.nextRect.contains(x, y):
			return m.skipNext()
		case sl.repeatRect.contains(x, y):
			if m.playlist != nil {
				next := (m.playlist.Repeat() + 1) % 3
				return m.setRepeat(next)
			}
			return nil
		case sl.seekRect.contains(x, y):
			return m.handleSpotifySeekClick(x)
		case sl.queueRect.contains(x, y):
			if m.queue.visible {
				m.queue.visible = false
			} else {
				m.clearSpotifyOverlays()
				m.queue.visible = true
				m.queue.cursor = 0
				m.queue.scroll = 0
				m.queue.confirmClear = false
			}
			m.refreshChrome()
			return nil
		case sl.eqRect.contains(x, y):
			m.SetHideSettingsPane(m.ensureSpotify().showEQ)
			return nil
		case sl.volRect.contains(x, y):
			return m.handleSpotifyVolumeClick(x)
		}
		return nil
	}

	// 2. Right Pane close button [×]
	if sl.showRight && sl.rightCloseRect.contains(x, y) {
		m.SetHideSettingsPane(true)
		return nil
	}

	// 3. Left Sidebar click
	if sl.showSidebar && sl.sidebarRect.contains(x, y) {
		items := m.spotifySidebarItems()
		navCount := m.spotifyNavItemCount(items)
		// Nav items start at row 2
		if y >= 2 && y < 2+navCount {
			return m.activateSidebarItem(y - 2)
		}
		// Playlist items start at row 2 + navCount + 2 (divider + "PLAYLISTS" header)
		plStartY := 2 + navCount + 2
		if y >= plStartY && y < sl.sidebarRect.h-1 {
			idx := navCount + m.ensureSpotify().sidebarScroll + (y - plStartY)
			if idx >= navCount && idx < len(items) {
				return m.activateSidebarItem(idx)
			}
		}
		return nil
	}

	// 4. Center Main Pane click (select row, double-click plays track)
	if sl.mainRect.contains(x, y) && y >= sl.mainContentY && y < sl.mainContentY+sl.mainContentH {
		row := y - sl.mainContentY
		return m.handleSpotifyMainRowClick(row)
	}

	return nil
}

func (m *Model) handleSpotifySeekClick(x int) tea.Cmd {
	if m.player == nil {
		return nil
	}
	sl := m.spotifyGeometry()
	if sl.seekRect.w <= 1 {
		return nil
	}
	_, dur := m.player.PositionAndDuration()
	if dur <= 0 {
		if track, _ := m.currentPlaybackTrack(); track.Path != "" {
			if secs := track.KnownDurationSecs(); secs > 0 {
				dur = time.Duration(secs) * time.Second
			}
		}
	}
	if dur <= 0 {
		return nil
	}
	ratio := float64(x-sl.seekRect.x) / float64(sl.seekRect.w-1)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	return m.seekAbsolute(time.Duration(ratio * float64(dur)))
}

func (m *Model) handleSpotifyVolumeClick(x int) tea.Cmd {
	if m.player == nil {
		return nil
	}
	sl := m.spotifyGeometry()
	// Leftmost 2 cells of volRect are the speaker icon -> toggle mute
	if x < sl.volRect.x+2 {
		m.player.SetMuted(!m.player.Muted())
		return nil
	}
	barStart := sl.volRect.x + 3
	// Subtract 3 cols for icon+space and 7 cols for dB readout (" -12 dB")
	barW := max(2, sl.volRect.w-10)
	ratio := float64(x-barStart) / float64(max(1, barW-1))
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	minDB := m.player.VolumeMin()
	maxDB := 6.0
	m.setVolume(minDB + ratio*(maxDB-minDB))
	return nil
}

func (m *Model) handleSpotifyMainRowClick(row int) tea.Cmd {
	sp := m.ensureSpotify()
	now := time.Now()
	isDouble := sp.lastClickTarget == clickTargetMainList &&
		sp.lastClickRow == row &&
		now.Sub(sp.lastClickAt) <= spotifyDoubleClickWindow
	sp.lastClickTarget = clickTargetMainList
	sp.lastClickRow = row
	sp.lastClickAt = now

	screen := m.activeScreen()
	switch screen {
	case screenMain:
		if m.focus != focusPlaylist && m.focus != focusProvider {
			m.focus = focusPlaylist
		}
		if m.focus == focusProvider {
			return nil
		}
		idx, ok := m.spotifyMainTrackIndexAtRow(row)
		if !ok {
			return nil
		}
		m.plCursor = idx
		if isDouble {
			return m.playIndex(idx)
		}
		return nil
	case screenQueue:
		if m.playlist == nil {
			return nil
		}
		qLen := m.playlist.QueueLen()
		idx := m.queue.scroll + row
		if idx >= 0 && idx < qLen {
			m.queue.cursor = idx
		}
		return nil
	case screenFileBrowser:
		if m.fileBrowser.err != "" {
			row--
		}
		if row < 0 {
			return nil
		}
		idx := m.fileBrowser.scroll + row
		if idx >= 0 && idx < m.fbCount() {
			m.fileBrowser.cursor = idx
			if isDouble {
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
			}
		}
		return nil
	case screenPlaylistManager:
		if m.plManager.screen == plMgrScreenTracks {
			idx := m.plManager.scroll + row
			if idx >= 0 && idx < len(m.plManager.tracks) {
				m.plManager.cursor = idx
				if isDouble {
					return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
				}
			}
		}
		return nil
	case screenSearch:
		idx := m.search.scroll + row
		if idx >= 0 && idx < len(m.search.results) {
			m.search.cursor = idx
			if isDouble {
				return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
			}
		}
		return nil
	case screenSearchOverlay:
		if m.searchOverlay.err != "" {
			row--
		}
		if row < 0 {
			return nil
		}
		switch m.searchOverlay.screen {
		case searchOverlayResults:
			budget := m.effectivePlaylistVisible()
			if m.searchOverlay.err != "" {
				budget = max(0, budget-1)
			}
			visualRow := 0
			for r := range searchOverlayRows(m.searchOverlay.results, m.searchOverlay.scroll) {
				if visualRow >= budget {
					break
				}
				if r.Index < 0 {
					if budget == 1 {
						continue
					}
					if visualRow == row {
						return nil
					}
					visualRow++
					continue
				}
				if visualRow == row {
					m.searchOverlay.cursor = r.Index
					if isDouble {
						return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
					}
					return nil
				}
				visualRow++
			}
		case searchOverlayPlaylist:
			// Row 0 is the selected track header above the playlist list.
			listRow := row - 1
			if listRow < 0 {
				return nil
			}
			count := len(m.searchOverlay.playlists) + 1
			idx := m.searchOverlay.scroll + listRow
			if idx >= 0 && idx < count {
				m.searchOverlay.cursor = idx
				if isDouble {
					return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
				}
			}
		}
		return nil
	case screenNetSearch:
		if m.netSearch.screen == netSearchResults {
			idx := m.netSearch.scroll + row
			if idx >= 0 && idx < len(m.netSearch.results) {
				m.netSearch.cursor = idx
				if isDouble {
					return m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
				}
			}
		}
		return nil
	}
	return nil
}

// spotifyMainTrackIndexAtRow maps a 0-based visual row inside the center
// playlist body to its playlist index, skipping album header rows so clicks
// stay exact when album headers are enabled.
func (m Model) spotifyMainTrackIndexAtRow(targetRow int) (int, bool) {
	if m.playlist == nil || m.playlist.Len() == 0 || targetRow < 0 {
		return 0, false
	}
	budget := m.effectivePlaylistVisible()
	if budget <= 0 || targetRow >= budget {
		return 0, false
	}
	showHeaders := m.plShowsAlbumHeaders()
	scroll := m.playlistScroll(budget)
	if !showHeaders {
		idx := scroll + targetRow
		if idx < 0 || idx >= m.playlist.Len() {
			return 0, false
		}
		return idx, true
	}
	windowStart := max(0, scroll-1)
	indices, tracks := m.playlist.OrderWindowShallow(windowStart, budget+1)
	localScroll := scroll - windowStart
	visualRow := 0
	for r := range m.playlistRows(tracks, localScroll, showHeaders) {
		if r.Index < 0 {
			if visualRow+1 >= budget {
				continue
			}
			if visualRow == targetRow {
				return 0, false
			}
			visualRow++
			continue
		}
		if visualRow >= budget {
			break
		}
		if visualRow == targetRow {
			return indices[r.Index], true
		}
		visualRow++
	}
	return 0, false
}

func (m *Model) handleSpotifyWheel(x, y, delta int) tea.Cmd {
	sl := m.spotifyGeometry()
	// 1. Over volume bar -> adjust volume smoothly (±1 dB per notch).
	if sl.volRect.contains(x, y) && m.player != nil {
		if delta < 0 {
			m.adjustVolume(1)
		} else {
			m.adjustVolume(-1)
		}
		return nil
	}
	// 2. Over Left Sidebar -> scroll sidebar playlists when overflowing,
	//    or step sidebar cursor when sidebar has focus.
	if sl.showSidebar && sl.sidebarRect.contains(x, y) {
		if m.focus == focusSidebar {
			return m.spotifyWheelSteps(delta)
		}
		sp := m.ensureSpotify()
		items := m.spotifySidebarItems()
		navCount := m.spotifyNavItemCount(items)
		plCount := max(0, len(items)-navCount)
		availPlRows := max(0, sl.sidebarRect.h-navCount-5)
		if plCount > availPlRows {
			maxScroll := max(0, plCount-availPlRows)
			sp.sidebarScroll = min(maxScroll, max(0, sp.sidebarScroll+delta))
			return nil
		}
	}
	// 3. Center Main Pane (and fallback) -> scroll the active screen 1 row at a time.
	switch m.activeScreen() {
	case screenMain:
		if m.focus == focusProvider {
			return m.spotifyWheelSteps(delta)
		}
		if m.playlist != nil && m.playlist.Len() > 0 {
			m.plCursor = min(m.playlist.Len()-1, max(0, m.plCursor+delta))
			m.adjustScroll()
		}
		return nil
	case screenSearch:
		if len(m.search.results) > 0 {
			m.search.cursor = min(len(m.search.results)-1, max(0, m.search.cursor+delta))
			m.searchMaybeAdjustScroll(m.effectivePlaylistVisible())
		}
		return nil
	case screenNetSearch:
		if m.netSearch.screen == netSearchResults && len(m.netSearch.results) > 0 {
			m.netSearch.cursor = min(len(m.netSearch.results)-1, max(0, m.netSearch.cursor+delta))
			m.netSearchResultsMaybeAdjustScroll(m.effectivePlaylistVisible())
		}
		return nil
	default:
		return m.spotifyWheelSteps(delta)
	}
}

func (m *Model) spotifyWheelSteps(delta int) tea.Cmd {
	steps := delta
	code := tea.KeyDown
	if delta < 0 {
		steps = -delta
		code = tea.KeyUp
	}
	var last tea.Cmd
	for range steps {
		if cmd := m.handleKey(tea.KeyPressMsg{Code: code}); cmd != nil {
			last = cmd
		}
	}
	return last
}
