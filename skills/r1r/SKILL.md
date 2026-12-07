---
name: r1r
description: Use the r1r CLI to find saved jobs, inspect resumes and cover letters, tailor materials on request, and open application review when asked to apply.
---

# Manage job applications with r1r

Use `r1r --help` to discover commands and `r1r doctor` to diagnose setup problems.

1. Find saved jobs with `r1r list jobs --take 20`. The default status is `active`. Use `--skip` to page through results or `--status applied`, `--status deleted`, or `--status all` when relevant. Use the job ID printed by the CLI. Ask the user to choose if multiple jobs match.
2. Inspect a saved job with `r1r get job JOB_ID`. It shows the job details and, when available, paths to its tailored resume and cover letter PDFs. Use `r1r get resume` to find the default resume files. Read and summarize the relevant material when asked.
3. When the user asks to tailor materials, run `r1r tailor JOB_ID` and then inspect the results with `r1r get job JOB_ID`. Tailoring updates existing job-specific materials.
4. When the user asks to apply, run `r1r apply --id JOB_ID` in a session that supports interactive input. The CLI fills the form and presents questions or screenshots for review. Ask the user for any missing answers, surface the review materials, and leave the submission decision to the user at the CLI prompt.
