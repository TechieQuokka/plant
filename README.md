# 🌱 plant

A small CLI that tells you **when to water each of your indoor plants**, so you never miss a watering again.

Instead of a fixed "every 7 days" reminder, `plant` estimates how fast each pot dries out from
the plant's traits, the pot and soil, and the **local weather forecast** (KMA, South Korea),
then shows a D-day countdown whose color fades from vivid green to pale green as watering
approaches and turns red when you are late.

```
🌱 Plant Watering Status — Dec 3, 2026

  #  Plant     Status                      Moisture
  2  mint      D+2     Overdue by 2 days   █████░░░░░  45%
  1  basil     D-1     Next: Dec 4 (Fri)   ███████░░░  72%
  3  rosemary  D-19    Next: Dec 22 (Tue)  ██████████ 100%
```

It never runs in the background: everything is calculated at the moment you run it.

## Install

Requires Go 1.27+.

```bash
go install github.com/TechieQuokka/plant@latest
```

Or from a clone:

```bash
git clone https://github.com/TechieQuokka/plant.git
cd plant
go install .
```

Make sure `$(go env GOPATH)/bin` is in your `PATH`.

## Weather API key

`plant` uses the **KMA short-term forecast API** (기상청 단기예보 조회서비스) on
[data.go.kr](https://www.data.go.kr/). Apply for the service there, then store your service key
in a file only you can read:

```bash
mkdir -p ~/.config/plant-cli && chmod 700 ~/.config/plant-cli
nano ~/.config/plant-cli/weather_api_key      # paste the key on one line
chmod 600 ~/.config/plant-cli/weather_api_key
```

Alternatively set `PLANT_WEATHER_API_KEY`. Both the "Encoding" and "Decoding" key formats work.
The key is never printed, logged or included in error messages.

Without a key, `plant` still works with stored or default weather and shows a warning.

## Usage

```bash
# 1. Set your location and indoor environment (once)
plant init --lat 37.57 --lon 126.98 --light mid --humidity-offset 5

# 2. Register plants
plant add basil --type basil
plant add pepper --kc 0.6 --pot 10.5cm --watered 2026-12-01

# 3. Check the status any time
plant

# 4. Record watering
plant water basil          # by name
plant water 1 3            # by ID
plant water --due          # everything due today or overdue
plant water 2 --cancel     # undo the most recent record
```

### Commands

```
plant                      Show watering status of all plants
├── init                   Set location and indoor environment
├── add <name>             Register a plant
├── water [name|#]...      Record watering (resets the countdown)
├── edit <name|#>          Change a plant's name or traits
├── remove <name|#>...     Delete plants and their watering history
├── log <name|#>           Show a plant's watering history
└── help [command]         Show help for a command
```

`plant --help` shows the full command tree with flags; `plant <command> --help` shows details and examples.

### Plant traits

| Flag          | Meaning                                         | Default   |
|---------------|-------------------------------------------------|-----------|
| `--type`      | Species preset (fills kc, threshold, soil)      | –         |
| `--kc`        | Water-use coefficient (0.3 succulent – 1.0+ thirsty) | `0.7` |
| `--pot`       | Plastic nursery pot: `7.5cm` `9cm` `10.5cm` `12cm` | `9cm`  |
| `--soil`      | `potting` `cactus` `peat`                       | `potting` |
| `--threshold` | Fraction of available water used before watering (0.3–0.7) | `0.5` |

Presets: basil, cactus, fern, lavender, lettuce, mint, monstera, pepper, pothos, rosemary,
strawberry, succulent, tomato. They are rough starting points; tune with `plant edit`.

**Calibrating.** If you know how long a plant lasts before wilting, tune `--kc` until the
predicted interval at `--threshold 0.7` is about 70% of that time. Checking the soil 2–3 cm deep
when a watering is due, then adjusting `--kc`, works well too.

## How it works

Designed for **indoor** plants in plastic pots (no rain, little wind, dim light).

1. **Indoor air dryness.** Outdoor humidity reaches the room through ventilation, so the indoor
   relative humidity is estimated from the outdoor vapor pressure and the indoor temperature
   (your heating set point, or the outdoor mean when it is warmer, as in summer):

   ```
   T_in    = max(T_set, T_out)
   e_s(T)  = 0.6108 · exp(17.27·T / (T + 237.3))         saturation vapor pressure [kPa]
   RH_in   = RH_out · e_s(T_out) / e_s(T_in) + offset       clamped to 10–65 %
   VPD_in  = e_s(T_in) · (1 − RH_in)                        vapor pressure deficit [kPa]
   ```

2. **Seasons.** Daylight follows the sun: the sky condition and window distance are scaled by the
   extraterrestrial radiation `Ra` for your latitude and the day of year, relative to its annual
   mean (about 0.55 in December and 1.45 in June in Seoul). A growth-season factor
   `g = 0.95 + 0.15 · cos(2π (doy − 196) / 365)` lowers water use to 0.8 in mid-winter and
   raises it to 1.1 in mid-summer.

3. **Daily water loss.** `ET = Kc · g · (α · VPD_in + β · light)` with `α = 0.5`, `β = 3.8`.

4. **Pot water balance** (FAO-56 style). The pot holds `TAW = 1000 · AW · depth` mm of usable
   water; watering is due once the cumulative loss since the last watering reaches
   `RAW = threshold · TAW`. Calculations are done per day.

5. **Weather over time.** Each run stores the ~3-day forecast per day (newer forecasts overwrite
   older ones). Days beyond the forecast use the forecast average; past days that were never
   fetched are linearly interpolated, and a warning tells you how many days were estimated.

### Colors

| State                | Color                                   |
|----------------------|-----------------------------------------|
| Just watered         | vivid green                             |
| Approaching D-Day    | fades to pale green (ease-in, `r²`)      |
| Overdue              | amber → orange → red (ease-out, `√s`)    |

Colors are blended in OKLCH, downsampled for 256-color terminals, and disabled with `NO_COLOR`.

## Data

All data lives in `~/.config/plant-cli/` (override with `PLANT_CONFIG_DIR`):
`settings.json`, `plants.json`, `weather.json`, and your `weather_api_key`. Files are written with
owner-only permissions.

## License

[PolyForm Noncommercial 1.0.0](LICENSE.md): free for personal, educational and other
noncommercial use, modification and redistribution. **Commercial use is not permitted.**
