# Subsonic library separation plan

Status: **phase 1 implemented, including auto-discovery setup and playlist filtering/search**.
Scope: must TUI and Subsonic client. No local DB schema changes.
Target: **Navidrome >= 0.65** for the separated experience. Older servers keep
working, but filtered `search3` results may include cross-library artists.

## 1. Problem

must currently treats a Subsonic/Navidrome server as one flat catalog. Navidrome
can expose multiple libraries to the same user:

- `Music` — full albums (`albums2`)
- `Playlists` — downloaded singles and playlist files

must already receives all of them because its Subsonic calls never send
`musicFolderId`. The result is that a one-track single in the playlist library
appears as an album in must’s Subsonic album search/browser, mixed with the real
full-album library.

The user wants:

- full albums from the **Music** library to behave exactly as they do now;
- playlists and singles from the **Playlists** library to be browsable
  separately;
- no must-specific Navidrome user;
- no pseudo album tags such as `[Singles]` or `[Playlist Name]`;
- no dependence on the in-development Navidrome API v1 for the first version.

## 2. Verified Subsonic behavior in Navidrome 0.65

Navidrome’s Subsonic API **does** support library filtering. `getMusicFolders`
returns the user’s libraries, and these endpoints accept one or more
`musicFolderId` parameters:

- `search3`
- `getArtists`
- `getAlbumList2`
- `getSongsByGenre`
- `getStarred2`
- `getIndexes` / `getArtists` variants

Navidrome validates that the requested IDs are accessible to the user and
returns only those libraries when no ID is supplied (“all accessible”), or the
specified libraries when IDs are supplied.

Important exceptions:

- `getPlaylists` is not library-scoped. Playlists are library-agnostic and may
  contain tracks from several libraries. That is desirable here.
- `getPlaylist` returns the playlist’s tracks regardless of `musicFolderId`,
  subject to the user’s access.
- `getArtist` takes only an artist ID and **does not accept
  `musicFolderId`**. See §6 for the consequence and mitigation.
- `getGenres` has no library parameter in the common Subsonic API. The genre
  list may therefore include genres that exist only in the singles library.
  Filtering happens later when albums/songs are requested.

### 2.1 What changed in 0.65

Navidrome 0.65 keeps the same `getMusicFolders` + `musicFolderId` mechanism, but
it contains fixes that directly improve this plan:

- `search3` with `musicFolderId` now scopes artist searches correctly, so it no
  longer returns artists that exist only in another library (`#6415`).
- Artist song and album counts in library-scoped searches are no longer summed
  across all libraries (`#6434`).
- `search3` no longer returns short pages of artists for users who cannot see
  every library (`#6542`).

These fixes are why phase 1 targets Navidrome >= 0.65. We should document that
requirement rather than add a runtime version gate. `getMusicFolders` is still
safe on older servers.

Other 0.65 findings:

- `getMusicFolders` returns library IDs as **JSON numbers** (`int32`), not
  strings. See §5 for the correction.
- `getArtists` and `getIndexes` currently ignore errors from invalid
  `musicFolderId` values and fall back to all accessible libraries. Must must
  validate configured IDs client-side; do not rely on the server to reject them
  for these endpoints.
- `getArtist`, `getGenres`, `getPlaylists`, and `getPlaylist` are still not
  `musicFolderId`-scoped.
- Navidrome API v1 exists in 0.65 but is behind `DevAPIv1` (default `false`) and
  is still documented as not ready for implementation. Keep it out of phase 1.

### 2.2 Breaking changes that do not change this plan

- Navidrome 0.64 re-encoded internal entity IDs. must already has
  `internal/navidrome/id.go` to heal cached pre-0.64 IDs.
- 0.65’s new default album Persistent ID applies to **new** libraries only.
  Existing libraries keep their old grouping and album IDs.
- 0.65 adds per-library Persistent ID settings. Changing one triggers a full
  rescan and can change album IDs, so the album-ID index must be invalidated on
  rescan/config changes.
- Last.fm agent defaults, Recently Added ordering, and `setRating` range changes
  do not affect this feature.

Do not use Navidrome API v1 in phase 1. Keep the remote catalog behind the
existing Subsonic client so v1 can replace the internals later.

## 3. Chosen UX model

Use **two orthogonal dimensions**, not four source modes:

```text
Content:  Albums | Playlists & Singles
Source:   Local | Both | Subsonic
```

Rationale:

- “Albums vs playlists/singles” is a content distinction.
- “Local vs remote vs both” is a source distinction.
- `subsonic_albums` / `subsonic_singles` as peer modes would multiply states and
  make the existing `ctrl+t` source cycle confusing.
- The same two-axis model works in both the library browser and the search
  modal.

### 3.1 Activation model

The content axis is only shown when multi-library separation is active. This
keeps the current UI for single-library, local-only, and opted-out setups.

| State | UI |
|---|---|
| No Subsonic client | Current UI, unchanged |
| `multi_library = "off"` | Current merged remote UI |
| `multi_library = "single"` | Old UI, filtered to `single_library_ids` |
| `auto`, fewer than two accessible libraries | Current UI; no separation |
| `auto`, multiple libraries, but IDs missing/invalid | Current UI + visible hint/status |
| `auto`, multiple libraries, IDs valid | Content tabs active |
| `on`, IDs configured but invalid | Content tabs active, remote panes show a clear error |

`auto` is the default. In `auto`, must fetches `getMusicFolders` early and only
activates the tabs when Navidrome exposes at least two accessible libraries and
both configured IDs validate. `on` forces the separated views when IDs are
configured and surfaces configuration errors instead of falling back. `off`
ignores the IDs and preserves current behavior.

If `getMusicFolders` fails:

- `auto`: keep the current UI and show a visible status/error; do not issue
  filtered requests.
- `on`: show the separated UI with an explicit “library discovery failed”
  error; do not silently use merged results.

### 3.2 Labels

- Top-level content tab: `Albums` and `Playlists & Singles`.
  - Use `Playlists` as the short label on narrow layouts.
- Source bar stays `Local  Both  Subsonic`.
- In the playlists tab, “Subsonic” means “server playlists/singles”, not “full
  albums”.

### 3.3 Keyboard bindings

Keep `ctrl+t` as the source cycle and keep `ctrl+l` / `ctrl+s` for Local /
Subsonic. Add:

- `alt+a` — switch to Albums content.
- `alt+p` — switch to Playlists & Singles content.

`alt+a` / `alt+p` are free in both modals and are mnemonic. Avoid `ctrl+p`; it
currently means cursor-up in search. In the library modal:

- Albums content: `g` cycles artists/genres only.
- Playlists & Singles content: `g` is not used and is removed from the help line.

The help text and render tests must be updated together.

### 3.4 Persistence

Store content kind in the modal structs, not duplicated in `Model`. Add accessor
methods so the parent can choose the right Subsonic library IDs when issuing
commands. The parent also owns the detected `getMusicFolders` state and tells
the modals whether separation is active.

## 4. Configuration

Add to `[subsonic]`:

```toml
[subsonic]
# Existing settings...
# auto | on | off
multi_library = "auto"
# Navidrome library IDs from getMusicFolders. Empty = legacy unfiltered behavior.
album_library_ids = [1]
singles_library_ids = [2]
# Used only by multi_library = "single".
single_library_ids = [1]
```

Notes:

- Library IDs are **integers**, matching Navidrome’s `getMusicFolders` response
  and the Subsonic API schema. They are not Subsonic entity IDs.
- Use IDs, not names: names can change and are not unique enough to rely on.
- Empty arrays mean “do not filter” for backward compatibility.
- Validate configured IDs against `getMusicFolders` client-side. Do not rely on
  the server to reject invalid IDs for `getArtists` / `getIndexes`.
- If an ID is configured but not present in `getMusicFolders`, show a visible
  error/status. In `auto`, keep the current merged UI and indicate that
  separation is inactive. In `on`, leave the relevant remote pane empty.
- `album_library_ids` controls the Albums content.
- `singles_library_ids` controls track search in the Playlists & Singles
  content and the optional standalone singles browser. It does **not** filter
  `getPlaylists`/`getPlaylist`.

Add a discovery aid to `must ctl library`:

```text
Subsonic: Navidrome [N] — Connected
  Server: http://navidrome.local:4533
  Libraries:
    1  Music
    2  Playlists
  Configured album libraries:   1 (Music)
  Configured singles libraries: 2 (Playlists)
  Multi-library mode: auto (active)
```

When must has no IDs configured but the server exposes multiple libraries, show
a one-time TUI hint and the same details in `must ctl library`:

```text
Subsonic: 2 libraries found (Music, Playlists).
Set album_library_ids and singles_library_ids to separate them.
```

Do not auto-map by library name. The same IDs can be discovered directly with
`getMusicFolders`; no must-specific Navidrome user is needed.

## 5. Subsonic client changes

### New types

```go
type MusicFolder struct {
    ID   int    `json:"id"`
    Name string `json:"name"`
}
```

`getMusicFolders` returns IDs as JSON numbers. Do not model them as strings.

### New call

```go
func (c *SubsonicClient) GetMusicFolders() ([]MusicFolder, error)
```

### Filtered variants

Avoid changing every existing call site at once. Add filtered variants and keep
the current methods as thin wrappers with `nil` IDs:

```go
func (c *SubsonicClient) Search3Filtered(
    query string, artistCount, albumCount, songCount int, musicFolderIDs []int,
) (*SearchResult3, error)

func (c *SubsonicClient) GetArtistsFiltered(musicFolderIDs []int) (*ArtistsID3, error)

func (c *SubsonicClient) GetAlbumList2Filtered(
    listType string, fromYear, toYear, size int, genre string, musicFolderIDs []int,
) ([]AlbumID3, error)

func (c *SubsonicClient) GetSongsByGenreFiltered(
    genre string, count int, musicFolderIDs []int,
) ([]Child, error)

func (c *SubsonicClient) GetStarred2Filtered(musicFolderIDs []int) ([]Child, error)
```

Helper:

```go
func applyMusicFolderIDs(params url.Values, ids []int) {
    for _, id := range ids {
        params.Add("musicFolderId", strconv.Itoa(id))
    }
}
```

Do **not** add `musicFolderId` to:

- `getPlaylists`
- `getPlaylist`
- `getAlbum` / `getSong` by ID
- `getArtist` (it does not support it)

### Album-list pagination

`getArtist` cannot be filtered, so the Albums content needs a set of album IDs
that belong to the configured album libraries. Add a paginated album-list call:

```go
func (c *SubsonicClient) GetAlbumList2PageFiltered(
    listType string, offset, size int, musicFolderIDs []int,
) ([]AlbumID3, error)
```

Use `type=alphabeticalByName`, `size=500` (Navidrome’s maximum), and page until
fewer than `size` albums return. Cache the resulting ID set for a short TTL or
until the user requests a rescan/refresh. This is the robust way to filter
`getArtist` output without a separate user. See §6.

### Validation and empty libraries

- Validate configured IDs against `GetMusicFolders` before issuing filtered
  requests. `GetArtists`/`GetIndexes` on Navidrome silently fall back to all
  accessible libraries when given an invalid ID.
- Navidrome can return Subsonic error code 70 for `getArtists` on an empty but
  valid library. Treat that as an empty result, not a fatal separation error.

## 6. `getArtist` limitation and mitigation

Navidrome’s `getArtist` ignores `musicFolderId`; it returns every album for that
artist that the user can access. If must filters the artist list to the album
library but then expands the artist with `getArtist`, the album pane can still
contain singles-library albums. This is unchanged in 0.65.

Recommended mitigation, in priority order:

1. **Album-ID index (preferred).** Build a cached set of album IDs in
   `album_library_ids` using paginated `getAlbumList2` (§5). After
   `getArtist`, keep only albums whose ID is in that set.
   - Exact, works for one-track albums, EPs, and multi-track singles.
   - Cost is bounded and paid once per refresh, not per artist.
   - Invalidate on manual rescan (`R` / `ctl rescan`), on multi-library
     config changes, and when `getScanStatus` reports a completed scan or a
     changed `lastScan` while the library or search modal is open.
   - Use a short TTL (10 minutes) as a backstop because 0.65 per-library
     Persistent ID changes can trigger a full rescan and regroup albums.
2. If the index cannot be built, show an explicit “album library index
   unavailable” status and do not pretend the unfiltered list is separated.
3. Do not use `SongCount <= 1` as the primary filter. It hides legitimate
   one-track albums and fails for EPs/multi-track singles. It may be a last-ditch
   fallback only.

The artist list itself is correctly filtered through `GetArtistsFiltered` on
Navidrome >= 0.65. The album-ID index is only for post-filtering `getArtist`
results.

### Genres

`getGenres` may list genres that only exist in the singles library. Two options:

- Accept the extra genre names; selecting one will call
  `GetAlbumList2Filtered("byGenre", ..., album_library_ids)` and return the
  correct (possibly empty) album set.
- Later, derive the genre list from the album-ID index or Navidrome API v1.

Do not add a client-side full-library genre scan in phase 1.

## 7. TUI behavior

### 7.1 Activation and hints

The parent model fetches `getMusicFolders` early when Subsonic is enabled,
caches the result for the session, and computes whether separation is active.

- Tabs are visible only when separation is active.
- When Navidrome exposes multiple libraries but must has no valid IDs, show the
  one-time hint from §4.
- When `multi_library = "off"`, do not fetch folders for activation and do not
  show tabs.
- When only one accessible library exists, keep the current UI even if IDs are
  configured.

### 7.2 Search modal

Add:

```go
type ContentKind int

const (
    ContentAlbums ContentKind = iota
    ContentPlaylists
)
```

Place it in a shared modal file so Search and Library use the same type.

Search state gets:

- `content ContentKind`
- `SetContent`, `Content`, `cycleContent`
- stale-response protection: include the content kind or a request generation in
  `subsonicSearchResultsMsg`; ignore results that arrive after a content switch.

Render one content+source line when separation is active:

```text
[Albums]  Playlists & Singles            [Local]  Both  [Subsonic]
```

The active content tab uses brackets, matching the existing source bar. On
narrow layouts, shorten `Playlists & Singles` to `Playlists` rather than adding
another bar.

Quick mockups:

```text
Search: /radiohead_
[Albums]  Playlists & Singles            [Local]  Both  [Subsonic]
▸ Album: Radiohead — OK Computer (1997)
  Artist: Radiohead (12 albums)
```

```text
Search: /karma
Albums  [Playlists & Singles]            Local  [Both]  Subsonic
▸ Playlist: 90s Mix (42 tracks)
  [S] Karma Police — OK Computer — Radiohead   4:21
```

When separation is inactive, Search keeps the current layout:

```text
Search: /radiohead_
Local  [Both]  Subsonic
▸ Album: Radiohead — OK Computer (1997)
```

#### Albums content

Local search stays exactly as today (`localSearch`).

Remote search uses `Search3Filtered(..., album_library_ids)` and keeps the
current result types: artists, albums, tracks.

#### Playlists & Singles content

Local search uses the existing local saved-playlist entries only
(`~/.cache/must/playlists`). There are no local singles.

Remote search:

- `getPlaylists` (unfiltered), client-side name match;
- optional `Search3Filtered(..., singles_library_ids)` with
  `artistCount=0, albumCount=0, songCount=50`, rendered as **tracks only**.

Do not render album rows for the singles library in this content. A downloaded
single is a track/playlist entry, not an album result, even though Navidrome
internally groups it into a one-track album.

Field queries:

- `playlist:<q>`: local + remote playlist name matching.
- `title:` / plain text: track search in `singles_library_ids`, plus playlist
  names.
- `artist:` / `album:`: either run the same track-only search and omit album
  rows, or defer field support in this content. Recommend track-only for
  consistency.

### 7.3 Library modal

Add the same content kind. Keep `BrowseMode` for the Albums content:

- `ContentAlbums`: existing `BrowseArtists` and `BrowseGenres` modes.
- `ContentPlaylists`: `BrowsePlaylists` mode.

Top bar when separation is active:

```text
[Albums]  Playlists & Singles            [artists] (/-f filter)
[Local]  Both  [Subsonic]
```

Quick mockups:

```text
[Albums]  Playlists & Singles            [artists] (/-f filter)
Local  [Both]  Subsonic
  Artist                │ Album                 │ Track
▸ Radiohead             │ OK Computer           │ Karma Police
  Radiohead             │ In Rainbows           │ 15 Step
```

```text
Albums  [Playlists & Singles]            (/-f filter)
Local  [Both]  Subsonic
  Playlist              │ Track
▸ 90s Mix               │ Karma Police — Radiohead
  Downloaded Singles    │ Creep — Radiohead
```

When separation is inactive, Library keeps the current layout:

```text
[artists] (/-f filter)
Local  [Both]  Subsonic
  Artist                │ Album                 │ Track
▸ Radiohead             │ OK Computer           │ Karma Police
```

Behavior:

- Switching content clears pending Subsonic fetch IDs and stale caches that
  belong to the other content, then reloads the visible pane.
- Albums content:
  - local artists/genres/albums unchanged;
  - remote `GetArtistsFiltered(album_library_ids)`;
  - remote artist expansion uses `GetArtist` + album-ID post-filter;
  - remote genre expansion uses `GetAlbumList2Filtered("byGenre", ...,
    album_library_ids)`;
  - remote favorites use `GetStarred2Filtered(album_library_ids)`.
- Playlists content:
  - local playlists unchanged;
  - remote `GetPlaylists` (unfiltered) and `GetPlaylist` (unfiltered);
  - no remote artist/genre/album panes.

In Albums content, `g` cycles artists/genres only. In Playlists content, `g` is
not used. Keep `ctrl+t` / `ctrl+l` / `ctrl+s` working inside each content kind.
The existing merge/caching logic can largely remain; it just needs to be fed
filtered remote data.

### 7.4 Explore / random albums

Full-album Explore should use `GetAlbumList2Filtered("random", ..., size,
album_library_ids)` so single albums are not selected as “random album”.

Playlists content Explore is out of scope in phase 1. Temp-dir Explore is local
and unchanged.

### 7.5 Favorites

When Subsonic favorites are fetched:

- Albums content: `GetStarred2Filtered(album_library_ids)`.
- Playlists & Singles content: `GetStarred2Filtered(singles_library_ids)` and
  render favorites as a two-pane artist → track view, grouped by artist with
  no synthetic album level. Do not mix both libraries silently.

`GetStarred2` in must currently decodes only songs. Phase 1 favorites filtering
therefore remains track-only unless the response type is expanded.

This can be phase 1.5 if it complicates the initial content switch.

### 7.6 CLI / IPC

Preserve existing `find` / `play` / `subsonic:*` behavior in phase 1. They are
not modal-scoped, and changing them silently would be a compatibility break.
`must ctl library` should expose the detected libraries, configured IDs/names,
and the `multi_library` mode.

Future addition, only if requested:

- `subsonic:album:` uses album library IDs;
- `subsonic:playlist:` stays unfiltered;
- `subsonic:single:` uses singles library IDs.

Until then, document that the TUI two-axis view is the separated experience;
IPC remains the merged remote catalog.

## 8. Implementation plan by file

### 8.1 `internal/config/config.go`

Add:

```go
MultiLibrary      string `toml:"multi_library" ...`
AlbumLibraryIDs   []int  `toml:"album_library_ids" ...`
SinglesLibraryIDs []int  `toml:"singles_library_ids" ...`
```

to `SubsonicConfig`.

- Default `MultiLibrary` to `"auto"`.
- Keep ID slices empty by default.
- Normalize the mode to `auto`/`on`/`off`; invalid values fall back to `auto`
  with a warning.
- Empty ID slices mean legacy unfiltered behavior.

### 8.2 `internal/api/subsonic.go`

- Add `MusicFolder` with numeric ID.
- Add `GetMusicFolders`.
- Add filtered variants + `applyMusicFolderIDs`.
- Add paginated `GetAlbumList2PageFiltered`.
- Treat error code 70 from filtered `getArtists` as an empty library.
- Add tests with an `httptest` server that asserts repeated `musicFolderId`
  query parameters, numeric JSON IDs, and no filtering when IDs are empty.

### 8.3 `internal/tui/modals/`

- New shared `content.go` with `ContentKind`, labels, and activation helpers.
- `search.go`: content state, one-line content+source render, content-aware
  `executeSearch`, content-aware `AddSubsonicResults`, stale-response guard.
- `library.go`: content state, top bar, content transitions, cache clearing,
  content-aware source filtering and remote album filtering.
- Keep render/help tests updated, including the no-separation layout.

### 8.4 `internal/tui/commands.go`

Add filtered command variants and pass library IDs:

- `subsonicMusicFoldersCmd(client)`
- `subsonicSearchCmd(client, query, content, albumIDs, singlesIDs)`
- `subsonicArtistsCmd(client, albumIDs)`
- `subsonicGenresCmd` (unchanged; genres unfiltered)
- `subsonicGenreAlbumsCmd(client, genre, albumIDs)`
- `subsonicStarredCmd(client, libraryIDs)`
- a helper/cache for the album-ID index used by `subsonicArtistAlbumsCmd`

Do not filter `subsonicPlaylistsCmd` / `subsonicPlaylistTracksCmd`.

### 8.5 `internal/tui/update.go` and model state

- Fetch `getMusicFolders` early when Subsonic is enabled and cache the result
  plus error for the session.
- Compute separation activation from `multi_library`, configured IDs, and the
  detected libraries.
- Pass the current content kind when handling `SearchDebounceMsg`.
- Pass the current content kind when issuing library fetch commands.
- Ignore Subsonic results whose content kind no longer matches.
- On content switch, clear pending IDs and issue the appropriate reload.
- Show the one-time multi-library hint when applicable.

### 8.6 `internal/tui/commands.go` / `update_ctl.go` / `explore.go` / `favorite.go`

- Random full album: filtered album IDs.
- Favorites: filtered IDs by content.
- `ctlLibrary`: show server libraries, configured IDs/names, and the
  `multi_library` mode.
- Keep existing merged behavior when no IDs are configured or mode is `off`.

### 8.7 Documentation

Update:

- `README.md` — feature description.
- `DOCUMENTATION.md` — `[subsonic]` config table and keybindings.
- Help modal text.
- Any search architecture notes that describe source modes.

## 9. Backward compatibility and failure behavior

- `multi_library = "auto"` with empty ID lists reproduces today’s merged
  behavior exactly.
- `multi_library = "off"` ignores configured IDs and keeps merged behavior.
- Configuring one ID pair changes only the modal views that use it.
- Tabs are hidden unless separation is active.
- If `getMusicFolders` fails, report the error; do not silently use merged
  results for an active `on` configuration. In `auto`, keep the current UI and
  show the failure.
- If a configured ID is not returned by `getMusicFolders`, show a clear status.
  In `auto`, separation stays inactive; in `on`, filtered panes stay empty until
  fixed.
- If an artist expansion uses a stale album-ID index, refresh it on the next
  explicit refresh or after the TTL.
- Existing local DB, playlists, IPC, and scrobbling paths are untouched.
- No schema migration, no cache-format migration.

## 10. Testing

### API

- `GetMusicFolders` parses numeric JSON IDs.
- Filtered methods send `musicFolderId` once per ID.
- Empty ID slices omit the parameter.
- `GetAlbumList2PageFiltered` paginates offsets correctly and stops on a short
  page.
- Filtered `getArtists` maps error code 70 to an empty result.
- Existing unfiltered methods behave unchanged.

### Config and activation

- `auto` + no IDs → current UI, no tabs.
- `auto` + one accessible library → current UI, no tabs.
- `auto` + multiple libraries + invalid IDs → current UI + hint/error.
- `auto` + multiple libraries + valid IDs → tabs active.
- `on` + invalid IDs → tabs active + visible error.
- `off` + IDs → current merged UI.
- `getMusicFolders` failure is surfaced, not silently ignored.

### TUI modals

- Content switch changes the rendered content+source line and source behavior.
- Search Albums content calls remote search with album IDs.
- Search Playlists content renders playlists and tracks, never album rows from
  the singles library.
- Library Albums content filters remote artist/album lists; `getArtist` results
  are post-filtered by the album-ID index.
- Library Playlists content uses unfiltered `getPlaylists`.
- Stale Subsonic results for the previous content kind are ignored.
- Source cycle Local/Both/Subsonic still works in both content kinds.
- `alt+a` / `alt+p` and `ctrl+t`/Local/Subsonic help text remains accurate.
- Narrow layout uses the short `Playlists` label without adding a third bar.

### Regression

- No config → current behavior unchanged.
- `multi_library = "off"` → current behavior unchanged.
- Local-only search/library still works with no Subsonic client.
- Existing Subsonic search, playlists, album art, scrobbling, and favorites
  tests pass.
- `go test ./...`, `go build ./...`, `go vet ./...`, and
  `golangci-lint run ./...`.

## 11. Phasing

### Phase 1 — minimum separated experience

1. Config fields (`multi_library`, `album_library_ids`,
   `singles_library_ids`) + `getMusicFolders` + activation logic.
2. Filtered Subsonic client methods and album-ID pagination.
3. Search content kind: Albums vs Playlists & Singles.
4. Library content kind: Albums vs Playlists.
5. Album-ID index for `getArtist` post-filtering.
6. `must ctl library` shows detected libraries, configured IDs/names, and mode.
7. One-time hint when Navidrome has multiple libraries but must is unconfigured.

### Post-phase-1 additions

- Zero-config Navidrome library setup prompt with heuristic prefill and explicit confirmation.
- Playlist track rows show `Artist - Title` and playlist position.
- Playlist filtering also searches the singles library via filtered `search3` and exposes a synthetic `Search results (N)` row. No playlist-content parsing.

### Phase 1.5 — polish

- Favorites filtering per content.
- Random album filtering per content.
- ~~Album-ID index refresh via TTL plus rescan/scan-status detection.~~
  Implemented: the index is invalidated on explicit rescan (`R` / `ctl
  rescan`), on multi-library config changes, and when `getScanStatus`
  reports a completed scan or a changed `lastScan` while a library/search
  modal is open.
- Better status/error messages for missing library IDs.
- ~~Consider grouping favorite tracks by content in the Playlists view.~~
  Implemented: favorites use a two-pane artist → track layout in the
  Playlists & Singles content, with no synthetic album level.

### Phase 2 — optional

- Standalone “Singles” browser (flat track list) once a reliable track-list
  endpoint exists.
- Navidrome API v1 adapter behind the same content model.
- IPC/CLI library-aware prefixes if requested.

## 12. Resolved decisions and remaining open questions

Resolved:

1. Content switches use `alt+a` / `alt+p`.
2. Library IDs are `int`, not strings.
3. Add `multi_library = "auto" | "single" | "on" | "off"`, default `auto`.
   `single` filters the old UI to `single_library_ids` without content tabs.
4. Tabs are visible only when Navidrome exposes multiple libraries and the
   configured IDs are valid.
5. Content tabs and the source bar share one line; narrow layouts shorten
   labels.
6. Show a one-time hint plus `must ctl library` output when Navidrome has
   multiple libraries but must is unconfigured.
7. Target Navidrome >= 0.65 for separated mode; document the requirement rather
   than adding a runtime version gate.
8. Keep IPC/CLI merged in phase 1.

Remaining:

1. Exact album-ID index TTL. Recommendation: 10 minutes plus invalidation on
   explicit refresh/rescan.
2. Whether Playlists content should include a flat “All singles” pane in phase
   1. Recommendation: no; playlists expose the singles, and a flat all-tracks
   view needs a reliable endpoint.
3. Whether `getGenres` should be left unfiltered or later derived from the
   album-ID index. Recommendation: leave unfiltered in phase 1; filter at
   album/song request time.
4. Whether IPC `subsonic:` should remain merged forever or gain content-aware
   prefixes later. Recommendation: preserve current behavior in phase 1.
5. ~~Whether to add `getScanStatus` in phase 1.5 to invalidate the album-ID index
   automatically after scans.~~ Resolved: implemented in phase 1.5.

## 13. Release note

Use this wording in release notes / commit notes when this lands:

> **Why split libraries?** Keep full albums in one Navidrome library and singles,
> EPs, and loose tracks in another: album browsing stays clean, while the same
> server still manages and plays everything. The Subsonic API normally merges
> those libraries into one flat catalog. Must mirrors the split instead — album
> browsing and search stay scoped to your album library, while singles and
> playlists get their own **Playlists & Singles** view. One app, one queue, both
> collections, without singles cluttering your album library.
>
> Navidrome users: upgrading to **Navidrome 0.65 or newer is recommended** if you
> want to use must's multi-library features. Navidrome 0.65 fixes library-scoped
> `search3` artist results and artist counts. Must now detects multiple Navidrome
> libraries and offers a one-time setup dialog for an Albums / Playlists &
> Singles split or a single-library setup. You can also configure
> `[subsonic].album_library_ids`, `singles_library_ids`, or
> `single_library_ids` manually after running `must ctl library`.

## 14. Non-goals

- No Navidrome user segregation.
- No tag rewriting or pseudo album names.
- No local scanner/DB changes in phase 1.
- No dependency on unreleased Navidrome API v1.
- No attempt to hide one-track albums with `SongCount <= 1` as the primary
  mechanism.
