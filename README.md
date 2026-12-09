# r1r — Find jobs and tailor your resume from the terminal

Save LinkedIn listings, generate a resume and cover letter for a role, and review the filled application. You decide when to submit.

[![Terminal review prompt with options to cancel, request changes, or submit](docs/media/r1r-review.png)](docs/media/r1r-terminal.mp4)

[Watch a sample application from search to submission using fictional data.](docs/media/r1r-terminal.mp4)

## Install

On an Apple silicon Mac with Homebrew, run this command.

```sh
brew install --cask r1resume/tap/r1r
```

For Linux and Windows, choose an archive and add `r1r` to your PATH. [Installation guide](docs/install.md#direct-download) · [Downloads](https://github.com/r1resume/r1resume-cli/releases)

## Find your first job

Install Chrome or Chromium, then run the commands below to save and list up to three matching jobs. If LinkedIn asks you to sign in or verify your account, complete that step in the browser window. You can do this with just the CLI and browser.

```sh
r1r scrape --keywords "software engineer" --limit 3 --headed
r1r list jobs --take 3
```

Each saved job has an ID. Here’s an example listing with fictional data.

```text
Analytics Engineer — Alder Metric
Remote · Not tailored
ID: 3li0pca
```

Replace `3li0pca` with an ID from your results to open the saved job description.

```sh
r1r get job 3li0pca
```

## Tailor your resume and review an application

| Workflow | What you get | What you need |
| --- | --- | --- |
| Find jobs | Saved listings you can read offline | Chrome or Chromium. [Search setup](docs/setup.md#find-and-inspect-jobs) |
| Tailor for a role | A resume PDF and a cover letter PDF | A default resume, Docker Agent with a configured model, and a compatible R1Resume deployment. [Resume setup](docs/setup.md#generate-and-tailor-resumes) |
| Fill an application | A filled form you can review | Docker Agent, Docker Sandboxes, and an interactive terminal. [Application setup](docs/setup.md#fill-and-review-applications) |

1. Run `r1r generate` and continue to the browser’s export step to save your default resume.
2. Run `r1r tailor JOB_ID`, then use `r1r get job JOB_ID` to find the two PDFs.
3. Run `r1r apply --id JOB_ID`. Review the filled form at the prompt, where you can cancel, request changes, or choose to submit.

The CLI stores saved listings, settings, resume files, and the browser profile under `~/.r1r/`. Tailoring uses R1Resume and the model configured in Docker Agent. Applying uses Docker Agent in a Docker Sandbox to interact with the application site. [Local files](docs/setup.md#local-files)

## Troubleshooting

Run `r1r --help` to explore commands or `r1r doctor` to check dependencies for the whole workflow. [Troubleshooting guide](docs/setup.md#diagnose-setup-problems)

## Use with an agent

If your coding agent loads skills from `~/.agents/skills`, install the bundled guide.

```sh
r1r skill setup
```

After saving jobs, try asking your agent “Summarize the requirements for my saved software engineer roles.” [Agent skill setup](docs/setup.md#agent-skill)
