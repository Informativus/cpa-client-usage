CPA Client Usage v0.1.13

- Preserve explicitly reported zero cache reads, fixing Claude cache-creation-only records being shown as cache reads.
- Flag records with partial token details but no valid total instead of presenting them as known zero usage.
- Name counts as usage records, including retries and additional-model billing entries, rather than exact request counts.
- Migrate historical databases transactionally to schema 2. Preserve identities, remarks and totals; flag ambiguous historical cache details instead of guessing corrections. Back up before upgrading; older plugin versions require the pre-upgrade database when downgrading.
- Append accounting-quality flags to CSV and verify official queue parity, replay deduplication, migration and write-failure rollback.

Packages: Linux amd64, Linux arm64, and macOS arm64. Verify archive hashes using checksums.txt.

See README_CN.md for installation and compatibility details.
