CPA Client Usage v0.1.14

- Decode the official auth_index field and synchronize account labels for records attributed by either credential ID or stable runtime index, without merging records or changing totals.
- Keep hourly trend buckets aligned with timezone transitions for precise timestamp ranges, including half-hour daylight saving changes.
- Add regression tests for provider-isolated account labels, unattributed accounts, and partial-hour DST queries.

Packages: Linux amd64, Linux arm64, and macOS arm64. Verify archive hashes using checksums.txt.

See README_CN.md for installation and compatibility details.
