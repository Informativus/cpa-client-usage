CPA Client Usage v0.1.12

- Enforce the documented maximum report range of 366 calendar days in the backend.
- Apply the limit in the requested timezone so daylight saving transitions do not incorrectly reject valid ranges.
- Cover 367-day leap-year ranges and timestamp requests that exceed the limit with regression tests.

Packages: Linux amd64, Linux arm64, and macOS arm64. Verify archive hashes using checksums.txt.

See README_CN.md for installation and compatibility details.
