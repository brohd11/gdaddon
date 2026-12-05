## gdaddon - TUI addon manager for Godot

Package and repo manager made for Godot.

gdaddon installs packages; [gdpackage](https://github.com/brohd11/godot-gdpackage) authors, tests
and releases them.

Designed to work with standard addon project structure, but also supports submodules structure.


![gdaddon interface](doc/gdaddon.jpg)

### Features
 - Project manifest - one button to install all logged plugins to pinned version
 - Update Check - checks for new releases of all your plugins
 - Declare dependencies - reads from plugin.cfg or package.cfg, see below
 - Search - query Github, Asset Store, Asset Lib to add directly to your project
 - Global manifest - quickly add your favorite addons to your project
 - Addon sets - save a collection of addons that can be added together
 - Archive - save a copy of any package locally, can be used for install
 - One-shot CLI install - `gdaddon install owner/repo`, dependencies and all

### Examples
Installing 25 addons: [here](https://youtu.be/1EIBzfUs50g)

#### [gdaddon - EditorPlugin](https://github.com/brohd11/gdaddon-editor-plugin)
This is the Godot EditorPlugin companion to gdaddon. Currently, it runs a check for updates on installed addons
and alerts if any are available.

Run `gdaddon plugin install` in the directory containing `project.godot` to download
the latest stable release into `addons/gdaddon/`, then enable **gdaddon** in
Project Settings > Plugins. Run the same command again to refresh it independently
of the gdaddon binary. It does not read, create, or modify an addon manifest.
It honors `gitignore_installs`; use `--force` to replace an unrelated destination
or a newer installed plugin.

## Quick Start

### Install

#### Quick install

Unix:
```bash
curl -fsSL https://raw.githubusercontent.com/brohd11/gdaddon/main/install.sh | sh
```

Windows:
```powershell
irm https://raw.githubusercontent.com/brohd11/gdaddon/main/install.ps1 | iex
```

To update:
```
gdaddon update
```

More install details (location, flags, etc): [shared install reference](https://github.com/brohd11/goutil/blob/main/docs/install.md).

**macOS note:** a binary downloaded **in a browser** gets quarantined by Gatekeeper. Clear it
with `xattr -dr com.apple.quarantine path/to/binary`. This doesn't apply to the installer
above; the attribute is set by browsers, not by `curl`.


### Manifest
Each addon has an entry in the manifest. This editable via the TUI, or by hand.
The path field is for installing repos that are in the submodule format, where it is difficult to infer the plugin directory name.

The key is the entry's identity: new entries are keyed by repo (`<host>/<owner>/<repo>`), so re-adding an addon
updates the entry it already has rather than making a second one. Keys you write yourself keep working as they always did.
The `name` field is the label you actually read — filled in on install from the addon's own `plugin.cfg` when it declares
a `name`, never overwriting one you set.

A branch can be installed as a live git clone (`kind: clone`) or as a commit-pinned package snapshot — the latter records the branch's HEAD `commit:` sha and installs that commit's archive, so it's reproducible. See the [docs](doc/docs.md) for details.

```
github.com/user/repo:
	name: "MyAddon"
	tag: "v1.0.0-stable"
	version: "1.0.0"
	url: https://github.com/user/repo/archive/refs/tags/v1.0.0-stable.zip
	path: addons/terrain_3d
```

### Dependency Management
If your addon relies on third party content, you can define those in its `plugin.cfg`
or `package.cfg` (legacy `addon.cfg`/`version.cfg` are still read), under a `[package]` or
`[plugin]` section. Keys in `[package]` override the same keys in `[plugin]`; the legacy
`[addon]` section is still read, between the two:
```
[plugin]
name="My Plugin"
require=[
    "user/repo@v1.0.0",               # the tag's source, or newer
    "user/other@latest",              # newest release's tag, pinned when it's recorded
    "user/ext/release@v2.0.0",        # the tag's uploaded release asset (GDExtension, ...)
    "user/lsp/release@v1.0.0:*.zip",  # ... picked by glob when it uploads several
]
```
A spec is `owner/repo[/release][@ref[:glob]]`, the same grammar gdpackage builds
against and the same text `gdaddon install` takes: a plain tag is its source, `/release`
its uploaded asset. A `require` can't ask for a clone — clone what you're working on at
install time (`gdaddon install owner/repo/clone@main`). See the [docs](doc/docs.md) for
the full grammar.

The existing `deps` spelling remains valid. If both keys are present, `require` wins,
including when it is an empty list. When the addon is installed, its config will be read
and checked for dependencies. If they are found and the dependency is not present, the
addon will be flagged and you can run the get dependencies command to add them to your
project.

A Git tag does not need a published release: a plain spec installs the tag's source ZIP.
The package browser's **Tags** entry exposes these versions for manual installation.
Latest installs and updates use published releases.

If you don't have a tagged version, just the repo will be added to your project where you can add the proper version manually.

There is also an "Install All + Deps" command that will  install, check for dependencies, loop, until there are none left that can be installed.

### Installing one addon from the command line

`gdaddon install` adds a single addon to the current project without opening the TUI,
along with the dependencies that addon declares (and theirs, and so on). Unlike
"Install All + Deps", nothing else in the manifest is touched.

```bash
gdaddon install user/repo-name                     # latest release's source (newest tag if none)
gdaddon install user/repo-name@v1.2.0              # a specific tag's source
gdaddon install user/repo-name/release@v1.2.0      # its uploaded release asset
gdaddon install codeberg.org/someone/their-addon   # a host other than github.com
gdaddon install user/repo-name/clone               # live git checkout, default branch
gdaddon install user/repo-name/clone@dev           # live git checkout, branch dev
```

Manifest discovery starts at the git toplevel (or `--root`), and a manifest is created
there if none exists. The project directory defaults to the manifest's directory;
set top-level `project_root: godot` to target a nested `godot/` project, or
`project_root: ..` for a manifest stored under the project's `tools/` directory.
Addon paths are relative to that resolved project directory.
Other flags: `--asset` to pick a release
asset when a release ships several (`*-gdsh.zip` gdsh builds are never picked on their own), `--name` to record it under a different name, and
`--no-deps` to skip dependency resolution.

### The full command line

```bash
gdaddon                       # the TUI (search starts at the git toplevel, or name a directory)
gdaddon install --all         # install everything the manifest lists, plus declared deps
gdaddon install owner/repo    # install one addon, plus its declared deps
gdaddon plugin install       # latest companion editor plugin; run in the Godot project root
gdaddon list                  # the manifest's install status
gdaddon list --json           # the same, as JSON for tools to parse
gdaddon list --updates        # also check each addon for a newer release (network)
gdaddon update-addons         # update installed addons to their latest release
gdaddon update                # update the gdaddon binary itself
gdaddon repos -- git status   # run a command in every git repo under the project
```

`update` is the gdaddon binary; `update-addons` is the Godot addons. Manifest commands
take the search directory as an optional argument (`install` takes it as `--root`,
since its argument is the repo). `plugin install` requires `project.godot` in the
current directory and accepts no directory argument.


More docs can be found [here](doc/docs.md)
