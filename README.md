# r1r - An AI-powered CLI for your job search

Find LinkedIn jobs, tailor your resume and cover letter to each role, and review the filled application. You decide when to submit.

[Watch the terminal demo](docs/media/r1r-terminal.mp4)

## Install

On an Apple silicon Mac with Homebrew, run:

```sh
brew install --cask r1resume/tap/r1r
```

**Linux and Windows:** [Download a release](https://github.com/r1resume/r1resume-cli/releases). For archive selection, PATH setup, upgrades, or building from source, see the [installation guide](docs/install.md).

## Find your first job

Install Chrome or Chromium, then run a search. If LinkedIn asks you to sign in, complete that step in the browser window. This search saves up to three matching listings locally.

```sh
r1r scrape --keywords "software engineer" --limit 3 --headed
r1r list jobs --take 3
```

Copy an ID from the list and replace `JOB_ID` below to read the saved job description.

```sh
r1r get job JOB_ID
```

## Tailor your resume and review an application

1. [Set up Docker Agent](docs/setup.md#generate-and-tailor-resumes), then run `r1r generate`. Build your default resume in the browser and continue to the export step.
2. Run `r1r tailor JOB_ID` to create a resume and cover letter for the saved job. Run `r1r get job JOB_ID` again and open the PDFs at the paths it prints.
3. When you’re ready to apply, [set up Docker Sandboxes](docs/setup.md#fill-and-review-applications) and run `r1r apply --id JOB_ID`. Review the filled application and choose whether to submit at the prompt.

## Use with an agent

If your coding agent loads skills from `~/.agents/skills`, install the bundled guide:

```sh
r1r skill setup
```

After saving jobs, try asking your agent: “Summarize the requirements for my saved software engineer roles.” For other skill directories and update instructions, see [agent skill setup](docs/setup.md#agent-skill).

Run `r1r --help` to explore commands or `r1r doctor` to [diagnose setup problems](docs/setup.md#diagnose-setup-problems).
