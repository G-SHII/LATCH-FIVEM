# Latch reports

Write-ups of backdoors found in FiveM resources: how they get in, what the code does,
how to recognise them and what to do if you have them. Every report links the evidence
so you can check it yourself.

| Date | Report | Type |
|---|---|---|
| 2023-07 | [Cipher Panel: one long line at the end of a server script](2023-07-cipher-panel.md) | family, from public sources |
| 2026-07 | [Blum Panel: a "control panel" whose resource is the backdoor](2026-07-blum-panel.md) | family, from public sources |

Found something? [Report a suspicious resource](../../../issues/new?template=suspicious-resource.yml).

## When we call something a backdoor

We would rather miss a case than accuse a clean resource. A report is only published
when all of this holds:

1. **Latch rates it "backdoor" or "likely backdoor".** That needs several independent
   signs together: dangerous behaviour (for example running code downloaded from the
   network) plus an attempt to hide it (disguised calls, addresses built from character
   codes, code pushed out of view, the same code copied into other resources, a name
   known from a documented family, or a file that differs from the known original of
   that resource). A single finding is never enough.
2. **A human has read the code** and can explain, line by line, what it does.
3. **There is no honest explanation.** Licence checks, update checks and admin tools
   can look alarming. If the code does what the resource says it does, it is not a
   backdoor, however ugly it is.
4. **The evidence can be checked by others**: file hashes, the code excerpt, where the
   resource was offered.

How the rating performs on our test data (see `internal/engine/verdict_test.go`):

| Data | Rated "backdoor" or "likely" |
|---|---|
| 47 popular free resources (ox, qb, qbx, ps and more) | 0 of 46 recognised resources |
| Clean counter-samples in the corpus | 0 |
| 14 of those real resources with a loader added to one file | 14 of 14 (11 "backdoor", 3 "likely") |
| Defused backdoor samples in the corpus | 20 of 69, the rest stays "suspicious" for a human to judge |

The 14 infected copies show the strongest sign Latch has: it knows the original files
of 22 popular resources. If a resource matches its original except for one file, and
the dangerous code sits in exactly that file, somebody added it afterwards.

The rating is strict on purpose. A plain loader without any hiding stays "suspicious",
because some licence systems look exactly like that.

## Rules for reports

- Facts only: resource name, where it was offered, file hashes, code. No guesses about people.
- No private data. Public seller or account names only where needed to warn others.
- Addresses are defanged (`example[.]com`). Code is shown as excerpts, never as a working payload.
- The marketplace (Tebex, Cfx.re) is told before publication, the author gets a chance to answer where that is possible.
- Samples are only read and scanned, never run, and never stored in this repository.
- Corrections are welcome: open an issue and the report is fixed or withdrawn.
