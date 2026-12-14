# Hash database (prototype)

One JSON file per resource with the SHA-256 hashes of all files of a known original.
`latch verify <dir>` compares an installed resource against it and reports
modified, added and missing files. The scanner downloads nothing for this:
the database is embedded into the program or comes from disk via `--db <dir>`.

## Format (schema 1)

```json
{
  "schema": 1,
  "resource": "qb-core",
  "source": "https://github.com/qbcore-framework/qb-core",
  "license": "GPL-3.0",
  "releases": [
    {
      "version": "9b3cddc",
      "ref": "9b3cddcce93e5e12cbcf6b47b866b687d32ac7bf",
      "origin": "git-tree",
      "hash": "sha256-text-lf",
      "files": { "server/main.lua": "<64 hex characters>" }
    }
  ]
}
```

- `hash`: `sha256-text-lf` means SHA-256; for text files (no NUL byte in the first 8000 bytes) CRLF is converted to LF first. A checkout on Windows therefore does not count as a modification.
- `origin`: where the hashes come from. `git-tree` is the state of the repo at the tag or commit, `release-zip` is the published archive. The two can differ when a project builds at release time (ox_lib, for example, only adds the web build to the zip).
- Several `releases` per resource are allowed. Without `--version`, `verify` picks the release with the most unchanged files.

## Adding an entry

Have the original ready locally (without `.git`), then:

    latch hashdb add <dir> --name qb-core --version 1.3.0 --ref <commit> \
        --source https://github.com/qbcore-framework/qb-core --license GPL-3.0

This writes `hashdb/qb-core.json`. Rebuild afterwards so that the file is embedded.

## Entries from official releases: `latch-db`

`latch-db` is a separate program (`cmd/latch-db`). The scanner never accesses the network, `latch-db` does:

    latch-db sources
    latch-db fetch --db hashdb --releases 3 [--only ox_lib,ox_target] [--cache <dir>]

For each resource in the source list (`cmd/latch-db/sources.json`) it fetches the latest releases from GitHub,
hashes the files of the archive in memory and writes `<db>/<resource>.json`. Nothing is unpacked.

- `origin: release-zip` is the archive that users install (`<resource>.zip` attached to the release).
  `origin: source-zip` is the source archive of the tag, used when the project does not attach an archive of its own.
- `ref` holds the archive name and its SHA-256.
- Without authentication the GitHub API allows 60 requests per hour. Once the limit is reached,
  `latch-db` reads the tags from the public feed (`releases.atom`, otherwise `tags.atom`). The feed lacks
  pre-release flags and archive names: pre-releases are filtered out by name, the archive name is
  guessed as `<resource>.zip`, otherwise the source archive is used. With `GITHUB_TOKEN` in the environment
  the higher limit applies.
- The same version may be recorded both from the Git state and from the release archive. `verify` picks the better match.

As of 2026-12-14: 20 resources from releases, plus the three older entries from Git states
(`es_extended`, `qb-core`, `ox_lib` v3.43.2). 11 resources came via the API, 9 via the feed.

Known gap: `esx_core` is a monorepo with around 20 resources. The `esx_core` entry hashes the
whole source archive with paths like `[core]/es_extended/...`. An installed resource, however, is named
`es_extended`, `esx_menu_default` and so on, so `verify` only matches via the older `es_extended` entry
(Git state 1.16.4). The right fix would be to split the archive into individual resources when fetching.
