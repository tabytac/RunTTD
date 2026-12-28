# RunTTD

[![CI](https://github.com/tabytac/RunTTD/actions/workflows/ci.yml/badge.svg)](https://github.com/tabytac/RunTTD/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/tabytac/RunTTD)](https://github.com/tabytac/RunTTD/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/tabytac/RunTTD/total)](https://github.com/tabytac/RunTTD/releases)
[![License](https://img.shields.io/badge/License-CC%20BY--NC--SA%204.0-blue.svg)](LICENSE)

A small desktop launcher for OpenTTD and JGR's Patchpack (JGRPP). RunTTD downloads vanilla releases, nightly builds or JGRPP. Profiles keep your servers, saves and launch options together.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/main-window-dark.png">
    <img src="docs/screenshots/main-window-light.png" alt="RunTTD main window" width="820">
  </picture>
</p>

See [Known issues](#known-issues) for compatibility details.

## Getting started

1. Get the build for your OS from the [Releases](https://github.com/tabytac/RunTTD/releases) page: a Windows `.exe`, a Linux `.tar.gz` or a macOS `.dmg`.
   - **On a Mac:** open the `.dmg`, drag RunTTD into Applications, then open it. The first time, macOS shows "RunTTD Not Opened", because the app isn't signed by Apple. Click **Done**, open **System Settings** › **Privacy & Security**, scroll down to **Security**, click **Open Anyway** and enter your password. When macOS asks "Open “RunTTD”?", click **Open Anyway** again. On macOS 14 or earlier, Control-click RunTTD in Applications, choose **Open**, then **Open** again. You only do this once for each new version.
2. On Windows and Linux, RunTTD is portable. Put it in its own folder and run it. It writes config and profiles to `runttd-config.json` next to the executable. The Mac app keeps them in `~/Library/Application Support/RunTTD/` instead. To open that folder, choose **Go** › **Go to Folder…** in Finder and paste the path.
3. On first launch, set the **Parent folder**, where RunTTD downloads clients, and the **Documents folder**, which holds your OpenTTD `save/` folder. Then pick a default client.
4. Create a profile, pick a client and version, and click **Run**. RunTTD downloads the client if needed and starts the game.

## Features

- **Profile system.** Set up separate profiles for different saves, servers or JGRPP versions and switch between them.
- **Auto-download.** If the chosen client and version aren't installed, RunTTD downloads them. Vanilla builds come from the OpenTTD CDN and JGRPP builds from GitHub releases. If a checksum is published for the file, RunTTD uses it to catch a damaged download before installing it.
- **Version pinning.** Lock a profile to a specific version like `0.72.2`, or use `latest` to get the newest release.
- **Status indicator.** Each profile shows whether it's ready, has an update available, isn't installed yet or points at a custom build that can't be found, and which version it will run. Every state has its own mark shape as well as colour, and the Run button says what it will do: "Run", "Update & run" or "Download & run". `latest` and nightly profiles check for a newer version in the background.
- **Custom builds.** Run your own OpenTTD build by pointing a profile at its executable folder instead of a downloaded release.
- **Auto-launch on startup.** Mark one profile to launch when RunTTD opens. RunTTD stays open after that launch, even if auto-close is on.
- **Quick launch.** Press `1` to `9`, or `0` for the tenth profile, to launch that profile.
- **Keyboard control.** Everything works from the keyboard, including the editor and Settings tabs and reordering profiles with `Alt`+`Up`/`Down`. Press `F1`, or click `?` in the header, for the full list.
- **Update notifications.** RunTTD checks for new releases on startup and links to the download.
- **Custom themes.** Eight accent colour presets, with light, dark and system theme modes.
- **Multiplayer quick-join.** Store the server address or invite code, passwords and company details per profile, and the game opens straight to that server.
- **Save path loading.** Point a profile at a save folder and RunTTD loads the most recent `.sav` file in it.
- **Installed-clients library.** See every downloaded version, its size on disk and the total space used. Bulk cleanup skips pinned installs, the offline fallback for each latest profile, and installs containing a custom profile’s executable folder. You can still remove these folders individually after a warning names the affected profiles.
- **Profile search.** Filter the profile list by name when you have many profiles.

## Compatibility

Tested on Windows, on Linux amd64 through WSL, and on macOS 26 on an Intel Mac (in a virtual machine). The Mac app needs macOS 12 (Monterey) or later. Macs with Apple silicon get the same universal app, but it hasn't been tested on one yet.

## Profiles

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/profile-detail-dark.png">
    <img src="docs/screenshots/profile-detail-light.png" alt="The profile detail panel" width="820">
  </picture>
</p>

Each profile stores:

| Field | What it does |
|---|---|
| **Name** | Display name in the list |
| **Client** | Which build to use: Vanilla OpenTTD (releases), Vanilla OpenTTD (nightly), JGRPP, or Custom executable |
| **Version** | Client version to use, either `latest` or a specific tag like `0.72.2`. Custom profiles don't use it. |
| **Executable folder** | Custom client only. The folder that contains your own `openttd` executable. |
| **Launch mode** | How the game starts: at the main menu, by loading a specific save file, by loading the newest save in a folder, or by joining a multiplayer server |
| **Save path** | Relative path under your OpenTTD `save/` folder, for example `JGR-Saves/Japan-Game`. RunTTD loads the most recent save in that folder. It can also be an absolute path, or blank. |
| **Server address or invite code** | The multiplayer server to join, either as an address like `play.example.com` or `play.example.com:3979`, or as an invite code like `+Nh3bXk2Q`. Invite codes need OpenTTD 12.0 or later. |
| **Server password** | If the server requires one |
| **Company number** | Which company slot to join |
| **Company password** | If the company requires one |
| **Config file override** | Optional path to a different `openttd.cfg` for this profile |
| **No config save** | Stops OpenTTD writing config changes back on exit |
| **NewGRF scan behaviour** | How OpenTTD scans and loads NewGRFs at startup |
| **Custom arguments** | Extra command-line flags passed straight to the OpenTTD executable |

Create, edit, duplicate and delete profiles from the main window. Everything lives in `runttd-config.json`, next to the executable on Windows and Linux, or in `~/Library/Application Support/RunTTD/` for the Mac app. You can also edit the file by hand.

The **Installs** screen lists every downloaded version grouped by client, with its size on disk and the profiles that use it. One click cleans up the versions nothing uses.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/manage-installs-dark.png">
    <img src="docs/screenshots/manage-installs-light.png" alt="The Installs screen" width="820">
  </picture>
</p>

New profile shortcuts show an error dialog if the launch fails. Recreate existing shortcuts to get the same error feedback.

## Settings

Click **Settings** at the bottom of the profile list. The options sit in four tabs: Files & storage, Launching, Appearance, and Network & system.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/settings-window-dark.png">
    <img src="docs/screenshots/settings-window-light.png" alt="The Settings dialog, Launching tab" width="820">
  </picture>
</p>

- **Parent folder.** Where RunTTD downloads and extracts client versions, each in its own versioned folder such as `openttd-15.3-windows-win64` or `openttd-jgrpp-0.72.4-windows-win64`. It can't be the same as your documents folder.
- **Per-client subfolders.** On by default. Installs go under `/jgrpp`, `/vanilla` and `/vanilla-nightly`. Turn it off to have every client share the parent folder.
- **Documents folder.** Your OpenTTD documents folder, where `save/` lives. `openttd.cfg` is there too, except on Linux, where it is usually in `~/.config/openttd`.
- **Auto-close.** Close RunTTD once OpenTTD starts.
- **Auto-open the log view.** Open the live log view when a launch starts, instead of the compact status band on the main screen. Both show when RunTTD is downloading or extracting. You can cancel a download before extraction begins.
- **Verbose logging.** Detailed log messages during launch. The command summary shows the executable, launcher-selected option names, and whether custom arguments were applied.
- **Default client.** Which client new profiles start with.
- **CDN base URLs.** Override the vanilla stable and nightly download mirrors if you want.
- **Build target.** Defaults to Auto-detect, which resolves per machine, so a shared config works on any PC. Override it only to download builds for a different system.
- **GitHub API URL.** Advanced. The default works, so you rarely need to change it.

## Known issues

- **The Mac app isn't signed by Apple.** The first time you open each new version, macOS blocks it until you click **Open Anyway**, as described in [Getting started](#getting-started). macOS also asks before RunTTD first uses your Documents folder, and (on macOS 15 or later) before a game it starts first joins a server on your local network. It may ask again after an update.
- **On a Mac, a profile shortcut opens a Terminal window.** It shows the launch progress, and you can close it once the game starts; the game keeps running. Because the game then runs from Terminal, macOS asks the first time whether Terminal may use your Documents folder.
- **Linux is only tested through WSL on amd64.** Native Linux desktops, Wayland and other architectures may work. I haven't tried them.
- **On Linux, RunTTD only uses the generic build.** It downloads `linux-generic-amd64`, not the Debian or Ubuntu packages or the dedicated-server builds. You can still point a custom executable profile at another build you installed yourself, but dedicated-server builds are headless and won't run as a playable client.
- **Error handling is best-effort.** If a download or extraction fails, RunTTD cleans up the partial archive, logs what went wrong when verbose logging is on, and stops rather than retrying. It does try several archive formats and URLs first.
- **Not heavily tested across odd config combinations.** It works for the setups I use. Unusual path, version or profile combinations may cause errors.
- **Toggling per-client subfolders does not migrate existing installs.** Switching it on or off does not move folders you already downloaded, so RunTTD won't find them in the new location and downloads them again on the next launch. It leaves the old folders where they are. Move or delete them yourself.

## Troubleshooting

- **RunTTD exits immediately.** Set `logToFile` to `true` by hand in `runttd-config.json`, then check `log.txt` in the same folder. On a Mac, both are in `~/Library/Application Support/RunTTD/`.
- **"Executable not found".** Make sure your parent folder path is correct and contains extracted client folders like `openttd-15.3-...` or `openttd-jgrpp-...`.
- **Save not loading.** Check that the save path in your profile matches a real folder under your OpenTTD `save/` directory. RunTTD picks the newest `.sav` file in that folder.
- **Download fails.** With verbose logging on, the log shows which URLs RunTTD tried. The cause is usually a connection or mirror problem. If RunTTD says the download was damaged, launch the profile again to download a fresh copy.
- **macOS says RunTTD can't be opened.** The app isn't signed by Apple. Open **System Settings** › **Privacy & Security**, scroll down to **Security**, click **Open Anyway**, enter your password, then click **Open Anyway** again. On macOS 14 or earlier, Control-click the app and choose **Open** instead.
- **macOS says RunTTD "is damaged".** This is rare, for example after copying the app with a tool that drops its signature. Download the `.dmg` again. If that doesn't help, run `xattr -dr com.apple.quarantine /Applications/RunTTD.app` in Terminal.

## Building from source

Requires Go 1.26+. Linux builds also need `libgl1-mesa-dev` and `xorg-dev`. macOS builds need Apple's Command Line Tools (`xcode-select --install`).

```bash
# Windows
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/RunTTD.exe ./cmd/runttd

# Linux, or a bare macOS executable
go build -trimpath -ldflags "-s -w" -o dist/RunTTD ./cmd/runttd

# macOS: RunTTD.app in dist/RunTTD-macos-universal.dmg
bash packaging/macos/package.sh dev
```

A build looks for `runttd-config.json` next to itself, then in the folder above it, so test builds in sibling folders under `dist/` can share one config. `go run ./cmd/runttd` keeps the config in the working folder instead, since Go deletes its temporary build.

## Translations

RunTTD embeds [the English catalog](internal/messages/catalog/en.json) for the window and command line.
To add a language, create a JSON file in the same directory named for its locale, such as
`fr.json`, and rebuild. RunTTD matches the system's preferred languages and uses English
for missing messages or templates it can't render. On Windows, it uses your preferred
display languages. RunTTD skips rejected optional catalogs
and reports the file and error in the launcher's log or on CLI stderr.
Keep the message IDs and named values such as `{{.Profile}}`.
For messages with counts, provide the plural forms your language uses, including `other`.
Keep CLI flags, command examples, filenames and product names intact. Use distinct labels
within each option group. Version preset labels should differ from release tags and stored
aliases such as `latest-testing`. The `messages.English` calls supply generated names stored on
disk and the fixed `--version` output.

## License

This project is licensed under the [Creative Commons Attribution-NonCommercial-ShareAlike 4.0 International License](LICENSE) (CC BY-NC-SA 4.0).
