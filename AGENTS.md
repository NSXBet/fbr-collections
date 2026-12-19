# AGENTS.md

This repository is **public**. Everything pushed is published for good: file
contents, commit metadata and messages, PR text, CI logs. Forks, the Go
module proxy and search caches keep copies, so a later rewrite does not take
it back. Write every change as if a stranger reads it.

## Before every push

Run `mise run public-check` (CI runs the same `scripts/public-check.sh` on
every push and PR). It fails on binaries, registry URLs in `bun.lock`,
e-mail addresses, local machine paths, and commits whose author, committer or
`Co-authored-by` is not a GitHub noreply address.

## Publishable by construction

- **Identity.** Commit with your GitHub noreply address
  (`git config user.email <id>+<login>@users.noreply.github.com`). On GitHub,
  turn on "Keep my email addresses private" so squash merges add the noreply
  address to `Co-authored-by` too.
- **Text only.** Track source, docs and small text fixtures. Build outputs
  (`apps/cli/marisa`, `apps/bench/compare`, `*.test`, `dist/`) stay ignored;
  generate large test data in the test.
- **Lockfile.** Install JS dependencies against the public npm registry:
  `NPM_CONFIG_REGISTRY=https://registry.npmjs.org/ BUN_CONFIG_REGISTRY=https://registry.npmjs.org/ bun install`.
  A `bun.lock` written through any other registry carries its URLs.
- **Public names.** Docs, comments, commit messages and PR text name only
  public things: this repo, public projects, papers. Describe a private
  consumer by its use ("a vulnerability index keyed by package name"), and
  keep hostnames, private repository names, tickets and people out.
- **Clean-room code.** Implement from papers and published designs. Credit
  the design in `NOTICE`; bring in no code, test data or dumps from another
  implementation.
- **Agent tooling.** git notes stay out of the published history. `git-ai`
  pushes `refs/notes/ai` after every push whatever its config says, so the
  `purge-notes` workflow deletes `refs/notes/*` a minute after each push to
  `main` and every 30 minutes. Keep prompts out of those notes in the
  meantime: `git-ai config --add exclude_prompts_in_repositories "https://github.com/NSXBet/fbr-collections*"`.

## Workflow

- PR titles follow Conventional Commits (`feat(marisa): …`); a squash merge
  makes the title the commit, and release-please builds the changelog and the
  `pkg/<name>/vX.Y.Z` tags from it.
- `mise run ci` runs lint, test and build for every module through turbo.
