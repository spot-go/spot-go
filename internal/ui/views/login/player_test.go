package login

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/spot-go/spot-go/internal/config"
	libspotify "github.com/zmb3/spotify/v2"
)

// Bubble Tea says the colors of the terminal once, before the player shows, and
// the player shows covers in iTerm2 only with colors.
func TestPlayerKnowsTheColorsOfTheTerminal(t *testing.T) {
	old := config.LibraryFile
	config.LibraryFile = filepath.Join(t.TempDir(), "library.json")
	t.Cleanup(func() { config.LibraryFile = old })

	for profile, want := range map[colorprofile.Profile]bool{colorprofile.TrueColor: true, colorprofile.ASCII: false} {
		var m tea.Model = NewModel(nil)
		for _, msg := range []tea.Msg{
			tea.ColorProfileMsg{Profile: profile},
			tea.WindowSizeMsg{Width: 100, Height: 40},
			libspotify.PlayerDevice{ID: "soloist", Name: "spot-go"},
			tea.TerminalVersionMsg{Name: "iTerm2 3.7.11"},
		} {
			m, _ = m.Update(msg)
		}
		// The square that shows without a cover, as nothing plays.
		if got := strings.Contains(m.View().Content, "♪"); got != want {
			t.Errorf("with %v, the player has room for the cover: %t, want %t", profile, got, want)
		}
	}
}
