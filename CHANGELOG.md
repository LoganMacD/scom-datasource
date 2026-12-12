# Changelog

## Unreleased

- Performance queries: time window (`timeFrom`/`timeTo`), split into periods (`splitAt`, `periodNames`, `{{period}}` legend macro) and extend to edges, for before/after comparisons without transformations. All take dashboard variables; unset keeps the old behaviour. See PROJECT.md.
- Performance legends: the default legend now ends with each series' instance path, "LogicalDisk - % Free Space [C:] (C:) on server01.example.test", so same-named instances on different servers can be told apart; custom legends can use `{{path}}`. This changes the default legend of saved panels too. Upgrade the plugin before importing a dashboard that uses `{{path}}`: an older build shows it literally.

## 1.0.0 (Unreleased)

Initial release.
