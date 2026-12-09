---
title: Shell completion
weight: 5
---

The Homebrew cask, the AUR package, the Debian, Fedora and Alpine packages and the Nix package install the completion of bash, zsh and fish, so `spot-go <tab>` completes the commands and their flags, and `spot-go devices <tab>` the names of your devices, as Spotify lists them then. bash needs the `bash-completion` package. With Homebrew, zsh needs Homebrew's completions in its `fpath`, as [Homebrew's Shell Completion](https://docs.brew.sh/Shell-Completion) shows.

With the install script or `go install`, `spot-go completion <shell>` writes the completion script of that shell (bash, zsh, fish or powershell), and `spot-go completion <shell> --help` shows how to load it. For example:

{{< tabs >}}
  {{< tab name="bash" >}}

With bash-completion 2 (on macOS, Homebrew's bash and bash-completion@2):

```bash
mkdir -p ~/.local/share/bash-completion/completions
spot-go completion bash > ~/.local/share/bash-completion/completions/spot-go
```

  {{< /tab >}}
  {{< tab name="zsh" >}}

In `~/.zshrc`, after `compinit`:

```bash
source <(spot-go completion zsh)
```

  {{< /tab >}}
  {{< tab name="fish" >}}

```bash
spot-go completion fish > ~/.config/fish/completions/spot-go.fish
```

  {{< /tab >}}
{{< /tabs >}}
