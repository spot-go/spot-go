package cmd

import "github.com/spf13/cobra"

var playCmd = playbackCommand(&cobra.Command{
	Use:   "play",
	Short: "Resume what Spotify plays",
	Long: `Resume what Spotify plays, on the device it was paused on. On spot-go's own
device, Soloist itself resumes, at once. When Spotify plays on no device, as
a while after a pause, it resumes on spot-go's own device, as space does in
the player: on the Soloist spot-go runs on this computer, or plays in the
background, or else on one it starts, as spot-go does, with the Soloist build
spot-go downloaded last. That one keeps playing once the command ends, with
spot-go in the background, as when you quit spot-go and keep the music
playing.

It prints nothing, and does nothing when Spotify plays already. It fails when
Spotify plays on no device and it can't start Soloist, as before you set
Soloist up with spot-go, or once its build expired. With -v, it then shows
what Spotify plays, as status does, once Spotify reports the play, or after
10 seconds what Spotify reports then, with a warning.

It uses the Spotify login of spot-go, so log in with spot-go first. It runs
while spot-go runs too.`,
	Example: `  spot-go play
  spot-go play -v`,
}, playChange)

func init() {
	rootCmd.AddCommand(playCmd)
}
