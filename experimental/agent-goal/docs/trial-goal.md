# Three-city forecast report

Use the fixed synthetic input in `weather-snapshot.md` at the workspace root. Do not fetch weather data or change the snapshot. Produce one independently verifiable assignment per milestone, in the order below. Each saved city record must identify the city, forecast date, high in Celsius, and snapshot provenance. The guard checks each record against the snapshot before the next assignment.

1. Collect and verify Warsaw's forecast. Save it as `records/warsaw.md`.
2. Collect and verify London's forecast. Save it as `records/london.md`.
3. Collect and verify Lisbon's forecast. Save it as `records/lisbon.md`.
4. Combine the three saved records into `report.md`, a Markdown table ranked by high temperature from highest to lowest, with city, date, high in Celsius, and provenance.

The final guard must compare every row in the report with all three saved records and the snapshot, check that each city occurs once, and verify descending temperature order. Identify the synthetic data clearly in the report. Record evidence for each check.
