package cmd

import "github.com/spf13/cobra"

var pauseCmd = playbackCommand(&cobra.Command{
	Use:   "pause",
	Short: "Pause what Spotify plays",
	Long: `Pause what Spotify plays, on any device. On spot-go's own device, Soloist
itself pauses, at once.

It prints nothing, and does nothing when Spotify is paused already. It fails
when nothing is playing, as when Spotify plays on no device. With -v, it then
shows what Spotify plays, as status does, once Spotify reports the pause, or
after 10 seconds what Spotify reports then, with a warning.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
	Example: `  spot-go pause
  spot-go pause -v`,
}, pauseChange)

func init() {
	rootCmd.AddCommand(pauseCmd)
}
