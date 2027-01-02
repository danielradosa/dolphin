<img src="assets/icon.svg" width="112" alt="">

# Dolphin

A small web browser for macOS, Windows and Linux that shows the page and almost nothing else.

It uses the web engine your computer already has (WebKit on macOS, WebView2 on Windows, WebKitGTK on Linux), blocks ads and trackers, and keeps its settings in one plain text file.

<p>
  <a href="https://github.com/danielradosa/dolphin/releases/latest/download/dolphin.dmg"><img src="assets/download-macos.svg" height="60" alt="Download for macOS"></a>
  <a href="https://github.com/danielradosa/dolphin/releases/latest/download/dolphin.exe"><img src="assets/download-windows.svg" height="60" alt="Download for Windows"></a>
  <a href="https://github.com/danielradosa/dolphin/releases/latest/download/dolphin-linux-x64.tar.gz"><img src="assets/download-linux.svg" height="60" alt="Download for Linux"></a>
</p>

## Install

### macOS

Needs macOS 13 or later, on Apple silicon or Intel.

1. Open `dolphin.dmg` and drag Dolphin into Applications.
2. Open Dolphin. The app is not signed with an Apple developer account, so macOS stops it the first time. Go to **System Settings > Privacy & Security** and click **Open Anyway**.

To open links from other apps in Dolphin, go to **System Settings > Desktop & Dock** and choose it as **Default web browser**.

### Windows

Needs 64-bit Windows 10 or 11.

1. Put `dolphin.exe` in any folder and open it. There is no installer.
2. The file is not signed, so Windows may show a warning the first time. Click **More info**, then **Run anyway**.

If Dolphin does not start on Windows 10, install the [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).

### Linux

Needs GTK 4.12 and WebKitGTK 6.0, which Ubuntu 24.04, Debian 13, Fedora and Arch have. Install WebKitGTK first:

| System | Command |
|---|---|
| Ubuntu, Debian | `sudo apt install libwebkitgtk-6.0-4` |
| Fedora | `sudo dnf install webkitgtk6.0` |
| Arch | `sudo pacman -S webkitgtk-6.0` |

Then unpack Dolphin into your home folder:

```sh
tar -xzf dolphin-linux-x64.tar.gz -C ~/.local
```

It shows up in your app menu as Dolphin Browser. The command is `dolphin-browser`, because KDE's file manager is already called `dolphin`. For ARM computers, use [dolphin-linux-arm64.tar.gz](https://github.com/danielradosa/dolphin/releases/latest/download/dolphin-linux-arm64.tar.gz).

### From source

Needs [Go](https://go.dev/dl/) 1.27.5 or later. On macOS, run `xcode-select --install` first. On Linux, install the GTK 4 and WebKitGTK 6.0 development packages, on Ubuntu and Debian `libgtk-4-dev` and `libwebkitgtk-6.0-dev`.

```sh
git clone https://github.com/danielradosa/dolphin.git
cd dolphin
go build
```

On Windows, use `go build -ldflags "-H=windowsgui"` to start it without a console window.

## First start

There is nothing to set up. The block list comes with Dolphin, and ads in YouTube videos are blocked too. The first start takes a few seconds longer, because the web engine prepares the list once.

Dolphin does not connect to anything by itself. To get a newer block list, type `:filters` in the address bar and press Enter, or turn on "Update the block list by itself" in `dolphin:settings` to get one every week.

## Shortcuts

| macOS | Windows, Linux | What it does |
|---|---|---|
| `Cmd+L` | `Ctrl+L` | Address bar |
| `Cmd+T` / `Cmd+W` | `Ctrl+T` / `Ctrl+W` | New tab / close tab |
| `Cmd+Shift+T` | `Ctrl+Shift+T` | Reopen the last closed tab |
| `Cmd+1` to `Cmd+8` | `Ctrl+1` to `Ctrl+8` | Go to that tab |
| `Cmd+9` | `Ctrl+9` | Go to the last tab |
| `Ctrl+Tab` | `Ctrl+Tab` | Next tab, add `Shift` for the previous one |
| `Cmd+R` | `Ctrl+R` | Reload |
| `Cmd+[` / `Cmd+]` | `Alt+Left` / `Alt+Right` | Back / forward |
| `Cmd+F` | `Ctrl+F` | Find on the page |
| `Cmd+G` | `F3` | Next match |
| `Fn+Ctrl+F` | | Fill the screen with the window |
| `Fn+Ctrl+C` | | Center the window |

You can change all of these in the config file, except the ones for going to a tab and for the window. On keyboards without `[` and `]`, macOS shows the matching keys in the Page menu.

### Single-letter keys

Dolphin can also be controlled with single letters, as in Vim. This is off at first, because games and sites with their own shortcuts need those letters. Turn on "Single-letter keys" in `dolphin:settings`.

| Key | What it does |
|---|---|
| `j` / `k` | Scroll down / up |
| `f` | Show letters on links and buttons, then type them to click |
| `F` | The same, but open the link in a new tab |
| `o` | Open the address bar |
| `/` | Find on the page |
| `n` | Next match |
| `t` / `x` | New tab / close tab |
| `H` / `L` | Back / forward |

They work when you are not typing in a text field. Press `Esc` to leave a text field.

## Address bar

| Type | What happens |
|---|---|
| `example.com` | Opens the site |
| `some words` | Searches with your `default_search` |
| `w dolphins` | Searches with your `search w` line |
| `/words` | Finds the words on the page |
| `:b name` | Bookmarks the page as `name` |
| `name` | Opens that bookmark |
| `:filters` | Downloads the block lists now |
| `dolphin:settings` | Opens the settings |
| `dolphin:history` | Opens the pages you visited |
| `dolphin:downloads` | Opens your downloads |
| `dolphin:blank` | Opens the start page with your bookmarks |

While you type, Dolphin suggests your bookmarks, the pages you visited and its own pages. The best match is right above the address bar. Pick one with the up and down arrows or `Tab` and press Enter, or click it. Enter without picking one opens what you typed. Visited pages are only suggested when Dolphin keeps them (see [History](#history)). The suggestions never leave your computer, and you can turn them off in `dolphin:settings`.

## Zoom

`−` and `+` at the bottom right make a page smaller or larger, and a click on the percentage goes back to 100%. Dolphin remembers the zoom for each site in your config file.

## Downloads

Files go to your Downloads folder. `dolphin:downloads` shows how far they are, and there you can stop, open or find them. Closing Dolphin stops the ones that are still running.

## History

Dolphin keeps no history until you turn on "Keep visited pages" in `dolphin:settings`. `dolphin:history` then lists the pages you visited, newest first, and `dolphin:downloads` remembers finished downloads. Turning it off again deletes both lists.

Both are plain text files, `history` and `downloads`, in `~/.local/share/dolphin` on macOS and Linux and in `%LOCALAPPDATA%\dolphin\data` on Windows.

## Settings

Type `dolphin:settings` in the address bar. Changes are saved and used right away. Pages that are already open only need a reload after a change to the ad blocker, which takes a few seconds to get ready, and on Windows also after a change to the single-letter keys. Dolphin remembers the size and place of its window by itself.

## Config file

The settings page writes to a plain text file, which you can also edit yourself. It is called `config`, with no extension:

| System | File |
|---|---|
| macOS, Linux | `~/.config/dolphin/config` |
| Windows | `%APPDATA%\dolphin\config` |

The folder is made the first time Dolphin starts, and the file when you change your first setting. You can also make it yourself. Open it in any text editor, for example Neovim:

```sh
nvim ~/.config/dolphin/config          # macOS, Linux
nvim $env:APPDATA\dolphin\config       # Windows, in PowerShell
```

When you edit the file and go back to Dolphin, it loads the file again and tells you if it cannot read a line. The settings page leaves your own comments in it alone. Your bookmarks are in the same folder, in a file called `bookmarks`, with one `name address` per line.

### Example

This has every setting. Copy it and change what you like. An empty value keeps the default, and comments need their own line.

```ini
# Page to open at start.
# Default: dolphin:blank, the start page with your bookmarks
homepage =

# Open the tabs from last time instead of the start page: yes or no.
# Default: no
restore_tabs = no

# Suggest bookmarks and visited pages while you type in the address bar: yes or no.
# Default: yes
suggestions = yes

# Where to search. Your words are added at the end.
# Default: none, so searching is off until you set it
default_search = https://google.com/search?q=

# Keep a list of the pages you visited and the files you downloaded: yes or no.
# Default: no
save_history = yes

# Open http pages as https: yes or no.
# Default: yes
https_only = no

# Block ads and trackers, also in YouTube videos: yes or no.
# Default: yes
adblock = yes

# Download a new block list every week: yes or no.
# Default: no, the list only changes when you type :filters
update_filters = no

# persistent: keep cookies
# session: delete them when Dolphin closes
# none: delete them after every page
# Default: persistent
cookies = persistent

# Control Dolphin with single letters, as in Vim: yes or no.
# Default: no
letter_keys = no

# How Dolphin itself looks: system, light or dark.
# Default: system
theme = system

# Font of the tabs, the bottom line and Dolphin's own pages, by its name.
# Default: the font of your system, which is also used when this one is not installed
font =

# Size of that font, from 9 to 24. The tabs and the bottom line grow with it.
# Default: 12
font_size = 12

# The lines below have no "=" and can be used as many times as you like.

# Colors of Dolphin itself: color <part> <in light> <in dark>.
# These are the defaults.
# color bar #ececec #262626
# color page #ffffff #1c1c1c
# color text #1f1f1f #ebebeb
# color quiet #5a5a5a #a8a8a8
# color error #a3201a #ff9c94

# Change a shortcut: shortcut <keys> <action>. Keys are cmd (only on a Mac), ctrl, alt and shift with
# a letter, a sign or one of: tab, enter, space, left, right, up, down, home, end, pageup, pagedown,
# plus, minus, f1 to f12. On Windows, alt only works with left and right.
# Actions: focus_url, find, find_next, new_tab, close_tab, reopen_tab, next_tab, previous_tab,
# back, forward, reload, zoom_in, zoom_out, zoom_reset, history, downloads, settings, none
# shortcut cmd+k focus_url
# shortcut cmd+shift+h history
# shortcut cmd+plus zoom_in
# shortcut cmd+r none

# Block lists to use instead of the built-in one, which is HaGeZi Pro++.
# A list is downloaded once when you add it.
# Works with hosts files and with lists of ||example.com^ lines.
# blocklist https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts

# Do not block anything on this site.
# allow_ads example.com

# Allow http on this site when https_only is on.
# allow_http example.com

# Zoom of one site in percent. The buttons at the bottom right write these lines.
# zoom example.com 125

# Search one site by its short name, here "w dolphins".
# search w https://en.wikipedia.org/w/index.php?search=
# search yt https://www.youtube.com/results?search_query=

# Change a letter, when letter_keys is on: bind <key> <action>. Capital letters are separate keys.
# Actions: scroll_down, scroll_up, hints, hints_new_tab, focus_url, find,
# find_next, new_tab, close_tab, reopen_tab, next_tab, previous_tab,
# back, forward, reload, zoom_in, zoom_out, zoom_reset, history, downloads, settings, none
# bind J next_tab
# bind K previous_tab
# bind u reopen_tab
# bind r reload
# bind x none
```

## License

[MIT](LICENSE). The built-in block list is [HaGeZi Multi PRO++](https://github.com/hagezi/dns-blocklists), unchanged, under the [GPL-3.0](internal/blocker/filters/LICENSE).
