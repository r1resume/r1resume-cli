# Install r1r

## Homebrew

Install `r1r` on an Apple silicon Mac with Homebrew.

```sh
brew install --cask r1resume/tap/r1r
```

Homebrew manages updates for cask installations.

```sh
brew update
brew upgrade --cask r1r
```

## Direct download

Download the archive for your operating system and processor from [GitHub Releases](https://github.com/r1resume/r1resume-cli/releases). You can verify its SHA-256 digest against the release's `checksums.txt`. To upgrade, repeat the installation with the new archive.

| Operating system | Processor | Archive suffix |
| --- | --- | --- |
| macOS | Apple silicon | `_darwin_arm64.tar.gz` |
| Linux | x86-64 (`uname -m` prints `x86_64`) | `_linux_amd64.tar.gz` |
| Linux | ARM64 (`uname -m` prints `aarch64`) | `_linux_arm64.tar.gz` |
| Windows | x64 (see Settings → System → About → System type) | `_windows_amd64.zip` |
| Windows | ARM64 (see Settings → System → About → System type) | `_windows_arm64.zip` |

On macOS and Linux, extract the archive and run these commands from the directory containing `r1r`.

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 ./r1r "$HOME/.local/bin/r1r"
export PATH="$HOME/.local/bin:$PATH"
r1r doctor
```

Add the `export` line to your shell startup file if you want `r1r` available in new terminal sessions.

On Windows, extract the ZIP and run these commands in PowerShell from the directory containing `r1r.exe`.

```powershell
$bin = Join-Path $env:LOCALAPPDATA 'Programs\r1r'
New-Item -ItemType Directory -Force $bin | Out-Null
Copy-Item .\r1r.exe $bin
$env:Path = "$bin;$env:Path"
r1r doctor
```

For future terminals, add the installation directory (`%LOCALAPPDATA%\Programs\r1r`) to your user `Path` in Windows Environment Variables.

## Build from source

Use the Go version specified in `go.mod` and run the following from the repository root. Put the Go binary directory (`go env GOBIN`, or `$(go env GOPATH)/bin` when unset) on your `PATH`.

```sh
go install ./cmd/r1r
```

Source builds without a release version report `r1r version dev`.

The standard source build leaves telemetry disabled. To enable it, set
`POSTHOG_API_KEY` in your build shell before running this command.

```sh
go install -ldflags "-X github.com/r1resume/r1resume-cli/internal/analytics.projectKey=${POSTHOG_API_KEY}" ./cmd/r1r
```

The project token is embedded in the binary. GitHub release builds read it
from the repository's `POSTHOG_API_KEY` Actions secret.

Check your installation with `r1r --version`, then [find your first job](../README.md#find-your-first-job).
