<div align="center">

<img src="assets/branding/icon.png" width="128" height="128" alt="Viff" />

# Viff

**A lightweight, native Git and Subversion desktop client, with a project browser and in-app editing of working-tree text files, an English/Chinese interface, and optional AI-written commit messages.**

Go + Viva. No Electron. No WebView. No bundled browser.

[English](README.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/1lck/viff/actions/workflows/ci.yml/badge.svg)](https://github.com/1lck/viff/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27.3%2B-00ADD8.svg)](https://go.dev/dl/)

[Features](#a-full-git-workflow) · [Community](#join-the-community) · [Contribute](CONTRIBUTING.md) · [Releases](https://github.com/1lck/viff/releases)

</div>

![Viff in dark mode: checked changes, a side-by-side diff, and commit history](docs/screenshots/diff-dark.png)

## Keep the tool lightweight. Keep the workflow complete.

Git stays the core. Around it, Viff adds a project browser with Quick Open and
in-app editing of working-tree text files, picture diffs, an English/Chinese
interface, and optional model-written commit messages. It is written in Go with
[Viva](https://github.com/vivaui/viva), renders without a browser engine, and
runs your installed Git executable.

- **A small distribution:** one application executable, plus license files. No separate browser runtime or local server to install.
- **A native desktop foundation:** Viva handles rendering and platform integration; Viff does not ship an Electron or WebView application.
- **Git stays Git:** use your repositories, remotes, hooks, and configured credentials. Inspect executed commands and output in the Console.
- **Work is loaded as needed:** paginated history and on-demand diffs keep large repositories from becoming a single eager load.

For a concrete size reference, the stripped executables inside the v0.2.0
packages on November 5, 2026 were **12.13 MiB on macOS arm64** and **13.67 MiB
on Windows amd64** (`-trimpath -ldflags="-s -w"`, executable only). Archive
size, installed Git, and runtime memory are separate measurements.

Lightweight is a design goal, not an unmeasured performance claim. Memory usage
and startup time vary with the repository, platform, and renderer; no comparative
RAM or startup benchmark is claimed.

## Join the community

Welcome to join the Viff community — share your experience, ask questions, and
follow the latest updates.

<p align="center">
  <img src="docs/assets/community/wechat-group.png" width="240" alt="Viff WeChat group QR code">
</p>

<p align="center"><sub>Scan with WeChat to join the group. The group QR code expires
periodically; if it no longer works, open an issue and we will refresh it.</sub></p>

## A full Git workflow

| Work                  | What Viff provides                                                                                                                                            |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Review changes        | Side-by-side diffs with resizable panes and collapsible unchanged stretches, unified diffs, `Compare with Clipboard` and `Compare Two Files`, syntax, word, and moved-block highlighting, content-hash `Reviewed` file progress (auto-cleared when an external tool edits the file on disk) and a Diff Review Notes basket (`Copy Review Prompt` for external AI agents), search, synchronized scrolling, tabs, 4-mode picture diffs (`Side by Side`, `Swipe`, `Onion Skin`, `Pixel Diff`) for PNG/JPEG/GIF/WebP/SVG (with `Visual` / `XML Source` toggle for SVG), change marks on the right edge |
| Build a commit        | Check files, folders (hierarchical directory tree with compacted single-child paths), or groups to commit exactly those files from the working tree, or stage files, hunks, or lines and commit the index; stash selected paths or shelve files to a local patch-backed Shelf (with per-file preview and selective unshelve); roll back, amend, sign off, and commit/push; fold the editor, run an optional AI pre-commit diff Spot Check, or write the commit message and branch PR description with a model |
| Organize work         | Multiple repositories with per-repository commit drafts, `↑Ahead / ↓Behind` badges, and batch `Fetch All` / `Update All` / `Push All…` across workspace repositories; separate repository windows from the project menu, a Project panel that groups the workspace and switches the active repository, directory grouping, named ChangeLists, and discovery of repositories below a parent folder |
| Read history          | Commit graph with stashes drawn off their base commit (apply or drop them from the context menu), message or Pickaxe diff search (`-S` / `-G`), branch/author/path filters, single- and multi-commit changed-file lists with directory tree grouping, selected line-range history (`git log -L`), blame, reflog, and revision tree browsing |
| Browse and edit files | Project tool window with folders, status colours, Quick Open, read-only viewing with an optional code map, PNG/JPEG/GIF/WebP/SVG previews, Markdown rendering, CSV/TSV tables, blame, file history, and editing of working-tree UTF-8 text files (up to 1 MiB, saved text included) |
| Manage branches       | Checkout, merge, rebase, interactive & `Autosquash` rebase (with one-click `fixup!` / `squash!` target commits), interactive `git bisect` wizard, cherry-pick, revert, reset, and stash-assisted checkout |
| Undo mistakes         | Command-Z reverses the last local commit, merge, rebase, checkout, or branch change from this session                                                         |
| Resolve conflicts     | Ours / Result / Theirs views (plus collapsible common-ancestor `Base` pane and word-level diffs against `Base`) with an editable Result pane, per-block `Ours` / `Theirs` / `Both` / `Base` and one-click `Auto-Resolve` for non-overlapping blocks applied to that buffer, stale-checked Save, explicit mark-as-resolved, and a copyable context for an external AI tool |
| Work across checkouts | Parallel Worktree Cockpit showing live `Clean` / `dirty` / `conflicted` and `↑Ahead / ↓Behind` pills across linked worktrees, with one-click `Compare…`, `Merge into Current…`, and `New Window`; create worktrees from new or existing branches; manage submodules with dirty-work protection |
| Track large files     | Detect Git LFS rules and missing git-lfs; count and list managed files on demand from the LFS marker or Git tool window menu                               |
| Exchange changes      | Fetch, pull, push, force-with-lease, remotes, patches, in-app SSH/HTTPS authentication prompts, and signing/credential settings                             |
| Work on the web       | Open commits, branches, comparisons, and the pull request form on GitHub, GitLab, Bitbucket, or Gitea                                                        |
| Run commands          | Integrated terminal in the current repository (including `ssh -t` remote shells for `ssh://` repositories): multiple tabs with one shell each, scrollback, selection copy, paste, clear, restart, and resize |
| Open WSL repositories | On Windows, open a repository inside a WSL distribution: Git, the integrated terminal, and ripgrep run in the distribution while files are read through `\\wsl.localhost` |
| Work with SSH repositories | Open a working tree on a Linux/macOS server as `ssh://host/path` (read-only by default, with Unix `ControlMaster` connection multiplexing, one-click `SSH Terminal`, and optional session-scoped Git write unlock for staging, committing, stashing, branches, fetch/pull, and push) |
| Drive from the keyboard | Global Command Palette (`⇧⌘P` / `Ctrl+Shift+P`, with `>` commands, `@` branches, and `/` repositories & worktrees prefixes) plus `Default (IntelliJ)` and `VS Code` keymap presets with conflict-checked per-action shortcut recording in Settings → Keymap |
| Work in your language | English and Simplified Chinese interface, English by default, switchable in Settings                                                                          |

In Log → Branch, type to search local branches, remote branches, and tags.
Use ↑/↓ and Enter to apply a filter, or Esc to cancel.

Choose **Copy Branch Name** from a branch's context menu in the log tree or its
submenu in the branch popup. The copied name includes the remote prefix for
branches such as `origin/feature/search`.

In commit details, drag or double-click text in the commit message pane (`⌘A`
selects all, `⌘C` copies the selection), click the copy button in the top-right
corner, or right-click and choose **Copy** / **Copy Commit Message**. **Copy
Commit Message** is also available from the log commit context menu, blame
annotations, and the commit message editor's context menu.

**The interface is English by default; switch it to Simplified Chinese in
Settings → General → Language.**

**ChangeLists group files; they do not create separate Git indexes.** Checking
files makes them the commit scope: **Commit** and **Commit and Push…** record
exactly the checked files from the working tree — modifications, new or
untracked files, and deletions — without staging them first. Unchecked staged
files stay staged and out of that commit. With nothing checked the old default
is unchanged: the commit includes **all staged files**, even when a list filter
is active, and filtered bulk staging only stages visible files. Checking never
stages; **Stage Selected** remains for fine-grained staging. When a checked file
has both staged and unstaged changes the panel says that the working-tree
version will be committed and asks first; a merge or cherry-pick in progress
can only commit the whole index, so it asks you to uncheck the files or finish
the operation.

**AI features are optional and off by default.** When enabled, commit message
generation, branch `Generate PR Description…`, and advisory pre-commit `Spot
Check Changes` send bounded diffs (up to 8 non-lock text files, 4,000 characters
each) only to the endpoint you configure, honoring the before-send confirmation
switch; see the [privacy guide](docs/privacy.md) and
[ADR 0073](docs/decisions/0073-ai-pr-description-and-spot-check.md).

**The conflict viewer edits the merged result in place.** The middle Result pane
takes typing and per-block Ours/Theirs/Both choices; `Save Merge Result` (⌘S)
re-reads the file and refuses an external change, and `Mark as Resolved` stays an
explicit step. Binary, oversized, submodule, symlink, unreliable-marker and
Subversion/remote conflicts stay read-only.

**Copy for AI puts the conflict context on your clipboard.** It is for whatever
external tool you choose; Viff calls no model and sends nothing.

**Content search builds no index.** Find in Files reads the working tree on every
query, so a broad search in a large repository can take seconds; results stop at
300 and ask you to narrow the query.

**File previews stay native and read-only.** Markdown and CSV/TSV offer a Source
switch; commits compare their original text. PNG/JPEG/GIF/WebP/SVG support
interactive `Side by Side`, `Swipe`, `Onion Skin`, and `Pixel Diff` image
comparisons, and SVG files up to 512 KiB also offer a `Visual` / `XML Source`
switch in both single-file views and diffs. Office and PDF rendering are not
supported (open them in an external app), and previews execute no HTML, scripts,
formulas, or remote content. Markdown rendering stops at 256 KiB; tables show at
most 1,000 rows, 64 columns, and 16,000 cells. Records over 1 MiB or 256 fields
are not rendered; Source remains available. Image decoding stops at 16,777,216
pixels. File reading remains capped at 8 MiB. See
[ADR 0061](docs/decisions/0061-file-preview.md) and
[ADR 0072](docs/decisions/0072-image-diff-modes-and-svg-webp.md).

**ripgrep is optional and not bundled.** The default `auto` setting uses it when
it is installed and falls back to Git grep otherwise.

<details>
<summary>Light theme</summary>

![Viff in light mode with a diff and selected commit](docs/screenshots/diff-light.png)

</details>

Screenshots come from real Viva headless tests using disposable demo repositories.

## Supported version control systems

Viff serves both Git and Subversion repositories from the same window. Entry
points that a backend cannot support are hidden rather than shown and failing;
the reasoning is recorded in [0025](docs/decisions/0025-svn-support.md).

Subversion uses the locally installed `svn` executable. With **Path to svn**
left blank under **Settings → General → Subversion executable**, Viff checks
`PATH`, then the standard Homebrew prefixes on macOS. You can set a custom
path before opening a Subversion working copy.

| Capability                                                       | Git                       | Subversion                                 |
| ---------------------------------------------------------------- | ------------------------- | ------------------------------------------ |
| Checkout/open, status, diff, blame, file contents                 | Yes                       | Yes                                        |
| History                                                          | Yes (commit graph)        | Yes (linear, backed by a local cache)      |
| update / commit / revert / add / delete                           | Yes                       | Yes (partial commits via a target set)     |
| Branch switching, creation, deletion                              | Yes                       | Yes (directories plus `switch`)            |
| Conflict display and in-app result editing                        | Yes                       | Display only                               |
| Property editing (`svn:ignore`, `svn:eol-style`)                  | Not applicable            | `svn:ignore` (context menu); other properties not yet |
| lock / unlock                                                     | Not applicable            | Not implemented yet                        |
| rebase, cherry-pick, reset, interactive rebase, bisect            | Yes                       | Not applicable                             |
| stash                                                             | Yes                       | Not applicable                             |
| worktree, reflog, submodule                                       | Yes                       | Not applicable                             |
| Staging area (partial staging)                                    | Yes                       | Not applicable                             |

**Subversion differs in three ways that matter day to day:**

- **History needs the repository.** The working copy holds no history, so Viff
  queries the repository and keeps a bounded local cache. When the repository
  cannot be reached and a cached snapshot exists, Viff shows it with an
  explicit **Offline cache (stale)** badge in the log toolbar rather than
  passing it off as live data; when no cache exists, the failure is reported.
- **No staging area.** Instead of staging, a commit takes an explicit set of
  target files, which you choose in the commit area.
- **Commits are remote and atomic.** Nothing is committed locally, and an
  interrupted commit must be re-checked rather than retried; a finished commit
  cannot be undone locally.

## If macOS says it cannot open `Viff.app`

If macOS says that Apple cannot verify whether `Viff.app` contains malware, the
manually downloaded package may not yet be notarized by Apple. First confirm that
the app came from the trusted [GitHub Releases](https://github.com/1lck/viff/releases),
then use one of these methods:

<p align="center">
  <img src="./docs/assets/screenshots/macos-app-verification-warning.png" width="492" alt="macOS warning that Viff.app cannot be opened">
</p>

1. In **Applications**, Control-click `Viff.app`, choose **Open**, and choose **Open** again in the confirmation dialog.
2. If macOS still blocks it, open **System Settings > Privacy & Security**, click **Open Anyway** next to the security warning, and launch the app again.
3. You can also remove the quarantine attribute in Terminal:

   ```bash
   sudo xattr -dr com.apple.quarantine /Applications/Viff.app
   ```

Only use these steps for an app whose source you trust.

## ⭐ Special thanks

<p align="center">
  <a href="https://linux.do/">
    <img src="./docs/assets/special-thanks/linux-do.png" width="42%" alt="LINUX DO">
  </a>
</p>

<p align="center">
  <strong>For all things AI, head to <a href="https://linux.do/">LINUX DO</a>. Wishing the community ever greater success.</strong>
</p>

## Contributors

Thank you to everyone who contributes to and improves Viff.

<a href="https://github.com/1lck/viff/graphs/contributors">
  <img src="https://raw.githubusercontent.com/1lck/viff/chart-assets/contributors.svg" alt="Contributors">
</a>

## License and credits

Viff's original code is [MIT licensed](LICENSE). Viva, JetBrains Mono, IntelliJ
Platform icons, and other dependencies retain their own licenses; see
[third-party notices](THIRD_PARTY_NOTICES.md).

The interface takes inspiration from IntelliJ IDEA's Git workflow. Viff is an
independent project and is not affiliated with or endorsed by JetBrains.

## Star History

<a href="https://www.star-history.com/#1lck/viff&Date">
  <img alt="Star History Chart" src="https://raw.githubusercontent.com/1lck/viff/chart-assets/star-history-light.svg" width="100%" />
</a>
