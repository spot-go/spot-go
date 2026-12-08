package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// output has what spot-go writes in the tests. It is the same for all of
// them, as Cobra's completion commands keep writing to the writer spot-go had
// when they were added, as it first ran.
var output bytes.Buffer

// execute runs spot-go with args, as the shell would, and returns what it
// wrote.
func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()

	output.Reset()
	resetFlags(rootCmd)
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&output)
	rootCmd.SetArgs(args)
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		resetFlags(rootCmd)
	})
	err := rootCmd.Execute()
	return output.String(), err
}

// resetFlags sets the flags of c and its commands back to their defaults,
// as for a new run of spot-go.
func resetFlags(c *cobra.Command) {
	reset := func(f *pflag.Flag) {
		_ = f.Value.Set(f.DefValue)
		f.Changed = false
	}
	c.Flags().VisitAll(reset)
	c.PersistentFlags().VisitAll(reset)
	for _, sub := range c.Commands() {
		resetFlags(sub)
	}
}

func TestHelpListsTheCommands(t *testing.T) {
	out, err := execute(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"status", "statusline", "play", "pause", "toggle", "devices", "completion", "help"} {
		if !strings.Contains(out, "\n  "+c+" ") {
			t.Errorf("help doesn't list %s:\n%s", c, out)
		}
	}
	if strings.Contains(out, "background") {
		t.Errorf("help lists the background command:\n%s", out)
	}
}

func TestShellCompletesTheCommands(t *testing.T) {
	out, err := execute(t, cobra.ShellCompRequestCmd, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for line := range strings.Lines(out) {
		if name, _, ok := strings.Cut(line, "\t"); ok {
			names = append(names, name)
		}
	}
	want := "completion devices help pause play status statusline toggle"
	if got := strings.Join(names, " "); got != want {
		t.Fatalf("completes %q, want %s:\n%s", got, want, out)
	}

	for _, tt := range []struct{ command, flag string }{
		{"status", "--json"},
		{"status", "--queue"},
		{"play", "--verbose"},
		{"pause", "--verbose"},
		{"toggle", "--verbose"},
		{"devices", "--json"},
		{"devices", "--verbose"},
	} {
		out, err = execute(t, cobra.ShellCompRequestCmd, tt.command, "--")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, tt.flag+"\t") {
			t.Fatalf("%s completes no %s:\n%s", tt.command, tt.flag, out)
		}
	}
}

func TestCompletionScripts(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			out, err := execute(t, "completion", shell)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "spot-go") || !strings.Contains(out, cobra.ShellCompRequestCmd) {
				t.Fatalf("the %s script doesn't complete spot-go:\n%s", shell, out)
			}
		})
	}
}

func TestUnknownCommandFails(t *testing.T) {
	out, err := execute(t, "statsu")
	if err == nil || !strings.Contains(out, `unknown command "statsu"`) || !strings.Contains(out, "status") {
		t.Fatalf("spot-go statsu = %v:\n%s\nwant an unknown command that suggests status", err, out)
	}
}

func TestStatusTakesNoArguments(t *testing.T) {
	cmd, rest, err := rootCmd.Find([]string{"status", "now"})
	if err != nil || cmd != statusCmd {
		t.Fatalf("spot-go status now runs %v, %v, want status", cmd, err)
	}
	if err := cmd.ValidateArgs(rest); err == nil {
		t.Fatal("spot-go status now takes now")
	}
}
