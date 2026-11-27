<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Pocket Map</h1>
<p align="center">Everything with a place, on one map: where you went and where you stopped, your places, hiking and cycling routes and the outings on them, trips, photos, payments, fuel stops, games and weather places — read from your other Pocket apps, each a layer you switch on, for today, a week, a month, a year or any days you pick. Add your own spots and lines, bring in GPX, KML and GeoJSON, keep saved views, and see it all day by day on a timeline.<br>One Go binary, one SQLite file, one volume. Part of the Pocket apps; works on its own too.</p>
<p align="center">
  <a href="https://github.com/abjelosevic88/pocket-homelab-map/actions"><img src="https://github.com/abjelosevic88/pocket-homelab-map/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/abjelosevic88/pocket-homelab-map/pkgs/container/pocket-homelab-map"><img src="https://img.shields.io/badge/ghcr.io-amd64%20%7C%20arm64%20%7C%20armv7-blue" alt="image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT"></a>
</p>

---

<p align="center"><img src="docs/screenshots/desktop-map.png" width="900" alt="The map: the layers by app on the left, journeys, places, photos and spots on the map"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-photo.png" alt="A photo on the map"></td>
    <td width="50%"><img src="docs/screenshots/desktop-view.png" alt="A saved view"></td>
  </tr>
  <tr>
    <td align="center"><sub>Photos from Immich where you took them; tap one for the picture and the day.</sub></td>
    <td align="center"><sub>A saved view (“Mountains”): trail routes, outings and your spots, everything you ever did.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-timeline.png" alt="The timeline"></td>
    <td width="50%"><img src="docs/screenshots/desktop-spots.png" alt="Your spots"></td>
  </tr>
  <tr>
    <td align="center"><sub>The timeline: the same layers day by day; any day opens on the map.</sub></td>
    <td align="center"><sub>Your own spots and lines by list, to GPX or GeoJSON for any map app.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/phone-map.png" alt="The map on a phone"></td>
    <td width="50%"><img src="docs/screenshots/phone-layers.png" alt="Layers on a phone"></td>
  </tr>
  <tr>
    <td align="center"><sub>On the phone: the map full screen, the tools on the side.</sub></td>
    <td align="center"><sub>The layers in a sheet, each with its switch and how many things it shows.</sub></td>
  </tr>
</table>

## What it does

- **Layers from your apps**, each with a switch: *where you went* (every journey Pocket Movement recorded, coloured by walking, cycling, driving, train or flight) and *where you stopped*; *your places* (been there, want to go); *trail routes* and *outings*; *trips* for the days they lasted; *photos* that know where they were taken; *payments*, *fuel stops*, *games* and *weather places*. An app that is not there, or not switched on for you, is greyed with one line saying what to do.
- **Any time**: today, 7 days, 30 days, 3 months, this year, everything, or days you pick. Things without a day (your places, routes, spots) stay on whatever the time.
- **A calm map**: streets (dark in dark mode), terrain or satellite; pins close together become one number, photos small pictures; a year of journeys stays quick (lines on a canvas, only the pins in view). Tap anything for what it is, the facts, the day, and *Open* in its own app.
- **Your own spots and lines**: tap the map to pin a spot (it gets the name of what is there), draw a line point by point, put them in lists (“Want to go”, “Summer 2026”). Send a spot to Pocket Places.
- **Files in and out**: GPX, KML (Google My Maps), TCX and GeoJSON in — tracks become lines, waypoints spots, the same file twice changes nothing; GPX and GeoJSON out, per list.
- **Saved views**: the layers, the time and the place, one tap in the sidebar.
- **Timeline**: the same layers day by day, with the time of each thing; “the day on the map” for any day.
- **Search**: your spots and lines, what the map showed lately, and any place on OpenStreetMap (switch-off-able).
- **Pocket AI** (optional, only when you press ✦): a few sentences about the time the map shows.
- **Everyone their own** on one box; admins see no one else's map.

## Run it

```sh
docker run -d --name pocket-map -p 8080:8080 -v ./data:/data \
  -e BASE_URL=https://map.example.com -e SECURE_COOKIES=true \
  ghcr.io/abjelosevic88/pocket-homelab-map:latest
```

or `docker compose up -d` with [docker-compose.yml](docker-compose.yml). Open it, create the first account and add a spot or bring in a file. All options: [docs/configuration.md](docs/configuration.md). API: [docs/api.md](docs/api.md). Backups: [docs/backup.md](docs/backup.md).

## With Pocket Core

Set `CORE_URL` and `CORE_REGISTRATION_KEY` and Map joins the box: people sign in with Pocket Core, Pocket AI helps, and through app links the layers come from your own Pocket apps with nothing to paste:

| App | Layers | Scopes |
|---|---|---|
| Pocket Movement | where you went (journeys by how you travelled), where you stopped | `movement:read` |
| Pocket Places | your places; a spot saved as a place | `places:read`, `places:write` |
| Pocket Trails | trail routes, outings on the day | `trails:read` |
| Pocket Travel | trips, for the days they lasted | `trips:read` |
| Pocket Money | where you paid | `transactions:read` |
| Pocket Garage | fuel stops | `vehicles:read` |
| Pocket League | where your games are played | `league:read` |
| Pocket Weather | the places you follow | `weather:read` |
| Immich (a Core service) | photos where you took them | service `immich` |

**Nothing depends on another app.** Each app's state is checked per person — connected, switched off here, switched off in Pocket Core, not on this box, too old — and its layers are greyed with what to do, never hidden. Without Core every app can be connected directly with a URL and a token.

Other apps use your map through `map:read` and `map:write`: Pocket Day can show “this day on the map” (`GET /day/{date}`), Pocket Search finds your spots, Pocket AI answers “where was I in May?”, any app can pin a spot for you. Events `map.spot_added` and `map.line_added` start flows in Pocket Flows.

**Pocket Search** (v0.3.0, Pocket Core 0.49+): Map tells Core it can be searched and answers on one route in the shape every Pocket app uses (`GET /api/v1/pocket/search?q=&limit=`, also `!map` and `!spot`). Its own link (`pocket:search`) opens that one route and nothing else, always as the person asking. It finds only your own spots, lines and saved views, by name and notes; what the other apps put on the map is found in those apps, and no point or line leaves Map.

Map tiles come from OpenStreetMap, OpenTopoMap and Esri; place search from Nominatim — no accounts, and online search can be switched off per person.

## Develop

```sh
make dev     # API on :8080 with demo data (every layer made up) + Vite on :5173
make test    # go vet, go test, tsc
make         # web + binary
```

`node scripts/screenshots.mjs` takes the screenshots above from a demo instance and fails on any browser error. MIT licensed.
