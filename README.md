# airwake

airwake reads the open history of aircraft flights and publishes a record of what it finds: GPS interference first, other patterns later. Each finding is one line that anyone can check against the public archive with the same tool. It is built to be driven by agents through its command line.

Nothing is built yet.

## Data

Flight history comes from [adsb.lol](https://adsb.lol) `globe_history`, made available under the [Open Database License 1.0](https://opendatacommons.org/licenses/odbl/1-0/) by the adsb.lol feeders. airwake keeps no copy of the archive: it streams one day at a time and keeps only findings, the points that support them, and a small summary of the day.

## What it publishes about aircraft

Lines carry the aircraft's ICAO hex, as the source archive does. airwake adds no owner names and does not follow individual aircraft.
