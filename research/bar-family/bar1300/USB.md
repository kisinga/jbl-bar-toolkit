# BAR 1300 USB investigation

Owner confirmed BAR 1300 (no X or MK2) and physical access on 2026-11-08.
USB-first work does not require a network address. Firmware remains unknown.

## Established evidence

The [official owner manual, page 25](https://mm.jbl.com/on/demandware.static/-/Sites-masterCatalog_Harman/default/dwea5f4027/pdfs/JBL_HA_Bar_1300_OM_Global_V7_EN.pdf)
specifies FAT32, maximum capacity 64 GB, update files in the USB root, and a
separate button action to enter update mode. Checked 2026-11-08.
This establishes an update input, not a diagnostic export or script runner.
USB audio playback is region-dependent; silence is not evidence of mount failure.

Existing historical analysis found signed updating and USB mount handling but no
qualified arbitrary AutoScript route. The extracted firmware and private analysis
artifacts referenced by the family README are absent from this checkout.
Reacquire and verify the pinned archive before claiming new static findings.
Do not reuse Bar 9.1 startup hooks, offsets or installation payloads.

## First hardware observation

Use a spare FAT32 stick of at most 64 GB. Identify its mounted volume and inspect
its contents before making changes. Formatting requires a deliberately selected
disk and erases that disk; it is not required if an appropriate stick exists.

1. Inventory files before insertion on the computer.
2. With no firmware or executable payload on the stick, insert into the awake
   bar and record exact display messages and approximate timing. Do not trigger
   an update or reset for this baseline.
3. Return the stick to the computer and compare files with the inventory.
   Preserve any new files privately for examination; do not assume they are logs.
4. No new file does not establish absence of USB support or script execution.
   A USB display message alone does not establish execution or write access.

This is an observation procedure, not an installer or firmware-version reader.
A passive stick cannot request information without a handler that understands it.

## Next technical work

Recover the historical firmware archive identified in ../artifacts.json; verify
its SHA-256 and inspect mount events, updater entry points, diagnostic/export
handlers and removable-media script references. Record exact filenames, triggers,
validation and side effects. Only then design a probe using a demonstrated entry
point. Keep any first executable probe limited to collecting identity and writing
a receipt to USB, without persistent hooks or setting changes.

Any legacy-firmware finding remains unverified on the owner's installed version.
Do not flash historical firmware merely to discover the installed version.
