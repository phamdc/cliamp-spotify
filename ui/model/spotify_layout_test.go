package model

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/bjarneo/cliamp/playlist"
	"github.com/bjarneo/cliamp/ui"
)

func newSpotifyTestModel(width, height int) Model {
	pl := playlist.New()
	pl.Add(
		playlist.Track{Path: "/music/track1.m4a", Title: "Track One", Artist: "Artist A", DurationSecs: 200},
		playlist.Track{Path: "/music/track2.m4a", Title: "Track Two", Artist: "Artist B", DurationSecs: 180},
		playlist.Track{Path: "/music/track3.flac", Title: "Track Three", Artist: "Artist C", DurationSecs: 240},
	)
	eng := &playbackFakeEngine{}
	m := Model{
		player:   eng,
		playlist: pl,
		vis:      ui.NewVisualizer(float64(eng.SampleRate())),
		width:    width,
		height:   height,
		focus:    focusPlaylist,
	}
	m.vis.Mode = ui.VisBars
	m.SetSpotifyLayout(true)
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return next.(Model)
}

func TestSpotifyLayoutBreakpoints(t *testing.T) {
	// Wide terminal with right pane closed (default)
	m := newSpotifyTestModel(140, 40)
	if !m.spotifyGeometry().showSidebar {
		t.Fatal("expected sidebar visible at 140x40")
	}
	if m.spotifyGeometry().showRight {
		t.Fatal("expected right pane closed by default in Spotify layout")
	}
	if m.visualizerVisible() {
		t.Fatal("expected visualizerVisible() == false when right pane is closed (lightweight idle)")
	}

	// Open right pane at wide terminal -> 3 columns
	m.SetHideSettingsPane(false)
	if !m.spotifyGeometry().showRight {
		t.Fatal("expected right pane visible at 140x40 when opened")
	}

	// Narrow terminal -> sidebar hides cleanly, no panic
	next, _ := m.Update(tea.WindowSizeMsg{Width: 65, Height: 24})
	m = next.(Model)
	if m.spotifyGeometry().showSidebar {
		t.Fatal("expected sidebar hidden at width 65")
	}
	if m.spotifyGeometry().tooSmall {
		t.Fatal("expected 65x24 not tooSmall")
	}

	// Too small terminal
	next, _ = m.Update(tea.WindowSizeMsg{Width: 35, Height: 8})
	m = next.(Model)
	if !m.spotifyGeometry().tooSmall {
		t.Fatal("expected 35x8 to be tooSmall")
	}
}

func TestSpotifyViewRendersExactDimensionsAndMouseMode(t *testing.T) {
	m := newSpotifyTestModel(120, 32)
	v := m.View()
	if v.MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("MouseMode = %v, want MouseModeCellMotion", v.MouseMode)
	}
	plain := ansi.Strip(v.Content)
	lines := strings.Split(plain, "\n")
	if len(lines) != 32 {
		t.Fatalf("rendered %d lines, want 32", len(lines))
	}
	for _, want := range []string{"CLIAMP", "Now Playing", "Search YouTube", "Browse Files", "Queue", "[EQ]", "dB"} {
		if !strings.Contains(plain, want) {
			t.Errorf("expected rendered view to contain %q", want)
		}
	}
	if strings.Contains(plain, "[Vis]") {
		t.Errorf("expected [Vis] button to be removed from Spotify player bar")
	}
}

func TestSpotifyMouseInteractions(t *testing.T) {
	m := newSpotifyTestModel(130, 34)
	sl := m.spotifyGeometry()

	// Click [EQ] button -> opens EQ pane (visualizer stays off for low CPU)
	next, _ := m.Update(tea.MouseClickMsg{X: sl.eqRect.x + 1, Y: sl.eqRect.y, Button: tea.MouseLeft})
	m = next.(Model)
	if !m.ensureSpotify().showEQ || !m.spotifyGeometry().showRight {
		t.Fatal("clicking [EQ] should open EQ pane")
	}
	if m.visualizerVisible() {
		t.Fatal("opening [EQ] must keep visualizerVisible() == false")
	}

	// Click [×] on right pane -> closes EQ pane
	next, _ = m.Update(tea.MouseClickMsg{X: m.spotifyGeometry().rightCloseRect.x + 1, Y: m.spotifyGeometry().rightCloseRect.y, Button: tea.MouseLeft})
	m = next.(Model)
	if m.ensureSpotify().showEQ || m.spotifyGeometry().showRight {
		t.Fatal("clicking [×] should close right pane completely")
	}

	// Click "Search YouTube" (sidebar row 3) -> opens YouTube/provider search
	next, _ = m.Update(tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft})
	m = next.(Model)
	if !m.netSearch.active && !m.searchOverlay.visible {
		t.Fatal("clicking Search YouTube in sidebar should open YouTube/provider search")
	}

	// Click [☰] -> toggles queue overlay
	next, _ = m.Update(tea.MouseClickMsg{X: m.spotifyGeometry().queueRect.x + 1, Y: m.spotifyGeometry().queueRect.y, Button: tea.MouseLeft})
	m = next.(Model)
	if !m.queue.visible {
		t.Fatal("clicking [☰] should open queue view")
	}
	// Click "Now Playing" (sidebar row 2) -> returns to screenMain
	next, _ = m.Update(tea.MouseClickMsg{X: 3, Y: 2, Button: tea.MouseLeft})
	m = next.(Model)
	if m.queue.visible || m.activeScreen() != screenMain {
		t.Fatal("clicking Now Playing in sidebar should return to screenMain")
	}

	// Click Shuffle button -> toggles shuffle
	next, _ = m.Update(tea.MouseClickMsg{X: m.spotifyGeometry().shuffleRect.x + 1, Y: m.spotifyGeometry().shuffleRect.y, Button: tea.MouseLeft})
	m = next.(Model)
	if !m.playlist.Shuffled() {
		t.Fatal("clicking Shuffle button should enable shuffle")
	}

	// Click Repeat button -> cycles repeat
	next, _ = m.Update(tea.MouseClickMsg{X: m.spotifyGeometry().repeatRect.x + 1, Y: m.spotifyGeometry().repeatRect.y, Button: tea.MouseLeft})
	m = next.(Model)
	if m.playlist.Repeat() == playlist.RepeatOff {
		t.Fatal("clicking Repeat button should cycle repeat mode")
	}

	// Click out of bounds -> must not panic
	next, _ = m.Update(tea.MouseClickMsg{X: 999, Y: 999, Button: tea.MouseLeft})
	m = next.(Model)

	// Wheel down anywhere (e.g. even over sidebar while focus is playlist) moves 1 item at a time
	m.plCursor = 0
	next, _ = m.Update(tea.MouseWheelMsg{X: 3, Y: 5, Button: tea.MouseWheelDown})
	m = next.(Model)
	if m.plCursor != 1 {
		t.Fatalf("wheel down should move plCursor by 1, got %d", m.plCursor)
	}
}

func TestSpotifySidebarKeyboardNavigation(t *testing.T) {
	m := newSpotifyTestModel(120, 32)
	m.focus = focusSidebar
	m.ensureSpotify().sidebarCursor = 0

	// Move down 3 times (0: Now Playing -> 1: Search YouTube -> 2: Filter Tracks -> 3: Browse Files)
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = next.(Model)
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = next.(Model)
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = next.(Model)
	if m.ensureSpotify().sidebarCursor != 3 {
		t.Fatalf("sidebarCursor = %d, want 3", m.ensureSpotify().sidebarCursor)
	}

	// Pressing playback shortcut 'z' (shuffle) while sidebar has focus still works
	next, _ = m.Update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	m = next.(Model)
	if !m.playlist.Shuffled() {
		t.Fatal("pressing 'z' while sidebar has focus should still toggle shuffle")
	}

	// Press Enter -> opens File Browser
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	if !m.fileBrowser.visible {
		t.Fatal("pressing Enter on Browse Files in sidebar should open file browser")
	}
}

func TestSpotifyTabCyclesToRightPaneAndHideHelpBarExpandsBody(t *testing.T) {
	m := newSpotifyTestModel(140, 40)

	// Hiding the help bar should immediately give the reclaimed row to mainContentH & plVisible.
	beforeH := m.spotifyGeometry().mainContentH
	m.SetHideHelpBar(true)
	if got := m.spotifyGeometry().mainContentH; got != beforeH+1 {
		t.Fatalf("mainContentH with hideHelpBar = %d, want %d", got, beforeH+1)
	}
	if m.plVisible != beforeH+1 {
		t.Fatalf("plVisible with hideHelpBar = %d, want %d", m.plVisible, beforeH+1)
	}

	// Open right pane and verify Tab cycles Playlist -> Sidebar -> Settings/EQ instead of looping back.
	m.SetHideSettingsPane(false)
	m.focus = focusPlaylist

	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = next.(Model)
	if m.focus != focusSidebar {
		t.Fatalf("after 1st Tab focus = %v, want focusSidebar", m.focus)
	}

	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = next.(Model)
	if m.focus == focusPlaylist || m.focus == focusSidebar {
		t.Fatalf("after 2nd Tab focus = %v, expected focus in right Settings/EQ pane", m.focus)
	}

	// Shift+Tab from the first right-pane focus returns to focusSidebar.
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	m = next.(Model)
	if m.focus != focusSidebar {
		t.Fatalf("after Shift+Tab focus = %v, want focusSidebar", m.focus)
	}

	// Closing right pane while focused on it normalizes focus back to focusPlaylist.
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = next.(Model)
	m.SetHideSettingsPane(true)
	if m.focus != focusPlaylist {
		t.Fatalf("closing right pane while focused on it left focus = %v, want focusPlaylist", m.focus)
	}
}
