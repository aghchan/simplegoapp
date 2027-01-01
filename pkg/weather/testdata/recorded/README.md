# Recorded Open-Meteo responses

Recorded on 2027-01-01 (UTC) by `TestF9Live`, from responses Open-Meteo sent. Never edit
a file here by hand, this one included. To record again, from the repository's
root:

    WEATHER_LIVE=1 WEATHER_RECORD=1 go test ./pkg/weather -run '^TestF9Live$' -count=1 -v

Weather data by Open-Meteo.com

## Sources

- `https://geocoding-api.open-meteo.com/v1/search`
- `https://api.open-meteo.com/v1/forecast`
- `https://archive-api.open-meteo.com/v1/archive`

## Requests

`index.json` lists them by path and query. Each file is one response's body:

- `01-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2022-01-17&latitude=38.72509&longitude=-9.1498&start_date=2022-01-16&timezone=auto`
- `02-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2022-03-02&latitude=38.72509&longitude=-9.1498&start_date=2022-03-02&timezone=auto`
- `03-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2023-01-17&latitude=38.72509&longitude=-9.1498&start_date=2023-01-16&timezone=auto`
- `04-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2023-03-02&latitude=38.72509&longitude=-9.1498&start_date=2023-03-02&timezone=auto`
- `05-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2024-01-17&latitude=38.72509&longitude=-9.1498&start_date=2024-01-16&timezone=auto`
- `06-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2024-03-02&latitude=38.72509&longitude=-9.1498&start_date=2024-03-02&timezone=auto`
- `07-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2025-01-17&latitude=38.72509&longitude=-9.1498&start_date=2025-01-16&timezone=auto`
- `08-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2025-03-02&latitude=38.72509&longitude=-9.1498&start_date=2025-03-02&timezone=auto`
- `09-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2026-01-17&latitude=38.72509&longitude=-9.1498&start_date=2026-01-16&timezone=auto`
- `10-archive.json`: `https://archive-api.open-meteo.com/v1/archive?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cwind_speed_10m_max&end_date=2026-03-02&latitude=38.72509&longitude=-9.1498&start_date=2026-03-02&timezone=auto`
- `11-forecast.json`: `https://api.open-meteo.com/v1/forecast?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cprecipitation_probability_max%2Cwind_speed_10m_max%2Cweather_code&end_date=2027-01-06&latitude=38.72509&longitude=-9.1498&start_date=2027-01-04&timezone=auto`
- `12-forecast.json`: `https://api.open-meteo.com/v1/forecast?daily=temperature_2m_max%2Ctemperature_2m_min%2Cprecipitation_sum%2Cprecipitation_probability_max%2Cwind_speed_10m_max%2Cweather_code&end_date=2027-01-15&latitude=38.72509&longitude=-9.1498&start_date=2027-01-15&timezone=auto`
- `13-search.json`: `https://geocoding-api.open-meteo.com/v1/search?count=5&format=json&language=en&name=Lisbon`
