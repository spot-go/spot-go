package cmd

import "github.com/spf13/cobra"

var toggleCmd = playbackCommand(&cobra.Command{
	Use:   "toggle",
	Short: "Pause what Spotify plays, or resume it",
	Long: `Pause what Spotify plays, or resume it when it is paused, as space does in
the player: see spot-go help pause and spot-go help play. On spot-go's own
device, Soloist itself pauses or resumes, at once.

It prints nothing. When Spotify plays on no device, it plays as play does,
and fails when play does. With -v, it then shows what Spotify plays, as
status does, once Spotify reports the change, or after 10 seconds what
Spotify reports then, with a warning.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
	Example: `  spot-go toggle
  spot-go toggle -v`,
}, toggleChange)

func init() {
	rootCmd.AddCommand(toggleCmd)
}
