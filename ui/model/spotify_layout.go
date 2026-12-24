package model

import (
	"time"

	"github.com/bjarneo/cliamp/favorites"
)

// spotifyRect is a 0-based terminal rectangle used for both rendering and
// mouse hit-testing in Spotify layout mode.
type spotifyRect struct {
	x, y, w, h int
}

func (r spotifyRect) contains(x, y int) bool {
	return r.w > 0 && r.h > 0 && x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// spotifyLayout holds the computed geometry of the 4 Spotify shell regions
// plus the interactive hit-test rectangles for the bottom player bar and
// right pane close button.
type spotifyLayout struct {
	width, height int
	tooSmall      bool

	showSidebar bool
	showRight   bool

	sidebarRect spotifyRect
	mainRect    spotifyRect
	rightRect   spotifyRect
	playerRect  spotifyRect

	mainContentX int
	mainContentY int
	mainContentW int
	mainContentH int

	rightCloseRect spotifyRect

	// Bottom player bar hit targets (in terminal coordinates).
	favRect     spotifyRect
	shuffleRect spotifyRect
	prevRect    spotifyRect
	playRect    spotifyRect
	nextRect    spotifyRect
	repeatRect  spotifyRect
	seekRect    spotifyRect
	queueRect   spotifyRect
	eqRect      spotifyRect
	volRect     spotifyRect
}

type spotifyClickTarget int

const (
	clickTargetNone spotifyClickTarget = iota
	clickTargetMainList
)

type spotifySidebarItemKind int

const (
	sidebarItemNowPlaying spotifySidebarItemKind = iota
	sidebarItemYouTubeSearch
	sidebarItemFilter
	sidebarItemFiles
	sidebarItemFavorites
	sidebarItemQueue
	sidebarItemProviders
	sidebarItemPlaylist
	sidebarItemNewPlaylist
)

type spotifySidebarItem struct {
	kind  spotifySidebarItemKind
	label string
	name  string // playlist name when kind == sidebarItemPlaylist
}

type spotifySidebarCacheKey struct {
	width          int
	height         int
	focusSidebar   bool
	focusProvider  bool
	screen         topLevelScreen
	loadedPlaylist string
	selPlaylist    string
	cursor         int
	scroll         int
	playlistsGen   uint64
	multiProvider  bool
	hasLocalProv   bool
	themeIdx       int
	styleGen       uint64
}

type spotifySidebarCache struct {
	key   spotifySidebarCacheKey
	value string
	valid bool
}

// spotifyState holds layout geometry, navigation, and mouse interaction state
// specific to Spotify layout mode. Stored behind a pointer on Model so
// Model's value-copy footprint stays small.
type spotifyState struct {
	geom spotifyLayout

	showEQ bool

	sidebarCursor int
	sidebarScroll int
	playlists     []string
	playlistsGen  uint64
	sidebarCache  spotifySidebarCache

	lastClickTarget spotifyClickTarget
	lastClickRow    int
	lastClickAt     time.Time
}

func (m Model) spotifyPtr() *spotifyState {
	if m.caches == nil {
		return nil
	}
	return m.caches.spotify
}

func (m *Model) ensureSpotify() *spotifyState {
	c := m.ensureCaches()
	if c.spotify == nil {
		c.spotify = &spotifyState{}
	}
	return c.spotify
}

func (m Model) spotifyGeometry() spotifyLayout {
	sp := m.spotifyPtr()
	if sp == nil {
		return spotifyLayout{}
	}
	return sp.geom
}

const (
	spotifyPlayerBarHeight = 3 // 1 divider line + 2 content rows
	spotifySidebarMinW     = 20
	spotifySidebarMaxW     = 26
	spotifyRightMinW       = 26
	spotifyRightMaxW       = 30
	spotifyMainMinW        = 34

	// 1-cell transport button glyphs (each padded to exactly 3 terminal cells)
	// so view rendering and mouse hit-testing stay aligned across Windows and
	// Unix terminals without emoji-width drift.
	spotifyShuffleGlyph   = " ⇄ "
	spotifyPrevGlyph      = " « "
	spotifyPlayGlyph      = " ▶\uFE0E "
	spotifyPauseGlyph     = " ‖ "
	spotifyNextGlyph      = " » "
	spotifyRepeatOffGlyph = " ↻ "
	spotifyRepeatOneGlyph = " ∞ "
)

// computeSpotifyLayout computes responsive 1-, 2-, or 3-column geometry plus
// a fixed 3-row bottom player bar (divider + 2 rows).
func computeSpotifyLayout(width, height int, rightOpen, hideHelpBar bool) spotifyLayout {
	sl := spotifyLayout{width: width, height: height}
	if width < 40 || height < 10 {
		sl.tooSmall = true
		return sl
	}

	topH := height - spotifyPlayerBarHeight
	sl.playerRect = spotifyRect{x: 0, y: topH, w: width, h: spotifyPlayerBarHeight}

	// Sidebar shows when terminal is >= 74 cols.
	var sidebarW int
	if width >= 74 {
		sidebarW = min(spotifySidebarMaxW, max(spotifySidebarMinW, width/5))
		sl.showSidebar = true
	}

	// Right pane (Settings / EQ / Visualizer) shows when open and terminal fits
	// all three columns without crowding the center track list.
	var rightW int
	if rightOpen {
		candidateRight := min(spotifyRightMaxW, max(spotifyRightMinW, width/4))
		dividers := 1
		if sl.showSidebar {
			dividers = 2
		}
		if width-sidebarW-candidateRight-dividers >= spotifyMainMinW {
			rightW = candidateRight
			sl.showRight = true
		}
	}

	x := 0
	if sl.showSidebar {
		sl.sidebarRect = spotifyRect{x: x, y: 0, w: sidebarW, h: topH}
		x += sidebarW + 1 // 1-col vertical divider
	}

	mainW := width - x
	if sl.showRight {
		mainW -= rightW + 1 // 1-col vertical divider
	}
	sl.mainRect = spotifyRect{x: x, y: 0, w: max(1, mainW), h: topH}
	sl.mainContentX = sl.mainRect.x + 1
	sl.mainContentY = sl.mainRect.y + 2 // header row + divider row
	sl.mainContentW = max(1, sl.mainRect.w-2)
	helpRows := 0
	if !hideHelpBar && sl.mainRect.h >= 8 {
		helpRows = 1
	}
	sl.mainContentH = max(1, sl.mainRect.h-2-helpRows)

	if sl.showRight {
		rx := sl.mainRect.x + sl.mainRect.w + 1
		sl.rightRect = spotifyRect{x: rx, y: 0, w: rightW, h: topH}
		sl.rightCloseRect = spotifyRect{x: rx + rightW - 4, y: 0, w: 3, h: 1}
	}

	// Compute bottom player bar hit targets deterministically so view and
	// mouse hit-testing always agree.
	row1 := sl.playerRect.y + 1
	row2 := sl.playerRect.y + 2

	// Left zone: track info + heart (about 30% width)
	leftW := max(16, min(36, width*30/100))
	sl.favRect = spotifyRect{x: leftW - 3, y: row1, w: 3, h: 1}

	// Right zone: [☰] [EQ] 🔊 ████████ 89% (about 34% width)
	rightZoneW := max(22, min(38, width*34/100))
	rightStart := width - rightZoneW
	if rightStart < leftW+20 {
		rightStart = leftW + 20
		rightZoneW = max(0, width-rightStart)
	}
	if rightZoneW >= 18 {
		sl.queueRect = spotifyRect{x: rightStart, y: row1, w: 3, h: 1}
		sl.eqRect = spotifyRect{x: rightStart + 4, y: row1, w: 4, h: 1}
		volX := rightStart + 9
		volW := max(8, width-volX-1)
		sl.volRect = spotifyRect{x: volX, y: row1, w: volW, h: 1}
	}

	// Center zone: transport buttons on row1, seek bar on row2.
	centerStart := leftW
	centerW := max(16, rightStart-centerStart)
	transportW := 19 // five 3-cell buttons separated by single spaces
	tx := centerStart + max(0, (centerW-transportW)/2)
	sl.shuffleRect = spotifyRect{x: tx, y: row1, w: 3, h: 1}
	sl.prevRect = spotifyRect{x: tx + 4, y: row1, w: 3, h: 1}
	sl.playRect = spotifyRect{x: tx + 8, y: row1, w: 3, h: 1}
	sl.nextRect = spotifyRect{x: tx + 12, y: row1, w: 3, h: 1}
	sl.repeatRect = spotifyRect{x: tx + 16, y: row1, w: 3, h: 1}

	// Seek bar spans centered 60% of total width on row2 (excluding 6-char time labels).
	seekTotalW := max(20, min(width-4, width*64/100))
	seekStartX := (width - seekTotalW) / 2
	// Reserve 6 chars on left ("00:00 ") and 6 chars on right (" 00:00").
	barX := seekStartX + 6
	barW := max(6, seekTotalW-12)
	sl.seekRect = spotifyRect{x: barX, y: row2, w: barW, h: 1}

	return sl
}

func (m *Model) recomputeSpotifyLayout(width, height int, visDisabled bool, key layoutInputs) {
	sp := m.ensureSpotify()
	sl := computeSpotifyLayout(width, height, sp.showEQ, m.hideHelpBar)
	sp.geom = sl

	layout := frameLayout{
		frameWidth: width,
		panelWidth: sl.mainContentW,
		paddingH:   0,
		paddingV:   0,
		footerRows: spotifyPlayerBarHeight,
	}
	if sl.tooSmall {
		layout.tier = layoutTooSmall
	} else {
		layout.tier = layoutFull
		layout.bodyRows = sl.mainContentH
		m.plVisible = sl.mainContentH
		// Visualizer stays disabled in Spotify layout for minimal CPU usage.
		_ = visDisabled
	}
	layout.fullVisualizerRows = max(1, height-6)
	if m.fullVis && m.pureVis {
		layout.fullVisualizerRows = max(1, height)
	}

	m.layout = layout
	m.layoutKey = key
	m.layoutValid = true

	if m.vis != nil {
		if m.fullVis {
			m.vis.Cols = width
			m.vis.Rows = layout.fullVisualizerRows
		} else if layout.visualizerRows > 0 {
			m.vis.Cols = layout.builtinVisCols
			m.vis.Rows = layout.visualizerRows
		} else {
			m.vis.Cols = 0
			m.vis.Rows = 0
		}
	}
}

// spotifySidebarItems returns the ordered items rendered in the left sidebar.
func (m Model) spotifySidebarItems() []spotifySidebarItem {
	items := []spotifySidebarItem{
		{kind: sidebarItemNowPlaying, label: "Now Playing"},
		{kind: sidebarItemYouTubeSearch, label: "Search YouTube"},
		{kind: sidebarItemFilter, label: "Filter Tracks"},
		{kind: sidebarItemFiles, label: "Browse Files"},
		{kind: sidebarItemFavorites, label: "Favorites"},
		{kind: sidebarItemQueue, label: "Queue"},
	}
	if len(m.providers) > 1 {
		items = append(items, spotifySidebarItem{kind: sidebarItemProviders, label: "Sources / Radio"})
	}
	if sp := m.spotifyPtr(); sp != nil {
		for _, name := range sp.playlists {
			if name == favorites.PlaylistName {
				continue
			}
			items = append(items, spotifySidebarItem{
				kind:  sidebarItemPlaylist,
				label: name,
				name:  name,
			})
		}
	}
	if m.localProvider != nil {
		items = append(items, spotifySidebarItem{kind: sidebarItemNewPlaylist, label: "+ New Playlist"})
	}
	return items
}

// refreshSpotifyPlaylists updates the cached local playlist names for the sidebar.
func (m *Model) refreshSpotifyPlaylists() {
	sp := m.ensureSpotify()
	if m.localProvider == nil {
		sp.playlists = nil
		sp.playlistsGen++
		return
	}
	lists, err := m.localProvider.Playlists()
	if err != nil {
		return
	}
	names := make([]string, 0, len(lists))
	for _, p := range lists {
		if p.Name == "" || p.Name == favorites.PlaylistName {
			continue
		}
		names = append(names, p.Name)
	}
	sp.playlists = names
	sp.playlistsGen++
}
