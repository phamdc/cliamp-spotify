package model

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/bjarneo/cliamp/favorites"
	"github.com/bjarneo/cliamp/playlist"
	"github.com/bjarneo/cliamp/ui"
)

// renderSpotifyView renders the 3-column Spotify Desktop shell + fixed bottom
// player bar. Every coordinate matches m.spotifyGeom so mouse hit-testing
// stays exact.
func (m Model) renderSpotifyView() string {
	sl := m.spotifyGeometry()
	if sl.tooSmall || sl.width <= 0 || sl.height <= 0 {
		return ""
	}

	topH := sl.mainRect.h
	vSep := dimStyle.Render("│")

	mainLines := columnLines(m.renderSpotifyMain(sl.mainRect.w, topH), sl.mainRect.w, topH)

	var sideLines []string
	if sl.showSidebar {
		sideLines = columnLines(m.renderSpotifySidebar(sl.sidebarRect.w, topH), sl.sidebarRect.w, topH)
	}
	var rightLines []string
	if sl.showRight {
		rightLines = columnLines(m.renderSpotifyRight(sl.rightRect.w, topH), sl.rightRect.w, topH)
	}

	rows := make([]string, 0, sl.height)
	for r := 0; r < topH; r++ {
		var b strings.Builder
		if sl.showSidebar {
			b.WriteString(sideLines[r])
			b.WriteString(vSep)
		}
		b.WriteString(mainLines[r])
		if sl.showRight {
			b.WriteString(vSep)
			b.WriteString(rightLines[r])
		}
		rows = append(rows, b.String())
	}

	playerLines := columnLines(m.renderSpotifyPlayerBar(sl.width), sl.width, spotifyPlayerBarHeight)
	rows = append(rows, playerLines...)

	return ui.FitRect(strings.Join(rows, "\n"), sl.width, sl.height)
}

func (m Model) renderSpotifySidebar(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	var cacheKey spotifySidebarCacheKey
	sp := m.spotifyPtr()
	if sp != nil {
		cacheKey = spotifySidebarCacheKey{
			width:          w,
			height:         h,
			focusSidebar:   m.focus == focusSidebar,
			focusProvider:  m.focus == focusProvider,
			screen:         m.activeScreen(),
			loadedPlaylist: m.loadedPlaylist,
			selPlaylist:    m.plManager.selPlaylist,
			cursor:         sp.sidebarCursor,
			scroll:         sp.sidebarScroll,
			playlistsGen:   sp.playlistsGen,
			multiProvider:  len(m.providers) > 1,
			hasLocalProv:   m.localProvider != nil,
			themeIdx:       m.themeIdx,
			styleGen:       styleGen.Load(),
		}
		if sp.sidebarCache.valid && sp.sidebarCache.key == cacheKey {
			return sp.sidebarCache.value
		}
	}
	innerW := max(1, w-2)
	lines := make([]string, 0, h)

	// Row 0: Brand title
	title := titleStyle.Render("♫ CLIAMP")
	if m.focus == focusSidebar {
		title = playlistSelectedStyle.Render("♫ CLIAMP")
	}
	lines = append(lines, " "+fitCell(title, innerW)+" ")
	// Row 1: Divider
	lines = append(lines, dimStyle.Render(strings.Repeat("─", w)))

	items := m.spotifySidebarItems()
	navCount := m.spotifyNavItemCount(items)

	// Render primary nav items (rows 2 .. 2+navCount-1)
	for i := 0; i < navCount && len(lines) < h-1; i++ {
		lines = append(lines, m.renderSpotifySidebarRow(items[i], i, w))
	}

	// Playlists section header
	if len(lines) < h-1 {
		lines = append(lines, dimStyle.Render(strings.Repeat("─", w)))
	}
	if len(lines) < h-1 {
		hdr := dimStyle.Render(" PLAYLISTS")
		lines = append(lines, fitCell(hdr, w))
	}

	// Render playlists & "+ New Playlist" with scroll support
	plItems := items[navCount:]
	availPlRows := max(0, h-len(lines)-1) // reserve 1 bottom hint row
	scroll := 0
	if sp != nil {
		scroll = sp.sidebarScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	if scroll > len(plItems) {
		scroll = len(plItems)
	}
	for row := 0; row < availPlRows && scroll+row < len(plItems); row++ {
		idx := navCount + scroll + row
		lines = append(lines, m.renderSpotifySidebarRow(plItems[scroll+row], idx, w))
	}

	for len(lines) < h-1 {
		lines = append(lines, strings.Repeat(" ", w))
	}
	// Bottom compact hint row
	if len(lines) < h {
		hint := dimStyle.Render(" Tab:Menu  ?:Keys")
		lines = append(lines, fitCell(hint, w))
	}
	out := strings.Join(lines[:h], "\n")
	if sp != nil {
		sp.sidebarCache = spotifySidebarCache{
			key:   cacheKey,
			value: out,
			valid: true,
		}
	}
	return out
}

func (m Model) spotifyNavItemCount(items []spotifySidebarItem) int {
	n := 0
	for _, it := range items {
		if it.kind == sidebarItemPlaylist || it.kind == sidebarItemNewPlaylist {
			break
		}
		n++
	}
	return n
}

func (m Model) sidebarItemActive(it spotifySidebarItem) bool {
	screen := m.activeScreen()
	switch it.kind {
	case sidebarItemNowPlaying:
		return screen == screenMain && m.focus != focusProvider && m.loadedPlaylist != favorites.PlaylistName
	case sidebarItemYouTubeSearch:
		return screen == screenNetSearch || screen == screenSearchOverlay
	case sidebarItemFilter:
		return screen == screenSearch
	case sidebarItemFiles:
		return screen == screenFileBrowser
	case sidebarItemFavorites:
		return (screen == screenPlaylistManager && m.plManager.selPlaylist == favorites.PlaylistName) ||
			(screen == screenMain && m.loadedPlaylist == favorites.PlaylistName)
	case sidebarItemQueue:
		return screen == screenQueue
	case sidebarItemProviders:
		return m.focus == focusProvider || screen == screenNavBrowser
	case sidebarItemPlaylist:
		return (screen == screenPlaylistManager && m.plManager.selPlaylist == it.name) ||
			(screen == screenMain && m.loadedPlaylist == it.name)
	default:
		return false
	}
}

func (m Model) renderSpotifySidebarRow(it spotifySidebarItem, idx, w int) string {
	icon := "  "
	switch it.kind {
	case sidebarItemNowPlaying:
		icon = "♫ "
	case sidebarItemYouTubeSearch:
		icon = "⌕ "
	case sidebarItemFilter:
		icon = "▽ "
	case sidebarItemFiles:
		icon = "▤ "
	case sidebarItemFavorites:
		icon = "★ "
	case sidebarItemQueue:
		icon = "☰ "
	case sidebarItemProviders:
		icon = "◎ "
	case sidebarItemPlaylist:
		icon = "• "
	case sidebarItemNewPlaylist:
		icon = "+ "
	}

	sp := m.spotifyPtr()
	selected := m.focus == focusSidebar && sp != nil && sp.sidebarCursor == idx
	active := m.sidebarItemActive(it)

	prefix := " "
	if selected {
		prefix = cursorMarker
	}
	label := it.label
	if it.kind == sidebarItemNewPlaylist {
		label = strings.TrimPrefix(label, "+ ")
	}
	text := truncate(prefix+icon+label, max(1, w-1))

	var styled string
	switch {
	case selected:
		styled = selectedRow(playlistSelectedStyle.Render(text), w)
	case active:
		styled = playlistActiveStyle.Render(text)
	case it.kind == sidebarItemNewPlaylist:
		styled = dimStyle.Render(text)
	default:
		styled = playlistItemStyle.Render(text)
	}
	return fitCell(styled, w)
}

func (m Model) renderSpotifyMain(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	innerW := max(1, w-2)
	showHelp := !m.hideHelpBar && h >= 8
	helpRows := 0
	if showHelp {
		helpRows = 1
	}
	bodyH := max(1, h-2-helpRows)

	// Ensure helpers render against the center column width.
	m2 := m
	m2.layout.panelWidth = innerW
	m2.layout.bodyRows = bodyH

	header := m2.renderPlaylistHeader()
	headerLine := " " + fitCell(header, innerW) + " "
	sepLine := dimStyle.Render(strings.Repeat("─", w))

	body := ui.FitRect(m2.renderMainBody(), innerW, bodyH)
	bodyLines := columnLines(body, innerW, bodyH)

	lines := make([]string, 0, h)
	lines = append(lines, headerLine)
	if h > 1 {
		lines = append(lines, sepLine)
	}
	for i := 0; i < bodyH && len(lines) < h-helpRows; i++ {
		lines = append(lines, " "+bodyLines[i]+" ")
	}
	for len(lines) < h-helpRows {
		lines = append(lines, strings.Repeat(" ", w))
	}
	if showHelp && len(lines) < h {
		lines = append(lines, " "+fitCell(m2.renderHelp(), innerW)+" ")
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}

func (m Model) renderSpotifyRight(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	innerW := max(1, w-2)
	lines := make([]string, 0, h)

	// Row 0: Header + [×] close button
	closeBtn := dimStyle.Render("[×]")
	titleTxt := labelStyle.Render("Settings / EQ")
	if m.focus != focusPlaylist && m.focus != focusSidebar && m.activeScreen() == screenMain {
		titleTxt = playlistSelectedStyle.Render("Settings / EQ")
	}
	gap := max(1, innerW-lipgloss.Width(titleTxt)-lipgloss.Width(closeBtn))
	hdr := " " + truncate(titleTxt, max(1, innerW-4)) + strings.Repeat(" ", gap) + closeBtn + " "
	lines = append(lines, fitCell(hdr, w))

	if h > 1 {
		lines = append(lines, dimStyle.Render(strings.Repeat("─", w)))
	}

	availH := max(0, h-2)
	if availH > 0 {
		m2 := m
		m2.layout.settingsWidth = innerW
		setBlock := m2.renderSettingsBuiltin(availH)
		for _, l := range columnLines(setBlock, innerW, availH) {
			lines = append(lines, " "+l+" ")
		}
	}

	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines[:h], "\n")
}

func (m Model) renderSpotifyPlayerBar(w int) string {
	if w <= 0 {
		return ""
	}
	sl := m.spotifyGeometry()

	// Row 0: Top horizontal divider (embeds transient status message if active)
	row0 := dimStyle.Render(strings.Repeat("─", w))
	if transient := strings.TrimSpace(m.renderTransient()); transient != "" {
		tw := lipgloss.Width(transient)
		if tw+4 < w {
			row0 = dimStyle.Render("── ") + transient + dimStyle.Render(" "+strings.Repeat("─", w-tw-4))
		} else {
			row0 = fitCell(transient, w)
		}
	}

	// Row 1: Left (Track + Heart) | Center (Transport) | Right (Queue/EQ/Vis/Vol)
	row1 := m.renderSpotifyPlayerRow1(sl)

	// Row 2: Centered Seek bar
	row2 := m.renderSpotifySeekRow(sl)

	return row0 + "\n" + row1 + "\n" + row2
}

func (m Model) renderSpotifyPlayerRow1(sl spotifyLayout) string {
	w := sl.width
	leftW := sl.favRect.x + sl.favRect.w
	if leftW < 8 {
		leftW = min(w, 16)
	}

	// Left: current track + favorite heart
	track, _ := m.currentPlaybackTrack()
	hasTrack := track.Path != ""
	titleStr := "No track loaded"
	if hasTrack {
		titleStr = trackViewName(track)
		if st := m.effectiveStreamTitle(); st != "" && track.Stream {
			titleStr = terminalText(st)
		}
	}
	textBudget := max(1, sl.favRect.x-3)
	trackRendered := trackStyle.Render("♪ " + truncate(titleStr, textBudget))

	heart := dimStyle.Render(" " + favHeart + " ")
	if hasTrack && trackFavorited(track, m.favSet, m.radioFavorites, m.loadedPlaylist != "") {
		heart = favMarkerStyle.Render(" " + favHeart + " ")
	}
	leftChunk := fitCell(" "+trackRendered, sl.favRect.x) + fitCell(heart, 3)

	// Center: Shuffle, Prev, Play/Pause, Next, Repeat
	shfBtn := dimStyle.Render(spotifyShuffleGlyph)
	if m.playlist != nil && m.playlist.Shuffled() {
		shfBtn = activeToggle.Render(spotifyShuffleGlyph)
	}
	prevBtn := labelStyle.Render(spotifyPrevGlyph)
	playGlyph := spotifyPlayGlyph
	if m.isPlaying() && (m.player == nil || !m.player.IsPaused()) {
		playGlyph = spotifyPauseGlyph
	}
	playBtn := statusStyle.Render(playGlyph)
	nextBtn := labelStyle.Render(spotifyNextGlyph)

	rptBtn := dimStyle.Render(spotifyRepeatOffGlyph)
	if m.playlist != nil {
		switch m.playlist.Repeat() {
		case playlist.RepeatAll:
			rptBtn = activeToggle.Render(spotifyRepeatOffGlyph)
		case playlist.RepeatOne:
			rptBtn = activeToggle.Render(spotifyRepeatOneGlyph)
		}
	}
	transport := shfBtn + " " + prevBtn + " " + playBtn + " " + nextBtn + " " + rptBtn

	// Right: [☰] [EQ] Vol
	rightChunk := ""
	if sl.queueRect.w > 0 {
		qBtn := dimStyle.Render("[☰]")
		if m.queue.visible {
			qBtn = activeToggle.Render("[☰]")
		}
		eqBtn := dimStyle.Render("[EQ]")
		if sp := m.spotifyPtr(); sp != nil && sp.showEQ && sl.showRight {
			eqBtn = activeToggle.Render("[EQ]")
		}
		volChunk := m.renderSpotifyVolumeBar(sl.volRect.w)
		rightChunk = qBtn + " " + eqBtn + " " + volChunk
	}

	// Stitch Left, Center, Right at exact X coordinates.
	var b strings.Builder
	curX := 0
	b.WriteString(leftChunk)
	curX = lipgloss.Width(leftChunk)

	if sl.shuffleRect.x > curX {
		b.WriteString(strings.Repeat(" ", sl.shuffleRect.x-curX))
		curX = sl.shuffleRect.x
	}
	b.WriteString(transport)
	curX += lipgloss.Width(transport)

	if rightChunk != "" && sl.queueRect.x > curX {
		b.WriteString(strings.Repeat(" ", sl.queueRect.x-curX))
		b.WriteString(rightChunk)
	}
	return fitCell(b.String(), w)
}

func (m Model) renderSpotifyVolumeBar(w int) string {
	if w <= 0 {
		return ""
	}
	if m.player == nil {
		return fitCell(dimStyle.Render("🔊"), w)
	}
	icon := "🔊"
	if m.player.Muted() {
		icon = "🔇"
	}
	minDB := m.player.VolumeMin()
	maxDB := 6.0
	pct := 0.0
	if !m.player.Muted() && maxDB > minDB {
		pct = (m.player.Volume() - minDB) / (maxDB - minDB)
		if pct < 0 {
			pct = 0
		}
		if pct > 1 {
			pct = 1
		}
	}
	numStr := fmt.Sprintf(" %+3.0f dB", m.player.Volume())
	if m.player.Muted() {
		numStr = "   MUTE"
	}
	numRendered := dimStyle.Render(numStr)
	// Reserve 3 cols for icon+space and 7 cols for dB readout (" -12 dB" / "   MUTE")
	barW := max(2, w-3-7)
	filled := int(pct*float64(barW) + 0.5)
	if filled > barW {
		filled = barW
	}
	bar := volBarStyle.Render(strings.Repeat(seekFillGlyph, filled)) +
		seekDimStyle.Render(strings.Repeat(seekEmptyGlyph, barW-filled))
	return fitCell(icon+" "+bar+numRendered, w)
}

func (m Model) renderSpotifySeekRow(sl spotifyLayout) string {
	w := sl.width
	pos, dur := time.Duration(0), time.Duration(0)
	if m.player != nil {
		pos, dur = m.player.PositionAndDuration()
	}
	track, _ := m.currentPlaybackTrack()
	if dur <= 0 && track.Path != "" {
		if secs := track.KnownDurationSecs(); secs > 0 {
			dur = time.Duration(secs) * time.Second
		}
	}

	leftTime := formatMMSS(pos)
	rightTime := "--:--"
	if dur > 0 {
		rightTime = formatMMSS(dur)
	} else if track.Path != "" && track.Stream {
		rightTime = "LIVE"
	}

	barW := max(4, sl.seekRect.w)
	ratio := 0.0
	if dur > 0 {
		ratio = float64(pos) / float64(dur)
		if ratio < 0 {
			ratio = 0
		}
		if ratio > 1 {
			ratio = 1
		}
	}
	headPos := int(ratio * float64(barW-1))
	if headPos < 0 {
		headPos = 0
	}
	if headPos >= barW {
		headPos = barW - 1
	}
	bar := seekFillStyle.Render(strings.Repeat(seekFillGlyph, headPos)) +
		playlistSelectedStyle.Render(seekHeadGlyph) +
		seekDimStyle.Render(strings.Repeat(seekEmptyGlyph, max(0, barW-headPos-1)))

	leftLabel := dimStyle.Render(fmt.Sprintf("%5s ", leftTime))
	rightLabel := dimStyle.Render(fmt.Sprintf(" %-5s", rightTime))

	padLeft := max(0, sl.seekRect.x-6)
	line := strings.Repeat(" ", padLeft) + leftLabel + bar + rightLabel
	return fitCell(line, w)
}

func formatMMSS(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60)
}

// fitCell truncates or right-pads an ANSI string to exact terminal width w.
func fitCell(s string, w int) string {
	if w <= 0 {
		return ""
	}
	cw := lipgloss.Width(s)
	if cw > w {
		s = ansi.Truncate(s, w, "")
		cw = lipgloss.Width(s)
	}
	if cw < w {
		s += strings.Repeat(" ", w-cw)
	}
	return s
}
