# r1r — AI job application CLI

r1r scrapes LinkedIn for jobs matching your search. Choose a listing and let your own AI tailor your resume, draft a cover letter, and fill out the application. You review it and decide whether to submit.

Watch a sample application from search to submission.

https://github.com/user-attachments/assets/c5276208-bef1-4656-acd9-b0b600b3a5c2

## Install

On an Apple silicon Mac with Homebrew, run this command.

```sh
brew install --cask r1resume/tap/r1r
```

For Linux and Windows, choose an archive and add `r1r` to your PATH. [Installation guide](docs/install.md#direct-download) · [Downloads](https://github.com/r1resume/r1resume-cli/releases)

## How it works

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TD
    scrape["`**scrape**
LinkedIn`"]
    generate["`**generate**
R1Resume + Docker Agent`"]
    tailor["`**tailor**
R1Resume + Docker Agent`"]
    apply["`**apply**
Company website + Docker Agent`"]
    scrape -->|Saved job| tailor
    generate -->|Default resume| tailor
    tailor -->|Tailored PDFs| apply
```


## Set up dependencies

After installation, run the dependency checks and follow the reported setup steps.

```sh
r1r doctor
```

| Prerequisite | What you use it for |
| --- | --- |
| Chrome | Search LinkedIn and export your default resume. |
| Docker Agent | Generate your default resume, tailor it to a role, and fill out applications. |
| Docker Sandboxes | Run the agent securely on your computer. |

For model configuration and sandbox setup, see the [setup guide](docs/setup.md).

## Use r1r with your agent

Install the r1r skill so your coding agent knows how to find jobs, tailor your resume, and prepare applications for your review.

```sh
r1r skill setup
```

Try asking “Find software engineering jobs on LinkedIn and show me the best matches for my resume.” Once you pick a role, ask your agent to prepare the application.

## Use r1r yourself

### One-time setup

Run this once and complete the export step in the browser to generate your default resume. The CLI uses the saved resume as the starting point for each job.

```sh
r1r generate
```

### Find a job and apply

1. **Find a job.** Follow any LinkedIn sign-in or verification prompts. Choose a saved listing and use its `ID:` value for `JOB_ID` below.

   ```sh
   r1r scrape --keywords "software engineer"
   ```

2. **Tailor your resume and cover letter.** Generate both PDFs for the selected job.

   ```sh
   r1r tailor JOB_ID
   ```

3. **Fill and review the application.** Use an interactive terminal to review the filled form and choose whether to request changes, cancel, or submit.

   ```sh
   r1r apply --id JOB_ID
   ```

The CLI stores saved listings, settings, resume files, and the browser profile under `~/.r1r/`. [Local files](docs/setup.md#local-files)
