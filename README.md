# r1resume-cli

A command-line app for finding jobs, tailoring resumes, and managing applications.

## Install

### Homebrew

Install `r1r` on an Apple silicon Mac with Homebrew.

```sh
brew install --cask r1resume/tap/r1r
```

Homebrew manages updates for cask installations.

```sh
brew update
brew upgrade --cask r1r
```

### Direct download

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

### Build from source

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

## First run

```sh
r1r --version
r1r --help
r1r doctor
```

Doctor reports dependencies for the full workflow. Use the dependency list below to see which tools your commands need.

The CLI stores settings, saved jobs, browser sessions, and resumes in `~/.r1r/`.

## Agent skill

Optionally install the bundled guide for agents that load skills from `~/.agents/skills`.

```sh
r1r skill setup
```

Setup prints the installed path, `~/.agents/skills/r1r/SKILL.md`. Rerun setup after upgrading `r1r`. If the installed guide already matches the bundled copy, setup leaves it in place. If it differs, review the existing guide and use `r1r skill setup --force` when you want to replace it.

Run `r1r skill remove` to uninstall the guide. Use `r1r skill remove --force` to remove a differing copy. Removal also cleans up the `r1r` directory when it is empty.

To use another parent skills directory, pass it to both commands:

```sh
r1r skill setup --dir /path/to/skills
r1r skill remove --dir /path/to/skills
```

Both commands work offline without r1r configuration, the database, a browser, or Docker.

## Dependency doctor

Use doctor to diagnose dependencies and get manual setup guidance:

```sh
r1r doctor
```

CLI output shows successful checks on one line and keeps guidance visible for problems or unverified checks. Use `r1r doctor --verbose` (or `-v`) for full explanations and state locations. Status icons are colored in terminals; redirected output, `TERM=dumb`, and a nonempty `NO_COLOR` disable color.

Failed checks return a nonzero exit status. Follow the guidance for any `not_verified` checks even when the exit status is zero.

Doctor runs read-only checks. Statuses are `installed` (executable discovered), `verified` (the stated check passed), `failed` (action needed), and `not_verified` (safe verification unavailable). Chrome discovery does not launch a browser. Docker Agent's JSON doctor probe has a 15-second timeout and does not send a model request. Doctor does not write settings, log in, create sandboxes, or inspect/migrate the database. Missing first-run state is normal, and malformed application configuration can still be diagnosed.

Doctor reports manual next steps; Docker Agent and Docker Sandboxes own their configuration:

- Run `docker-agent setup` in a terminal to select and authenticate a model, then configure `default_model: provider/model` in `~/.config/cagent/config.yaml` for sandbox runs. `DOCKER_AGENT_DEFAULT_MODEL` alone is not forwarded into sandboxes. External setup may offer downloads; review its choices.
- Run `sbx login` for sandbox authentication.
- For first-time policy setup, run `sbx policy init balanced`, then `sbx policy ls`. Preserve existing policy choices. Doctor runs the read-only policy query first, allowing `sbx` to start sandboxd before checking authentication. It never logs in or initializes policy for you.

Rerun doctor after completing manual steps. Doctor checks authentication through `sbx diagnose --json` and looks for active global network policy through `sbx policy ls --json`. Each subprocess has a 15-second timeout. Unsupported or inconclusive checks remain `not_verified`, which does not mean setup is missing. Actual sandbox execution and access to individual endpoints are not tested. The report lists application config, database, browser profile, and Docker Agent config locations without printing credentials.

## Dependencies

- **Chrome or Chromium** runs browser workflows for `r1r scrape`, `r1r generate`, `r1r tailor`, and `r1r apply`.
- **Docker Agent** (`docker-agent`) provides the model for resume extraction in `r1r generate`, resume matching and cover letters in `r1r tailor`, and application filling in `r1r apply`.
- **Docker Sandboxes** (`sbx`) runs the application agent for `r1r apply`.

Version and help output, saved job queries, and agent skill setup run without these tools.

### Docker setup

1. Configure model authentication through `docker-agent setup`. Supported options include provider API keys, ChatGPT browser sign-in, and local models. See [Set Up a Model](https://docs.docker.com/ai/docker-agent/getting-started/set-up-a-model/).
2. Set your preferred model with `default_model` in `~/.config/cagent/config.yaml`, preserving any existing settings. r1resume-cli delegates model selection to Docker Agent using `model: auto`. An explicit default avoids sandbox placeholder credentials causing automatic selection of an unconfigured provider. For example, after ChatGPT sign-in:

   ```yaml
   default_model: chatgpt/gpt-6-luna
   ```

3. Run `docker-agent doctor` to verify authentication and the selected default model.
4. For `r1r apply`, run `sbx login` and initialize the sandbox network policy with `sbx policy init balanced` if no policy is configured.

Docker Agent supports `DOCKER_AGENT_DEFAULT_MODEL=provider/model` for non-sandbox runs. In v1.150.0, this environment override is not forwarded into the sandbox used by r1resume-cli; configure `default_model` in the file instead.

## Agent bridge

The browser bridge handles resume extraction, resume matching, and cover-letter generation through Docker Agent. Tailoring uses the resume and job description supplied by the app, and returns a validated resume or plain-text cover letter for review.

Matching and cover-letter generation require an R1Resume deployment with the corresponding `window.r1resumeAgent` hooks. Browser integration tests use local fixtures, so they do not depend on those app changes being deployed.

## Resume schema conversion

Resume extraction and matching use native strict structured output to avoid slow tool-mode validation and repair loops. Strict providers require every object property to be required and disallow arbitrary object keys, unlike R1Resume's optional fields and keyed custom sections.

The shared `resumeschema` adapter converts optional fields to required nullable fields and custom sections to arrays with explicit keys, then converts back and validates extraction and matching results without changing R1Resume's schema or saved resume format.
