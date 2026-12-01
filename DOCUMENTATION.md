# must - Documentation

## Usage

### Launching

```
must [FLAGS] [PATHS...]

PATHS:
  /path/to/song.mp3        Play a single file
  /path/to/album/dir/      Play all audio files in directory
  /path/to/playlist.m3u    Load and play an M3U/M3U8 playlist

FLAGS:
  -h, --help               Show help message and exit
  -v, --version            Show version and exit
  --random, --shuffle      Shuffle playback order
  --play                   Auto-play on launch
  --no-restore             Don't restore last session
  --repeat [off|all|one]   Set repeat mode (default: all if flag given without arg)
  --layout LAYOUT          Set layout: large, medium, compact, narrow
  --sleep DURATION         Start sleep timer (e.g., 20m, 1.5h)
  --alarm TIME             Start app at wall-clock time (e.g., 7:20am, 19:20)
  --lastfm-auth            Run Last.fm OAuth flow
  --librefm-auth           Run Libre.fm OAuth flow
```

### Examples

```bash
must                          Launch with default settings
must --play                   Launch and auto-play
must ~/Music/Radiohead/       Play an album directory
must song.flac                Play a single track
must playlist.m3u             Play a playlist
must --random ~/Music/        Shuffle play entire library
must --repeat one track.mp3   Repeat one track
must p radiohead              Auto-start: search and play (or artist:radiohead)
must ps depeche mode          Auto-start: search, shuffle, and play
must --shuffle p beatles      Auto-start: search, shuffle, and play
must --alarm 7:00am           Launch as an alarm (blocks until 7am, then starts playback)
```

### IPC Control Commands

While must is running, you can control it from another terminal. `play` and `playshuffle` also work
when must is not running — they auto-start the TUI, search, and play:

```
must <COMMAND> [ARGS...]

COMMANDS:
  play [arg] / p [arg]        Replace playlist and play (resume if no arg)
  playshuffle [arg] / ps [arg]  Replace, enable shuffle, play
  enqueue <arg> / e <arg>     Add to end of playlist
  enqueue-next <arg> / en <arg>  Insert after current track
  pause                       Toggle play/pause
  next / n                    Skip forward
  previous / pr               Skip backward
  stop                        Stop playback
  clear / c                   Clear playlist (current song finishes)
  remove <pos> / rm <pos>     Remove track at playlist position
  go [pos]                    Jump to playlist position (or show current)
  move <from> <to>            Move track in playlist
  shuffle [on|off]              Set shuffle mode (or toggle when no arg)
  repeat [all|one|off]        Set repeat mode (or show current)
  replaygain [off|track|album] / rg  Set ReplayGain normalization (or show current)
  status / s                  Show full playback state
  current                     Show now-playing (one line)
  list                        Show full playlist
  find <query> / f <query>    Search library, returns numbered results
                              Prefix: artist:<q>, album:<q>, genre:<q>, year:<y>
                              Subsonic: subsonic:artist:<q>, subsonic:album:<q>,
                                subsonic:song:<q>, subsonic:genre:<q>, subsonic:year:<y>,
                                subsonic:songid:<id>, subsonic:albumid:<id>
                              (config server_name or server_badge prefix also works,
                                e.g. navidrome:<q> or n:<q>)
  library                     Show music directory, library stats, Subsonic status/libraries, and multi-library mode
  playlists                   List saved and Subsonic playlists
  save <name>                 Save current playlist as .m3u
  rescan                      Rescan music library

ARG resolution for play / enqueue / enqueue-next:
  <n>           Result number from last 'must find'
  /path         File, album directory, or .m3u playlist
  playlist:<n>  Saved playlist from playlists directory
  subsonic:<q>  Search Subsonic server and play (or server_name:<q> / server_badge:<q>)
  artist:<q>    Search and play artist
  album:<q>     Search and play album
  genre:<q>     Search and play genre
  year:<y>      Search and play year or range (1997 or 1995-2000)
  <text>        Free-text FTS5 search
```

## Keybindings

| Key | Action |
|-----|--------|
| `space` | Play/pause |
| `n` / `p` | Next / previous track |
| `←` / `→` | Seek -10s / +10s |
| `r` | Cycle repeat (off/all/one) |
| `s` | Toggle shuffle |
| `ctrl+r` | Restart current song |
| `e` | Enqueue (append to playlist) |
| `E` | Enqueue next (after current track) |
| `f` | Favorite/unfavorite track (⭐) |
| `d` | Delete track from playlist |
| `D` | Clear playlist |
| `J` / `K` | Move track down / up |
| `g` / `G` | Move track to top / bottom |
| `X` | Reverse playlist order |
| `S` | Save playlist to M3U |
| `R` | Rescan library |
| `c` | Copy song info to clipboard |
| `y` | Plain lyrics |
| `Y` | Synced lyrics |
| `i` | Artist bio |
| `I` | Artist gallery |
| `L` | Lidarr browser |
| `T` | Temp directories modal | 
| `o` | Options modal |
| `z` | Sleep timer |
| `V` | Visualizer view |
| `F` | Fullscreen visualizer |
| `v` / `tab` | Cycle views (now-playing, playlist, lyrics, visualizer, etc.) |
| `u` | Update view |
| `/` | Search library (artists, albums, tracks, playlists) |
| `l` | Library browser (artists, genres, playlists) |
| `A` | Explore library (random album browser; `l` = play a random album) |
| `H` | Toggle header visibility |
| `M` | Toggle footer visibility |
| `?` | Help |
| `esc` | Back / close modal |
| `q` / `ctrl+c` | Quit |

### Explore modal

Press `A` to open a randomized album browser drawn from every configured source
(local library, Subsonic, and temp dirs). The batch is allocated with one
guaranteed slot per source and the rest weighted by each source's album count,
so no source disappears entirely. All items fit on screen for the current
terminal height (6–20 items); no scrolling is needed on a normal large layout.

| Key | Action |
|-----|--------|
| `↑` / `↓` (`k` / `j`) | Move selection |
| `pgup` / `pgdn`, `home` / `end` | Jump |
| `enter` | Play the selected album |
| `e` / `E` | Enqueue / enqueue next |
| `l` | "Feeling lucky": play a random album from the current source now |
| `r` | Reroll the current source |
| `ctrl+t` / `tab` / `s` | Cycle source: all → local → subsonic → temp |
| `ctrl+l` / `ctrl+s` / `ctrl+d` | Jump directly to local / subsonic / temp |
| `esc` / `q` | Close |


## Configuration

Config file: `~/.config/must/config.toml` (auto-created with defaults on first run)

### Core Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `music_dir` | `~/Music` | Root directory for library scanning (legacy, use music_dirs) |
| `music_dirs` | `["~/Music"]` | Array of root directories for scanning; overrides music_dir |
| `playlist_path_mode` | `relative` | Path format when saving playlists: relative or absolute |
| `repeat_mode` | `off` | Repeat mode: off, all, one |
| `shuffle` | `false` | Shuffle playback order |
| `replaygain_mode` | `off` | ReplayGain volume normalization: off, track, album |
| `mouse_enabled` | `false` | Enable hover, click, and wheel interaction in the library browser |
| `mouse_focus_on_hover` | `false` | Focus a browser column when the pointer moves over it |
| `show_header` | `true` | Show header bar on startup (toggle with `H`) |
| `show_footer` | `true` | Show keybinding footer on startup (toggle with `M`) |
| `restore_on_start` | `true` | Restore last session on startup |
| `autoplay` | `false` | Auto-play a random album on launch |
| `layout` | `large` | UI layout: large, medium, compact, narrow |
| `temp_dirs` | `["~/Downloads", "/tmp/music"]` | Array of directories for music not in main library |

### Display & Theme Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `show_album_art` | `true` | Display album art (Kitty > iTerm2 > Sixel > halfblocks) |
| `copy_album_art` | `false` | Save album art to file (for desktop widgets) |
| `album_art_path` | `/tmp/cover.jpg` | Path for album art copy |
| `transparent_background` | `false` | Use terminal's background color |
| `disable_theme` | `false` | Disable all theming, use terminal's default colors |
| `colors_file` | `""` | Path to custom colors.toml, takes priority over theme setting |
| `theme` | `""` | Built-in theme: catppuccin-mocha, gruvbox-dark, dark-red, osaka-jade, synth, basic |
| `force_protocol` | `""` | Force image protocol: kitty, sixel, halfblocks, iterm2 |
| `title_animation` | `off` | Typewriter reveal for now-playing metadata: off (instant), machine (fixed cadence, one char per tick), human (bursty human-like typing with pauses) |
| `title_animation_scope` | `song` | Which rows the reveal covers: song (title only), all (title, then artist, then album) |

### Terminal Palette (when disable_theme is true)

| Setting | Default | Description |
|---------|---------|-------------|
| `[terminal_palette]` | | Palette indices for cursor/accent/muted colors |
| `cursor` | `2` | Palette index for cursor color (0-15) |
| `accent` | `4` | Palette index for accent color (0-15) |
| `muted` | `8` | Palette index for muted color (0-15) |

### Visualizer Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `[visualizer]` | | Audio visualizer settings |
| `mode` | `Segmented` | Default mode: Bars, Braille, ClassicPeak, Wave, Stars, BrailleBars, Rain, Segmented, Binary |
| `show_info` | `fade` | Song info overlay: fade, on, off |
| `info_duration` | `5` | Seconds to show song info overlay |
| `real_audio` | `true` | Use real audio capture. Linux: PipeWire/PulseAudio. Windows: WASAPI (built-in). macOS: SoX + BlackHole. |

### API Keys & Integrations

| Setting | Description |
|---------|-------------|
| `theaudiodb_api_key` | Free key `123` works for basic usage |
| `discogs_token` | Discogs personal access token (artist images + higher rate limits) |
| `discogs_key` / `discogs_secret` | Alternative OAuth app auth (requires both) |
| `[lastfm]` | Last.fm scrobbling (run `must --lastfm-auth`) |
| `[librefm]` | Libre.fm scrobbling (run `must --librefm-auth`) |
| `[listenbrainz]` | ListenBrainz scrobbling |
| `[lidarr]` | Lidarr music manager integration |
| `[subsonic]` | Subsonic-compatible server client (Navidrome, Jellyfin, etc.) |
| `notifications_enabled` | Desktop notifications on song change |
| `notifications_show_art` | Include album art thumbnail in notifications |

### Subsonic Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `[subsonic]` | | Subsonic-compatible server client (Navidrome, Jellyfin, etc.) |
| `enabled` | `false` | Enable Subsonic server integration |
| `url` | `""` | Server base URL (e.g., `http://navidrome.local:4533`) |
| `username` | `""` | Subsonic username |
| `password` | `""` | Subsonic password or hex-encoded token |
| `server_name` | `"Subsonic"` | Display name for the server; used as a prefix in IPC commands (e.g., `navidrome:radiohead`) |
| `server_badge` | `"S"` | 1-2 char badge shown next to remote search results and tracks; also usable as a prefix in play commands (e.g., `n:radiohead`) |
| `multi_library` | `"auto"` | Navidrome multi-library mode: `auto`, `single`, `on`, or `off`. `auto` enables separated Albums / Playlists & Singles views when the configured IDs are valid and the server exposes multiple libraries. `single` filters the old UI to `single_library_ids` without content tabs. Requires Navidrome 0.65+ for correct filtered search. |
| `album_library_ids` | `[]` | Navidrome library IDs for full albums, discovered with `must ctl library` or `getMusicFolders`. Example: `[1]` |
| `singles_library_ids` | `[]` | Navidrome library IDs for playlists/singles. Filters track search in the Playlists & Singles view but does not filter `getPlaylists`. Example: `[2]` |
| `single_library_ids` | `[]` | Library IDs used by `multi_library = "single"`. Filters the old UI to these libraries without Albums / Playlists & Singles tabs. Example: `[1]` |

### Audio Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `[audio]` | | Audio output settings |
| `ssh_audio_server` | `""` | Audio server address for SSH forwarding (e.g., `tcp:localhost:4713`) |

## Scrobbling (Optional)

To enable scrobbling, you will need to configure at least one service:

**Last.fm**: Two options...
1. Build from source or `go install`:
   Requires your own Last.fm API account — free, easy sign-up at [last.fm](https://www.last.fm/api/account/create).
   Pass API key and shared secret as build flags:

   ```bash
   go build -ldflags "-s -w -X github.com/pdfrg/must/internal/api.LastFMAPIKey=YOUR_KEY -X github.com/pdfrg/must/internal/api.LastFMSharedSecret=YOUR_SECRET" -o must ./cmd/must
   ```
2. Download a pre-built binary with the API key and shared secret already built-in from the [releases page](https://github.com/pdfrg/must/releases).

For both methods (1) and (2): run `must --lastfm-auth`.
This will open your default browser to the Last.fm login page to authorize the app.
The session key will be automatically added to your must config file.
Session keys do not expire.

**Libre.fm**: Libre.fm exposes a Last.fm-compatible API, so the same client works with a different base URL. It is a good option alongside or instead of Last.fm.

1. Build from source or `go install` with your own Libre.fm API key and shared secret (get them at [libre.fm/api-keys.php](https://libre.fm/api-keys.php)):

   ```bash
   go build -ldflags "-s -w -X github.com/pdfrg/must/internal/api.LibreFMAPIKey=YOUR_KEY -X github.com/pdfrg/must/internal/api.LibreFMSharedSecret=YOUR_SECRET" -o must ./cmd/must
   ```

   Official release binaries have the credentials built in. You can also set `librefm.api_key` and `librefm.shared_secret` in the config file to override them.
2. Run `must --librefm-auth`. This opens your browser to authorize the app and saves the session key to your config, enabling Libre.fm scrobbling.

Libre.fm also supports per-user credentials, so no rebuild is needed:

```toml
[librefm]
enabled = true
api_key = "your-api-key"
shared_secret = "your-shared-secret"
session_key = "your-session-key"
```

When enabled, a `[lf]` indicator appears in the footer (e.g. `[fm][lf][lb]`).

**ListenBrainz**: Get a free token from https://listenbrainz.org/settings/

Set via config file:
```toml
listenbrainz_token = "your-token"
```

### Failed scrobbles

If a scrobble fails because of a network error, service outage, rate limit, or temporary server error, must saves it to `~/.cache/must/scrobbles/pending.json`. Pending scrobbles are retried at startup and before the next scrobble. During a drain, at most one failure per service is attempted so an offline endpoint does not stall the queue.

Permanent failures (invalid session key, invalid API key, invalid parameters, authentication errors) are logged but not queued; re-run `must --lastfm-auth` or `must --librefm-auth` to fix those. Entries older than 14 days are discarded because Last.fm will not accept older scrobbles, and the queue is capped at 1000 entries.

## Album Art Priority

1. Embedded cover art (from tags)
2. `cover.jpg` / `folder.jpg` / `front.jpg` / `artwork.jpg` in track's directory
3. Any `.jpg`/`.png` in track's directory
4. Parent directory art (multi-disc albums)
5. Online fallback (TheAudioDB) — cached after first fetch

## Artist Image Priority

1. Local `artist.jpg`/`artist.png` in the artist directory (`Artist/artist.jpg`)
2. Online fallback (TheAudioDB, Discogs, Wikipedia thumbnail)

## XDG Paths

| Component | Path |
|-----------|------|
| Config | `~/.config/must/config.toml` |
| Library DB | `~/.cache/must/library.db` |
| Scrobble cache | `~/.cache/must/scrobbles/` |
| Album art cache | `~/.cache/must/art/` |
| Saved playlists | `~/.cache/must/playlists/` |
| Session state | `~/.cache/must/state.json` |
| Log | `~/.local/state/must/must.log` |
| MPV socket | `$XDG_RUNTIME_DIR/mpv/must-socket` |
| IPC control socket | `$XDG_RUNTIME_DIR/must/ctl.sock` |

## Architecture

### SQLite Schema

```sql
CREATE TABLE tracks (
    id INTEGER PRIMARY KEY,
    path TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    artist TEXT NOT NULL,
    album TEXT NOT NULL,
    album_artist TEXT NOT NULL DEFAULT '',
    year INTEGER NOT NULL DEFAULT 0,
    genre TEXT NOT NULL DEFAULT '',
    track_num INTEGER NOT NULL DEFAULT 0,
    disc_num INTEGER NOT NULL DEFAULT 0,
    duration REAL NOT NULL DEFAULT 0,
    has_cover_art INTEGER NOT NULL DEFAULT 0,
    file_mod_time INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_tracks_artist ON tracks(artist);
CREATE INDEX idx_tracks_album_artist ON tracks(album_artist);
CREATE INDEX idx_tracks_album ON tracks(album);
CREATE INDEX idx_tracks_path ON tracks(path);

CREATE VIRTUAL TABLE tracks_fts USING fts5(
    title, artist, album, genre,
    content='tracks',
    content_rowid='id',
    tokenize='porter unicode61',
    prefix='2 3'
);
```

### Favorites

Press `f` on the playlist cursor track to toggle its favorite state,
shown as `⭐` in the playlist and now-playing title. Subsonic/Navidrome
tracks call the server `star`/`unstar` endpoints so favorites sync with
other clients (Feishin, etc.). Local-library favorites are stored in a
`favorites(path)` table in the SQLite library DB. Tracks under
`temp_dirs` and stream URLs cannot be favorited.

Press `ctrl+f` in the library browser (`l`) for a favorites-only view.
In the Albums content it keeps the artist/album/track panes filtered to
starred tracks. In the Playlists & Singles content it switches to a
two-pane artist → track view instead, so favorite singles are grouped
without inventing one-track albums. `ctrl+t` still switches
Local/Both/Subsonic sources inside the view, and text filter (`/`)
composes with it. Press `F` on any library track to star/unstar it; an
`F`-unstarred track stays visible (starless) until the view rebuilds, so
`F` again undoes a slip. `g` (genres/playlists) and leaving the view
rebuild from server/DB truth.

### Search Architecture

- **Advanced Search**: SQLite FTS5 with field-specific queries (`artist:radiohead year:1997`) and BM25 weighted ranking (artist=20, title=10, album=5, genre=1)
- **Year Range**: `year:1995-2000` or `year:1997` — combined with FTS query for date-filtered search
- **Browse Filtering**: Fuzzy matching via bubbles list for real-time filtering
- **Porter stemmer**: "correction" matches "corrected"
- **Prefix queries**: `rad*` matches "radio", "radiohead"
- **Fallback**: SQL LIKE for patterns FTS5 can't handle

### Subsonic Search

When configured, Subsonic search is available through IPC commands and the search modal:

#### Why split Navidrome libraries?

Navidrome can expose multiple libraries, each backed by a separate folder.
A common setup is one library for full albums and another for singles, EPs,
loose tracks, and playlist fodder. This keeps the album side clean in Navidrome
— one-track releases don't pad album grids or artist album counts — while the
same server still manages and plays everything.

The Subsonic API normally merges those libraries into one flat catalog, so that
separation disappears in clients. must's `multi_library` support maps library
IDs to roles: the **Albums** view and album search stay scoped to the album
library, while **Playlists & Singles** covers playlists and track search in the
singles library. You get one app and one queue for both, but searching albums
doesn't return a pile of singles, and your album browsing stays clean.

If you only have one Navidrome library — or prefer the original merged/old UI —
you don't need to configure anything. `multi_library = "off"` keeps the merged
catalog; `"single"` filters the old UI to one library without content tabs.
Navidrome 0.65+ is recommended for correct library-scoped `search3` results.

- **IPC `find`/`play`**: Use `subsonic:artist:<q>`, `subsonic:album:<q>`, `subsonic:song:<q>` (alias `track`/`title`), `subsonic:genre:<q>`, or `subsonic:year:<y>` for field-specific remote search. Plain `subsonic:<q>` does a combined artist/album/song search. For exact, ambiguity-free playback use `subsonic:songid:<id>` (single track via `getSong`) or `subsonic:albumid:<id>` (full album via `getAlbum`).
- **Server name alias**: The config `server_name` value can be used as a prefix instead of `subsonic`. Example: with `server_name = "Navidrome"`, use `navidrome:radiohead` — it normalizes to `subsonic:radiohead`.
- **Search modal**: Three source modes cycled via `Ctrl+t`: Local only (`Ctrl+l`), Subsonic only (`Ctrl+s`), or Both combined. Searches artists, albums, tracks, and playlists — use `playlist:<q>` for a playlist-targeted search, or plain text to match playlist names alongside other results.
- **Multi-library views**: When Navidrome exposes multiple libraries and `album_library_ids` / `singles_library_ids` are configured, both the search modal and library browser show `Albums` and `Playlists & Singles` content tabs. Switch them with `alt+a` / `alt+p`; the Local/Both/Subsonic source controls still work inside each content. Run `must ctl library` to discover library IDs and see whether separation is active. Navidrome 0.65+ is recommended for correct library-scoped `search3` artist results.
- **Auto-discovery**: With `multi_library = "auto"`, if Navidrome exposes more than one library and no IDs are configured, must opens a one-time setup dialog. Use `a` to assign a library to Albums, `p` for Playlists & Singles, `s` for a single-library setup, `i` to ignore, and `enter` to save. `d` disables future prompts; `esc` skips setup for the current session. If you choose a single library, the old UI is used without Albums / Playlists & Singles tabs, and remote album/artist/track search is filtered to that library.
- **Playlist filtering/search**: In Playlists & Singles, filtering matches playlist names and also searches tracks in the singles library. Matching tracks appear under a synthetic `Search results (N)` row. Playlist track rows show `Artist - Title` and playlist position. Navidrome 0.65+ is recommended for correct library-scoped `search3` results.
- **Playlists in the TUI**: Local `.m3u`/`.m3u8` playlists from the playlists directory and Subsonic playlists can be browsed (library browser `l`; without multi-library separation press `g` to cycle artists → genres → playlists) or searched (`/`). With separation active, use `alt+p` for `Playlists & Singles`. Press `enter` to play, `e` to enqueue, `E` to enqueue next.
- **Result display**: Remote results are tagged with the configured `server_badge` (e.g., `[S] Artist: Radiohead (9 albums)`). Use result numbers from `must find` to play remote tracks.
- **Streaming**: Playing a Subsonic result streams the audio from the remote server via MPV.

## Omarchy & amla

must reads `~/.config/omarchy/current/theme/colors.toml` and live-reloads on
theme switches — no configuration needed. For keybinds, floating-window rules,
launcher entry, and the [amla](https://github.com/pdfrg/amla) music launcher
popup (`SUPER + M` searching your must catalog and dispatching play / enqueue /
play-next / shuffle to the running instance), see the
[Omarchy Integration section in README.md](README.md#omarchy-integration).

amla dispatches via the IPC commands above (`play`, `playshuffle`, `enqueue`,
`enqueue-next`) with field-scoped resolvers (`artist:`, `album:`, `genre:`,
`year:`, `subsonic:…`, `subsonic:songid:`/`subsonic:albumid:`). No must-side
setup beyond a running instance and, for remote catalog, the `[subsonic]`
config.

### Audio Info Properties

Queried from MPV at playback time (shown in now-playing view):

| Property | Example |
|----------|---------|
| Codec | flac, mp3, aac |
| Bitrate | 1411 kbps |
| Sample Rate | 44100 Hz |
| Channels | 2 |
| Bit Depth | 16 (lossless only) |
