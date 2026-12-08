---
title: Releasing
weight: 1
---

## Running a release

Run the Release workflow (`.github/workflows/release.yml`) with the version to release: in the repository's Actions tab, pick Release, then Run workflow, keep `main` as the branch, type the version, such as `1.2.3`, and press Run workflow. Or, with the [GitHub CLI](https://cli.github.com):

```bash
gh workflow run release.yml -f version=1.2.3
gh run watch
```

It tags the latest commit of main with `v1.2.3` and releases it. It stops, without tagging, when the version isn't like `1.2.3` or `1.2.3-rc.1` (a `v` in front is fine), when it's tagged already, when it doesn't come after the latest release, or when the workflow runs from another branch than main. It stops too when main changed since the run started: start a new run then, as running the same run again would stop again. Releases run one at a time: a second one waits for the first.

Pushing a tag releases too, with the same workflow:

```bash
git tag v1.2.3
git push origin v1.2.3
```

## What a release publishes

The Release workflow runs [GoReleaser](https://goreleaser.com) with `.goreleaser.yaml` on a macOS runner: the macOS build needs cgo and the macOS SDK, and the Linux builds need no cgo, so they cross-compile there too. It:

- creates the GitHub release, with an archive for each platform, the `.deb`, `.rpm` and `.apk` packages, and `checksums.txt`
- pushes the cask to [spot-go/homebrew-tap](https://github.com/spot-go/homebrew-tap)
- pushes `spot-go-bin` to the AUR
- pushes the Nix package to [spot-go/nur-packages](https://github.com/spot-go/nur-packages), at `pkgs/spot-go/default.nix`

A version with a pre-release suffix, such as `1.2.3-rc.1`, makes a pre-release on GitHub only, without Homebrew, the AUR or nur-packages. Running the Release workflow without a version, from any branch, builds everything without publishing it, and keeps the archives, the packages, the cask, the `PKGBUILD` and the Nix file in the run's artifacts.

## Setting up

The release needs, once:

1. This repository in the [spot-go](https://github.com/spot-go) GitHub organization, at `spot-go/spot-go` as its module path says, and public, so anyone can download the release and `go install` finds it.
2. The [spot-go/homebrew-tap](https://github.com/spot-go/homebrew-tap) repository, public and with a first commit, such as a README.
3. The [spot-go/nur-packages](https://github.com/spot-go/nur-packages) repository, public and made from the [NUR packages template](https://github.com/nix-community/nur-packages-template), with `nurRepo` set to `spot-go` in its `.github/workflows/build.yml`.
4. An [AUR account](https://aur.archlinux.org/register) with an SSH key without a passphrase, such as one made with `ssh-keygen -t ed25519 -N '' -f aur`: the public key goes in the account's settings.
5. These secrets in this repository's Actions settings:
   - `PACKAGES_GITHUB_TOKEN`: a fine-grained personal access token, with the spot-go organization as its resource owner, and read and write access to the contents of homebrew-tap and nur-packages. Such a token expires, so renew it before it does.
   - `AUR_KEY`: the private SSH key of the AUR account. Without it, the release leaves out the AUR.

After the first release pushed `pkgs/spot-go/default.nix` to nur-packages, add `spot-go = pkgs.callPackage ./pkgs/spot-go { };` to its `default.nix`, and [add it to NUR](https://github.com/nix-community/NUR#how-to-add-your-own-repository). Before that, the file the line points to doesn't exist, so nur-packages wouldn't evaluate.

## When a release fails

The GitHub release comes out before Homebrew, the AUR and nur-packages. If one of them fails, such as with an expired token, fix it and run the failed job again: it uploads the release's files again and goes on to the packages. If the AUR got the version the first time, it fails the second time with nothing to commit, which is harmless. A run with a version runs again the same way, and releases the tag it made. That's also the way when it failed before the GitHub release for a reason that needs no new commit, such as a network error. When the fix needs a new commit, such as for a build error, the version is used up, as Go's module mirror may have it already: delete the tag, from the repository's tags page or with `git push --delete origin v1.2.3`, so the next release's notes start from the latest release, then release the next version.
