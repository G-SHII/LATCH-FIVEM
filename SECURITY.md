# Security

## Reporting a problem in Latch

Please report these privately, not as a public issue:

- a backdoor pattern that Latch misses (a bypass)
- a file that crashes or hangs the scanner
- anything that makes Latch execute, change or delete scanned code, or open a network connection.
  The scanner must never do any of these. That would be a serious bug.

Use **Report a vulnerability** under the Security tab of this repository
(GitHub private vulnerability reporting). You will get an answer within 7 days.

Please do **not** send live malware. A description of the pattern is enough, or a defused
rebuild that only uses domains under `example.invalid`. If you have a real sample, the
SHA-256 hash and where it was found help as well.

Bypasses that are already public knowledge may also go into a normal issue. Fixed bypasses
end up in the test corpus as a defused sample, so they stay fixed.

## Found a backdoor in a resource?

Latch reports suspicious code. It does not prove that someone acted with intent: the author's
account may have been compromised, or the file may have been changed by whoever re-uploaded it.

1. Compare the resource with the original from the author (`latch verify`, or the official
   download). Many backdoors come from leaked or re-uploaded copies, not from the author.
2. If the official version is affected, tell the author privately first and give them time
   to fix it. If they do not respond, report it to the platform it is sold or listed on
   (Tebex, the Cfx.re forum, GitHub).
3. Remove the resource from your server and rotate your secrets: `rcon_password`,
   `sv_licenseKey`, database password, Discord webhooks and bot tokens.

## Supported versions

Only the latest release gets fixes.
