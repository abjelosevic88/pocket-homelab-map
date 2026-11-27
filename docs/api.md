# API

Everything the web app does goes through `/api/v1`, with a session cookie or `Authorization: Bearer pmap_…` (Settings → API & shortcuts). Coordinates are WGS84 degrees, distances metres, days `YYYY-MM-DD` in the box's time zone. Every row belongs to the person signed in; another person's ids answer 404.

## The map
| | |
|---|---|
| `GET /layers` | Every layer: `key, name, desc, group` (the app), `icon, color, dated, default_on`, whether it is `on` for you and `works` (its app's state in `app`) |
| `GET /layers/{key}` | One layer for a time: `?period=today\|7d\|30d\|90d\|year\|all` or `?from=&to=`; `?fresh=1` skips the two-minute cache. `{features, truncated, error, state}` |
| `GET /features` | Several layers at once (the ones that are on, or `?layers=a,b`), same time parameters |
| `GET /day/{date}` | Everything on the map that day (dated layers that are on, and your spots dated that day) — for Pocket Day |
| `GET /search?q=` | Your spots and lines, what the map read lately, and (when online search is on, unless `local=1`) places on OpenStreetMap as `found` |
| `GET /lookup/reverse?lat=&lng=` | The name and address of a point (online search on) |
| `GET /photos/{id}/thumb` | A photo's small picture from Immich (`?size=preview` for a bigger one) |
| `POST /ai` | `{want: "recap", period, from?, to?, layers?}` → `{text}` |

A feature: `{id: "<layer>:<ref>", layer, kind: point|line, icon, title, sub, lat, lng, line?: [[lat,lng],…], date?, time?, end?, facts: [], url?, thumb?, color?}`. `url` opens it in its own app.

Layers: `spots`, `lines` (yours); `movement.tracks`, `movement.visits` (Pocket Movement); `places` (Pocket Places); `trails.routes`, `trails.outings` (Pocket Trails); `travel.trips` (Pocket Travel); `photos` (Immich through Pocket Core); `money.payments` (Pocket Money); `garage.fuel` (Pocket Garage); `league.games` (Pocket League); `weather.places` (Pocket Weather).

## Your spots, lines and views
| | |
|---|---|
| `GET /spots` (`?list=&q=`) · `GET /spots/{id}` | |
| `POST /spots` | `{name, lat, lng, kind?, list?, note?, address?, date?, link_url?, source_ref?}` — kinds: pin home work food coffee view nature camp parking shop culture sport star; a `source_ref` seen before answers the same spot |
| `PUT /spots/{id}` · `DELETE /spots/{id}` | |
| `POST /spots/{id}/place` | Save the spot in Pocket Places |
| `GET /lines` · `GET /lines/{id}` · `POST /lines` · `PUT /lines/{id}` · `DELETE /lines/{id}` | `{name, line: [[lat,lng],…], color?, list?, note?, date?, source_ref?}` |
| `GET /lists` | `[{name, spots, lines}]` |
| `GET /views` · `POST /views` · `PUT /views/{id}` · `DELETE /views/{id}` | `{name, layers: [], period, date_from?, date_to?, lat?, lng?, zoom?}` |
| `POST /import/file` | A GPX, KML, TCX or GeoJSON file (multipart `file`, optional `list`): tracks become lines, waypoints spots; the same file twice changes nothing |
| `GET /export.gpx` · `GET /export.geojson` (`?list=`) | Your spots and lines for other map apps |
| `GET /export.json` · `POST /import` · `GET /export.csv` | Everything of yours and back (twice is the same as once); spots as a table |
| `GET /summary` | `{spots, lines, lists, views}` |

## Other Pocket apps (Pocket Core links)
Another app acting for you with a `pcx_` token reaches only: `map:read` — `GET summary, search, spots, spots/{id}, lines, lines/{id}, lists, views, layers, layers/{key}, features, day/{date}, export.gpx, export.geojson`; `map:write` — `POST spots, lines`, `PUT/DELETE spots/{id}, lines/{id}` (only what that app added). Events: `map.spot_added`, `map.line_added`. The `pocket:search` scope reaches its one route below.

Pocket Move (`move:export`, `move:import`, described at `GET /pocket/portable`) can copy your spots, lines and views out (`export.json`, `export.gpx`, `export.geojson`, `export.csv`) and bring them in (`POST /import` with your own export, `POST /import/file` with GPX, KML, TCX or GeoJSON — Google Maps saved places keep their names). Imports only add; the same file twice adds nothing.

## Pocket Search

Map answers one of the routes every Pocket app can offer (`docs/capabilities.md` in Pocket Core), so Pocket Search finds it on its own (also `!map`, `!spot`). Its link scope opens that one route and nothing else; a signed-in person or a personal token can call it too. It only reads your own spots, lines and saved views: what the other apps show on the map is found in those apps, and no point or line is sent. There is no `/pocket/day` (the day's places belong to Pocket Movement, Places and Trails), no `/pocket/widget` and no `/pocket/capture` (a spot needs a point on the map).

| Route | Scope | What |
|---|---|---|
| `GET /pocket/search?q&limit` | `pocket:search` | `{items}`: your spots and lines whose name, notes or list (a spot's address too) have the words, and your saved views by name; what has the words in its name first, and a spot, a line and a view in turn. Each has `id` (`spot:4`, `line:9`, `view:2`), `title`, `kind` (spot, line, view), `snippet` (a spot: "Coffee spot · Best flat white in town"; a line: "Line · 5.4 km · along the river", in your units; a view: "Saved view · Last 30 days"; "List: …" or "Address: …" when that is where the words were), `date` (the spot's or line's day, else when it was last changed) and `url` (`/?period=all&f=spots:4`, `/?period=all&f=lines:9`, `/?view=2`). Words without a letter or a digit find nothing |
