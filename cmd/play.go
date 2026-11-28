package cmd

import "github.com/spf13/cobra"

var playCmd = playbackCommand(&cobra.Command{
	Use:   "play",
	Short: "Resume what Spotify plays",
	Long: `Resume what Spotify plays, on the device it was paused on. On spot-go's own
device, Soloist itself resumes, at once. When Spotify plays on no device, as
a while after a pause, it resumes on spot-go's own device, while spot-go runs
on this computer, or plays in the background.

It prints nothing, and does nothing when Spotify plays already. It fails when
Spotify plays on no device it can resume on. With -v, it then shows what
Spotify plays, as status does, once Spotify reports the play, or after 10
seconds what Spotify reports then, with a warning.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
	Example: `  spot-go play
  spot-go play -v`,
}, playChange)

func init() {
	rootCmd.AddCommand(playCmd)
}
