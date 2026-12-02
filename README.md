# DQM: Synth

Search the monsters of *Dragon Quest Monsters: The Dark Prince* and *Dragon
Quest Monsters: The Withered World* and see every way to synthesize them as an
interactive graph.

DQM: Synth ships as a single static binary. The web UI, a fallback copy of the
monster data and the TLS root certificates are all embedded, so the binary is
the only thing you deploy.

## What it does

* Covers both games. Pick one in the header; the choice is remembered, and
  links include the game (`#/withered-world/monster/641404`).
  The Withered World is marked **beta**: game8 is still publishing its
  monsters, recipes and scouting spots, so the UI labels it and explains
  that some data is missing.
* Pulls the latest synthesis data from game8 on a schedule (every 12 hours by
  default) and keeps serving the last good copy if game8 is down or returns
  something broken.
* Search by name with keyboard-driven typeahead (press `/` to focus it), or
  browse by rank and family.
* Shows each monster's synthesis tree. Every way to make a monster is its own
  colored tag, and the parents that feed a tag are needed together, so
  alternative recipes are easy to tell apart:
  * **Family synthesis** (cyan): any monster from each named family. In The
    Withered World a slot can also require a rank, such as "any F-rank
    Undead".
  * **Special synthesis** (gold): specific monsters
  * **4-way synthesis** (magenta): four specific monsters (The Dark Prince
    only)
* Tap a dashed node to show its own recipes, and keep going until you reach
  monsters you can scout. Double-tap an expanded monster to hide its recipes
  again. Tap a family to list its members, or a recipe tag to
  highlight that branch.
* The detail panel lists where to scout the monster, every recipe, and every
  recipe that uses it as a parent.
* **Track** any number of monsters to get a step-by-step checklist for each.
  The plan breaks a monster down to the base monsters you need to gather,
  shows which syntheses you can do next, and advances as you tap each one
  (identical steps are grouped, with pips for how many you've made). Each
  step lets you switch recipes or scout/hatch that monster instead, and a
  switch stops the breakdown at anything you can scout, which keeps plans for
  top-rank monsters manageable. Tracking is saved in your browser, separately
  for each game (`dqm-synth:<game>:tracking` in `localStorage`; tracking saved
  before games could be chosen moves to The Dark Prince).

## Quick start

Requires Go 1.26+, [Task](https://taskfile.dev), and Node 20+ (only for the
UI tests).

```sh
task build        # static binary at bin/dqm-synth
task run          # serve on http://localhost:8080
task run -- -addr :9000 -offline
```

### Docker

```sh
task docker:build   # FROM scratch image, about 9 MB
task docker:run
```

The image runs as an unprivileged user and defines a `HEALTHCHECK` that uses
the binary's own `-healthcheck` mode, since scratch has no shell or curl.

Prebuilt images for `linux/amd64` and `linux/arm64` are published to the
GitHub Container Registry:

```sh
docker run --rm -p 8080:8080 ghcr.io/fizzygalacticus/dqm-synth:latest
```

## Continuous integration

`.github/workflows/ci.yml` runs on every push to `master`, on `v*` tags, and on
pull requests:

1. **Lint and test:** golangci-lint, a syntax check of the UI scripts, all Go
   and JavaScript tests, and a check that the binary is statically linked.
2. **Container image:** builds for amd64 and arm64 and pushes to
   `ghcr.io/fizzygalacticus/dqm-synth`. Pull requests build the image without
   pushing it.

| Trigger | Image tags |
| --- | --- |
| Push to `master` | `latest`, `master`, `sha-<commit>` |
| Tag `v1.2.3` | `1.2.3`, `1.2`, `sha-<commit>` |

The workflow authenticates with the built-in `GITHUB_TOKEN`, so no secrets
need to be configured. New GHCR packages are private by default; to allow
anonymous `docker pull`, set the package's visibility to public under the
package settings on GitHub.

## Tasks

| Task | What it does |
| --- | --- |
| `task build` | Build the static binary (`CGO_ENABLED=0`, stripped, version from git) |
| `task run` / `task dev` | Run the built binary, or run from source offline with debug logs |
| `task test` | Go tests with the race detector, plus the UI unit tests |
| `task lint` | `golangci-lint` (`lint:go`) and a syntax check of the UI scripts (`lint:js`) |
| `task check` | Lint and test everything |
| `task cover` | Go coverage report in `coverage.html` |
| `task snapshot:update` | Refresh the data embedded in the binary from game8, for both games |
| `task docker:build` / `task docker:run` | Build or run the container image |
| `task clean` | Remove build outputs |

## Configuration

Every flag can also be set with an environment variable. Flags take
precedence.

| Flag | Environment variable | Default |
| --- | --- | --- |
| `-addr` | `DQM_SYNTH_ADDR` | `:8080` |
| `-refresh-interval` | `DQM_SYNTH_REFRESH_INTERVAL` | `12h` |
| `-retry-interval` | `DQM_SYNTH_RETRY_INTERVAL` | `10m` |
| `-offline` | `DQM_SYNTH_OFFLINE` | `false` (serve only the embedded data) |
| `-recipes-url` | `DQM_SYNTH_RECIPES_URL` | game8 mapping `172.json` |
| `-families-url` | `DQM_SYNTH_FAMILIES_URL` | game8 mapping `174.json` (empty to skip) |
| `-referer` | `DQM_SYNTH_REFERER` | the game8 synthesis guide URL |
| `-ww-list-url` | `DQM_SYNTH_WW_LIST_URL` | game8 mapping `922.json` (The Withered World) |
| `-ww-referer` | `DQM_SYNTH_WW_REFERER` | the game8 Withered World monster list URL |
| `-log-level` | `DQM_SYNTH_LOG_LEVEL` | `info` |
| `-log-format` | `DQM_SYNTH_LOG_FORMAT` | `text` (or `json`) |
| `-healthcheck` | | Check `/healthz` on `-addr` and exit |
| `-version` | | Print the version and exit |

## Where the data comes from

### The Dark Prince

The [game8 synthesis guide](https://game8.co/games/DQM-Dark-Prince/archives/435994)
loads its calculators from two "tool structural mapping" endpoints:

* `https://game8.co/api/tool_structural_mappings/172.json` lists recipes,
  naming parents by name, including families such as "Slime Family".
* `https://game8.co/api/tool_structural_mappings/174.json` is the reverse
  search tool's data, which records each monster's family.

The API returns `403` unless a game8 `Referer` header is sent, which the
client does. The decoder also accepts the older shape in which parents are
referenced by monster number (`{"id": "12"}`), and it keeps the UI in English
by translating the occasional untranslated weather term and dropping any other
Japanese text.

A refresh must fetch and parse both mappings before it replaces the served
data, and it's rejected if it loses more than half the monsters. Until the
first successful pull, the server uses the copy embedded at build time
(`internal/game8/snapshot`).

### The Withered World

game8 has no synthesis calculator for this game yet and is still filling in its
monster pages, so the served data is two layers:

* A **baseline** roster embedded in the binary
  (`internal/game8/withered/baseline/withered-world.json`): the full 576
  monsters with their families, ranks, recipes and scouting spots, derived once
  from the community-maintained
  [GameWith list](https://gamewith.ai/dragon-quest-monsters-the-withered-world/en/monsters),
  which already covers the whole game. Monsters are identified by GameWith's id
  and link back to their GameWith page.
* A **live game8 pull**, kept as the refresh source so the data tracks game8 as
  it publishes more. The monster list
  (`https://game8.co/api/tool_structural_mappings/922.json`) gives each
  monster's name, rank, family and icon; each monster's page lists its recipes
  and where to scout it. A refresh fetches every page, four at a time, from
  `game8.co` only.

The two are combined by `Merge` (`internal/game8/withered/merge.go`): the
baseline is authoritative and **no baseline monster is ever dropped because
game8 is missing it**; game8 only fills gaps the baseline leaves (e.g. a
scouting time) and contributes any monster the baseline doesn't have yet.
Monsters are matched between the sources by name, and recipe parents are
resolved to the merged roster, so a recipe reads the same whichever source it
came from. Recipes name parents as a monster ("Slime"), a family
("Beast Family") or a rank within a family ("F-rank Undead").

A refresh fails, keeping the previous data, if any download fails or more than
10% of the game8 pages have an unexpected layout. The embedded game8 pull
(`internal/game8/withered/snapshot`) is merged with the baseline for the
offline/initial data; `go run ./cmd/ww-snapshot` regenerates it. The GameWith
baseline is a checked-in data file, regenerated out of band when the roster
changes.

### Images

Monster icons are proxied through `/img` and cached in memory, so the page
stays same-origin and each image is fetched upstream only once. Icons come
from game8 (`img.game8.jp`/`img.game8.co`) where game8 has the monster, and
from GameWith's CDN (`assets.gamewith.ai`) for the Withered World monsters
game8 hasn't published yet; the allowed hosts are the proxy's defaults.

## HTTP API

Each game's endpoints live under `/api/games/{game}` (`dark-prince` or
`withered-world`), e.g. `/api/games/withered-world/monsters?q=slime`. The
unprefixed paths below are kept as aliases for The Dark Prince.

| Endpoint | Returns |
| --- | --- |
| `GET /api/games` | The games served, with their ranks, kinds of synthesis and whether they're in beta |
| `GET /api/monsters?q=&rank=&family=&limit=` | Matching monsters, best match first |
| `GET /api/monsters/{number}` | A monster, its recipes and the recipes it's used in |
| `GET /api/tree/{number}?depth=0..5` | The synthesis tree, `depth` generations deep (default 2) |
| `GET /api/lineage/{number}` | Every monster the target could need, with its recipes and cheapest recipe, for planning |
| `GET /api/families` / `GET /api/families/{name}?rank=` | Families and their members, optionally of one rank |
| `GET /api/status` | Data origin, monster count, last refresh and last error |
| `GET /healthz` | `ok` |

## Project layout

```
cmd/dqm-synth        entry point: flags, wiring, graceful shutdown, healthcheck
cmd/ww-snapshot      refreshes the embedded Withered World data
internal/bestiary    monsters, recipes, search and synthesis trees (pure domain)
internal/game8       The Dark Prince's game8 decoder, HTTP client and snapshot
internal/game8/withered  The Withered World: GameWith baseline, game8 live source and the merge
internal/refresh     periodic refresh with retry and fallback to last good data
internal/web         JSON API, image proxy and the embedded UI
internal/web/ui      the UI: vanilla ES modules plus vendored Cytoscape.js
internal/web/jstest  UI unit tests (node:test, no dependencies)
```

The page's favicon is the Slime's portrait from game8
(`internal/web/ui/favicon.png`).

The graph uses [Cytoscape.js](https://js.cytoscape.org) (MIT, vendored under
`internal/web/ui/vendor`; see `LICENSES.md` there) with a small tree layout of
its own (`internal/web/ui/js/layout.js`). The layout keeps recipes and parents
in data order, so expanding or collapsing a branch never reorders the other
monsters, and the node you tapped stays where it is on screen. The UI font is DotGothic16 (SIL OFL).
