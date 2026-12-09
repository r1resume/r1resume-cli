# Setup and troubleshooting

## Find and inspect jobs

Install Chrome or Chromium before running `r1r scrape`. If LinkedIn asks you to sign in or verify your account, complete that step in the browser window. You can list and inspect saved jobs offline with `r1r list jobs` and `r1r get job JOB_ID`.

## Generate and tailor resumes

Use Chrome or Chromium and configure a model through Docker Agent. In `r1r generate`, follow the browser through the export step so the CLI can save your default resume. Tailoring requires an R1Resume deployment that supports resume matching and cover-letter generation.

1. Configure model authentication through `docker-agent setup`. Supported options include provider API keys, ChatGPT browser sign-in, and local models. See [Set Up a Model](https://docs.docker.com/ai/docker-agent/getting-started/set-up-a-model/).
2. Set your preferred model with `default_model` in `~/.config/cagent/config.yaml`, preserving any existing settings. r1resume-cli delegates model selection to Docker Agent using `model: auto`. An explicit default avoids sandbox placeholder credentials causing automatic selection of an unconfigured provider. For example, after ChatGPT sign-in:

   ```yaml
   default_model: chatgpt/gpt-6-luna
   ```

3. Run `docker-agent doctor` to verify authentication and the selected default model.

Docker Agent supports `DOCKER_AGENT_DEFAULT_MODEL=provider/model` for non-sandbox runs. In v1.150.0, this environment override is not forwarded into the sandbox used by r1resume-cli; configure `default_model` in the file instead.

## Fill and review applications

In addition to the browser and Docker Agent, install Docker Sandboxes (`sbx`). Run `sbx login` to authenticate, then `sbx policy ls` to check your network policy. If you have no policy configured, run `sbx policy init balanced`. Use `r1r apply --id JOB_ID` in an interactive terminal so you can answer questions and review the application before submission.

During an application, the terminal shows progress, questions, and review choices. Docker Agent appends its sandbox diagnostics to `~/.r1r/logs/apply-JOB_ID.log` across attempts for the same job. If the agent process fails, the error includes the log path.

## Diagnose setup problems

Run `r1r doctor` for dependency checks and manual next steps. It checks the full workflow, so use the sections above to identify which checks matter for your command. Use `r1r doctor --verbose` for details and state locations.

| Status | Meaning |
| --- | --- |
| `installed` | Doctor found the executable. |
| `verified` | The reported check passed. |
| `failed` | Follow the suggested fix and rerun doctor. Failed checks return a nonzero exit status. |
| `not_verified` | Complete the suggested manual check. This status can appear even when doctor exits successfully. |

Doctor uses read-only probes. Chrome discovery checks for the executable. Docker Agent and sandbox checks inspect configuration, authentication and policy. To verify a model request or access to a particular site, run the corresponding workflow.

## Local files

The CLI stores settings in `~/.r1r/config.yaml`, saved job data in `~/.r1r/database.db`, and the browser profile in `~/.r1r/browser/`. Resume files also live under `~/.r1r/`. Use `r1r get resume` for default resume paths and `r1r get job JOB_ID` for job-specific PDF paths.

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
