# Release r1r v0.1.0 on Apple silicon

Ship a signed and notarized `darwin/arm64` binary on GitHub Releases. Users install it with `brew install --cask r1resume/tap/r1r`, then run `r1r doctor`. The Homebrew cask and manual download use the same release archive.

## Starting a milestone

Read this file, `AGENTS.md`, the README, and the previous milestone’s handoff. Implement the first unchecked milestone. Check it off only after its acceptance checks pass. Replace its handoff placeholder with the tested revision, changed paths, commands and results, and any release, workflow, or tap references the next agent needs. If a check is blocked, leave the milestone open and record the exact blocker and next action. Keep credentials and user data out of handoffs.

The module is `github.com/r1resume/r1resume-cli` and the executable entry point is `./cmd/r1r`. At planning time this checkout has no Git remote, release tags, or release workflow. Confirm repository ownership and publishing access before external release work. Treat publication, credential setup, and interactive sign-in as maintainer actions unless explicitly authorized.

## 1. Prepare the CLI and first-run instructions

- [x] Complete

Start with `cmd/r1r/cmd/root.go`, its existing tests, `README.md`, and `Makefile`.

1. Add Cobra version output. Define how a release build receives the exact Git tag and what a local development build reports. Test observable output from the CLI.
2. Document the planned Homebrew install and upgrade commands, direct archive installation, and the existing source install. Identify unreleased instructions until launch. Explain when users need Chrome or Chromium, Docker Agent, and Docker Sandboxes. Keep agent skill installation opt-in.
3. Run `make format`, `make lint`, and `make test`. Build a binary with a sample release version and confirm `--version` prints it and `--help` works from a fresh user environment.

**Handoff** — Tested the Milestone 1 working-tree changes on base revision `1788006e06286fe958aa61bdb290dcd424a06e8a` with Go 1.27.1 on macOS arm64. Changed `cmd/r1r/cmd/root.go`, `cmd/r1r/cmd/root_test.go`, `README.md`, and `PLAN.md`.

- `make format`, `make lint` (0 issues), and `make test` passed. `TestVersionCLI` exercises the default `r1r version dev` output.
- Built the sample release binary with the command below. `file` identified a Mach-O arm64 executable. With a fresh temporary home and a system-only `PATH`, `r1r --version` printed `r1r version v0.1.0-rc.1` and `r1r --help` exited successfully. Both commands left the home empty.

```sh
r1r_smoke_dir=$(mktemp -d)
GOOS=darwin GOARCH=arm64 go build -ldflags '-X github.com/r1resume/r1resume-cli/cmd/r1r/cmd.version=v0.1.0-rc.1' -o "$r1r_smoke_dir/r1r" ./cmd/r1r
```

In Milestone 2, pass the full Git tag, including its `v` prefix and any prerelease suffix, to the same `-X` linker symbol. The checkout has no Git remote or tags. The planned GitHub release repository is `r1resume/r1resume-cli` and the planned tap is `r1resume/homebrew-tap`. Confirm ownership and publishing access before external release work.

## 2. Produce a signed release candidate

- [x] Complete

Use the version mechanism verified in milestone 1. Confirm the release repository, Apple Developer ID Application certificate, notarization credentials, and CI access with the maintainer.

1. Add a GoReleaser configuration and a tag-triggered GitHub Actions workflow. Build `./cmd/r1r` as `r1r` for macOS arm64 using the Go version in `go.mod`. Run lint and tests before release. Validate the configuration and run a local snapshot build.
2. Sign the executable and submit it for notarization. Package the signed executable with `LICENSE`, checksum the final archive, and link to the corresponding tagged source. Configure candidate tags as GitHub prereleases and stable tags as releases.
3. With publishing authorization, exercise the workflow on a candidate such as `v0.1.0-rc.1`. Download the published archive, verify its SHA-256 digest, extract it, verify the Developer ID signature and notarization result, and check its architecture and embedded version.

**Handoff** — Tested the Milestone 2 working tree on base revision `d56f2faa92e4673222c075ed301746ff2ad61b6d` with Go 1.27.1, GoReleaser 2.20.5, and macOS 26.7.3 arm64. Changed `.goreleaser.yaml`, `.github/workflows/release.yml`, `.github/scripts/sign-macos.sh`, `.gitignore`, and `PLAN.md`.

- `make format`, `make lint` (0 issues), `make test`, `actionlint .github/workflows/release.yml`, `bash -n .github/scripts/sign-macos.sh`, and `goreleaser check` passed.
- `goreleaser release --snapshot --clean` built a Mach-O arm64 executable. `shasum -a 256 -c checksums.txt` verified the archive. Its root contained `r1r` and `LICENSE`. Extracted `r1r` reported `r1r version dev` and displayed help in an empty temporary home.
- In a temporary clone, `goreleaser release --clean --skip=publish` with simulated Apple commands verified that `v0.1.0-rc.1` is classified as a prerelease and `v0.1.0` as a stable release. Both archives passed SHA-256 verification and embedded their exact tags. Local tests covered missing credentials, a rejected submission, and a pending submission that stopped before archive creation.
- Repeated format, lint, tests, configuration and workflow validation, the signing stub checks, and the snapshot build and checksum verification on `feat/setup-release` at base revision `3b48f0af7ab331aa5588ea59576338ad4546eca4` with the release changes applied. All passed.

Confirmed access to the private repository `r1resume/r1resume-cli` as `r1resume` and verified that GitHub Actions is enabled. After the maintainer updated the token's `workflow` scope, pushed the release workflow on `feat/setup-release` at revision `9bdcf52e1d898c7276e80879f5f9273ed666a96b`. After the maintainer accepted Apple's updated agreement, verified Notary API access and set all five repository secrets below. A local test used the real Developer ID Application certificate to sign and verify the arm64 binary and a simulated response to exercise the notarization gate. The temporary keychain entered the search list for certificate-chain resolution, and cleanup restored the original list. [GoReleaser Actions](https://goreleaser.com/customization/ci/actions/) · [Apple notarization](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)

The first two attempts passed lint, tests, and signature verification. Apple submissions `e548fe5d-1853-48b0-aa6f-211b4becc035` and `535e9bbb-7291-43c4-a799-bb513e31056d` exceeded the 20-minute wait and publication stopped. [First CI run](https://github.com/r1resume/r1resume-cli/actions/runs/47659333120) · [Second CI attempt](https://github.com/r1resume/r1resume-cli/actions/runs/47659333120/job/146124449345)

The third attempt succeeded on December 6, 2026. Candidate tag `v0.1.0-rc.1` points to `cfa5bc8994d46218d4b8a03d59525b8706d07966`. CI passed lint and tests, verified the Developer ID Application signature, and published after Apple returned `Accepted` for submission `adc759c0-a10b-484d-843a-29808c832d69`. The release is marked as a prerelease and notes link to the tagged source. [Successful CI attempt](https://github.com/r1resume/r1resume-cli/actions/runs/47659333120/job/146224997628) · [Candidate release](https://github.com/r1resume/r1resume-cli/releases/tag/v0.1.0-rc.1) · [Tagged source](https://github.com/r1resume/r1resume-cli/tree/v0.1.0-rc.1)

- Downloaded both assets using the `r1resume` credential. `shasum -a 256 -c checksums.txt` passed. The archive's SHA-256 digest is `dba1211c25d5a61e1233e656f28538737898e966b2b92b1a334645895328ce36` and matches GitHub's asset digest. [Release archive](https://github.com/r1resume/r1resume-cli/releases/download/v0.1.0-rc.1/r1r_0.1.0-rc.1_darwin_arm64.tar.gz) · [Checksums](https://github.com/r1resume/r1resume-cli/releases/download/v0.1.0-rc.1/checksums.txt)
- The archive contains regular files `r1r` and `LICENSE` at its root. The extracted license matched the source file. `file` and `lipo -archs` confirmed Mach-O arm64.
- Strict `codesign` checks passed for the Developer ID Application signature and online notarization. The published signature identifies Huan Cao, Team ID `J2XUZLJLU7`. In an empty temporary home with a system-only `PATH`, the extracted binary reported `r1r version v0.1.0-rc.1` and displayed help.

| Actions secret | Value |
| --- | --- |
| `MACOS_SIGN_P12` | Base64-encoded Developer ID Application `.p12` with its private key |
| `MACOS_SIGN_PASSWORD` | Password for the `.p12` |
| `MACOS_NOTARY_KEY` | Base64-encoded App Store Connect team API key `.p8` |
| `MACOS_NOTARY_KEY_ID` | App Store Connect team API key ID |
| `MACOS_NOTARY_ISSUER_ID` | App Store Connect issuer ID |

To repeat candidate verification, use a fresh directory on an Apple silicon Mac with internet access and GitHub credentials for the private repository.

```sh
gh release view v0.1.0-rc.1 --repo r1resume/r1resume-cli --json isPrerelease,url
gh release download v0.1.0-rc.1 --repo r1resume/r1resume-cli \
  --pattern r1r_0.1.0-rc.1_darwin_arm64.tar.gz --pattern checksums.txt
shasum -a 256 -c checksums.txt
tar -tzf r1r_0.1.0-rc.1_darwin_arm64.tar.gz
tar -xzf r1r_0.1.0-rc.1_darwin_arm64.tar.gz
codesign --verify --strict --verbose \
  -R='anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and notarized' ./r1r
codesign --display --verbose=4 ./r1r
file ./r1r
./r1r --version
```

## 3. Validate Homebrew and the application workflow

- [x] Complete

Use the published archive and checksum from milestone 2. Arrange access to a clean Apple silicon Mac, a disposable test user, and the intended tap repository.

1. Prepare the `r1r` cask in `r1resume/homebrew-tap`. Test the candidate from a tap branch or local checkout so the public default branch can point directly at the stable release at launch. Install using Homebrew and exercise the README’s direct download instructions separately.
2. Verify `r1r --version` and `r1r --help` with no Go toolchain required. Run `r1r doctor` before provisioning dependencies and confirm it identifies missing setup. Follow its guidance, rerun it, and record any checks it could only partially verify.
3. With a test account, exercise browser discovery, save a job, and run the sandbox-backed workflow through application review. Stop before submitting an application.

**Handoff** — Candidate install checks passed on macOS 26.7.3 (25G342) arm64 with Homebrew 7.0.19-65-gba41f89. Tested CLI base revision `7408e4fedb491c0d5474dc2689550d7913d65227`. Changed `packaging/homebrew/Casks/r1r.rb` and `PLAN.md`. The intended tap returned 404 for the `r1resume` GitHub account, so the cask was staged in this checkout and tested from a local `r1resume/tap` checkout at revision `164d7256dcf13925d6df88b4eb2fe0c3fcec0c2c`. [Candidate release](https://github.com/r1resume/r1resume-cli/releases/tag/v0.1.0-rc.1) · [Homebrew Cask Cookbook](https://docs.brew.sh/Cask-Cookbook)

- Downloaded both published candidate assets with authenticated `gh release download`. The archive passed `shasum -a 256 -c checksums.txt`. Its binary was Mach-O arm64 and passed strict Developer ID signature and online notarization verification.
- In an isolated Homebrew prefix with a fresh home directory, tapped the local checkout and ran `brew trust --cask r1resume/tap/r1r`, `brew install --cask r1resume/tap/r1r`, and `brew style r1resume/tap/r1r`. Homebrew installed the verified archive from its cache, which was seeded using the authenticated download because the release repository is private. The linked binary matched the extracted binary byte for byte and passed the same signature and notarization check. Cask style passed with zero offenses.
- In a separate fresh home, extracted the same archive and followed the README's `install -m 755` and `PATH` instructions. Both installations printed `r1r version v0.1.0-rc.1` and displayed help with Go off `PATH`.
- Also installed the candidate from the local tap in the maintainer's current account using the default Homebrew prefix at `/opt/homebrew`. `brew list --cask --versions r1r` reported `0.1.0-rc.1`, and the linked arm64 binary matched the published archive and passed signature and notarization verification. After removing the Go-installed copy at the maintainer's request, `command -v r1r` returned `/opt/homebrew/bin/r1r`. In that account, `r1r doctor` exited 0, discovered Chrome and Docker Sandboxes, and verified the application configuration, default model, Docker Agent, and sandbox authentication. The network policy check remained unverified.
- First-run `r1r doctor --verbose` exited 1 for the missing model configuration, Docker Agent, and Docker Sandboxes. It discovered the Mac's existing Chrome install and created no r1r state. A second run with Docker Agent 1.150.0 and Docker Sandboxes 0.47.0 on `PATH` in a fresh home detected `sbx`, reported that Docker Agent needed setup, and left sandbox authentication and network policy unverified.
- In a separate scratch home, the installed candidate's `r1r apply --id candidate-smoke` initialized a Chrome profile, reached the expected missing-resume error, and cleaned up its workspace. `make format`, `make lint` (0 issues), `make test`, and `go test -tags=integration -count=1 -timeout=90s ./internal/browser ./internal/apply` passed.

The maintainer confirmed completing the signed-in job save and sandbox-backed workflow through application review. At the maintainer's request, `brew uninstall --cask r1resume/tap/r1r` removed the candidate from both Homebrew prefixes, and `go install ./cmd/r1r` restored the local build. Both Homebrew setups were untapped and their candidate caches and local staging checkout were removed.

## Later platform work

After v0.1.0, validate Ubuntu 24.04 with Chrome and Docker Sandboxes before advertising Linux support. Windows needs a platform-specific implementation of the Unix browser ownership operations in `internal/browser/ownership.go` and its own end-to-end validation. [Docker Sandboxes requirements](https://docs.docker.com/ai/sandboxes/install/)
