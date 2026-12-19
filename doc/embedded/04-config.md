# Config and sources

gdaddon keeps everything of its own under `~/.gdaddon`, created on first run.

## What's in there

```
~/.gdaddon/
  config/config.yml    archive dir, theme, last search source
  config/sources.yml   search sources and per-host VCS rules
  hooks/config.yml     optional Git action commands (see Git action hooks)
  archive/             downloaded package zips
  plugins.yml          your global addon list (optional `category: "a/b"` folders it)
```

Both config files are written once, with defaults, and then left alone — they're yours to
edit, and gdaddon reads whatever it finds. The folder is safe to commit.

## config.yml

- `archive_dir` — where downloaded package zips are kept. Defaults to `~/.gdaddon/archive`
- `theme` — the color theme. Actions ▸ Theme changes it and writes it here
- `gitignore_installs` — off by default. When `true`, each package or clone install adds
  `/<path>/` to the project root's `.gitignore` unless a line already covers it. The entry
  follows the addon if you change its path in the install-location form

`t` opens a terminal at the addon's directory in *this* window — gdaddon steps aside and
returns when the shell exits. `T` and Open ▸ Terminal open a separate window instead,
auto-detecting the emulator (Terminal.app on macOS, the common emulators on Linux); `ctrl+t`
opens the directory in the file manager.

The `t` shell shows `[gdaddon] exit returns to gdaddon` above each zsh, bash or fish prompt.
Nested app terminals show the full app chain. Other shells show the reminder once on entry.

The archive is what makes a re-install offline-capable: a zip gdaddon has already
downloaded is stored per repo, listed back as an `(archived)` release, and reinstalled
from disk. The Archive tab browses and prunes it.

## sources.yml

Two things live here.

### Search sources

Where the Search tab looks. The Godot Asset Store is configured out of the box; add your
own and it appears alongside it.

### Per-host VCS rules

How to talk to a git host: where its releases live, how to list tags and branches, how to build a
source-archive URL. github.com and codeberg.org ship as defaults, and any host with a
rule gets the listings configured for it. A host *without* one still works — gdaddon falls
back to a plain git clone, it just can't enumerate versions for you.

Git tag discovery uses `vcs.tags` (`url`, `name_path`, and optional `results_path`)
with `vcs.source_archive`. The GitHub and Codeberg defaults include these rules.
Explicit version lookups follow the API's `Link` pagination headers to find older
releases and tags. Existing source files are not migrated or supplemented: regenerate
`sources.yml` to pick up the new defaults.

Branch pinning also comes from these rules (`commit_archive_url` and
`branches.commit_path`). A `sources.yml` written before those keys existed will still
work, but branch packages will float on the branch HEAD instead of pinning a commit.
Delete the file and re-run gdaddon to regenerate it with the current defaults — you'll
lose any edits you made to it, so copy them out first.

Private-repo release assets need `releases.asset_api_url_path` and
`releases.asset_api_accept` (GitHub: `url` and `application/octet-stream`). GitHub answers
a private `browser_download_url` with 404 even with a token, so a 404 there is retried through
the asset's API URL. An older `sources.yml` without these keys can't install private
release assets: add the two keys under the github.com `releases:` rule.

## Updating gdaddon itself

Actions ▸ Update gdaddon (or `gdaddon update` from a shell) checks for a newer release
and installs it in place, over wherever this binary lives. gdaddon also checks on
startup and drops a line in the status bar when one is waiting. A self-update doesn't
change the process already running, so relaunch to pick it up.

Placing the binary in the first place is `install.sh`'s job, not gdaddon's.

### GitHub search filters

GitHub search offers optional Owner (user or organization login), License (a key such
as `mit` or `apache-2.0`), and Include forks controls. An owner is enough to search
without query text. Include forks starts off and includes originals alongside forks
when enabled. Submitted filters are remembered for this session only.

Search rules can declare `query_syntax: github` to enable these controls. Existing
rules using `https://api.github.com/search/repositories` are recognized automatically;
no source-file regeneration is needed. Other sources do not receive these filters.
