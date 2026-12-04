# Online leads checked 2026-11-08

## BAR 1300 owner report: ADB display mode

[Firsthand report, 2023-04-24, post 251](https://www.avforums.com/threads/news-jbl-announces-bar-1300-15-channel-dolby-atmos-soundbar-comments.2441850/page-11)
(page 11, Samv2001) reports holding TV for 3–5 seconds then pressing Bass,
observing ADB mode, and switching it off with the same sequence.
Use the page/post number to locate the report; an anchor is not evidence of identity.

This is a primary owner observation, not vendor documentation or a verified test
on our bar. It does not establish a transport, authentication, privileges, current
firmware behavior, or persistence. Do not claim a USB stick can use ADB. A normal
stick is mass storage; a computer ADB session requires a compatible transport.
Do not connect two USB-A host ports with a plain A-to-A cable.

Because persistence and exact effect are unknown, keep this as a separate manual
experiment rather than silently enabling it in the USB probes. If later tried,
record the initial mode, exact displayed result, and restoration to the initial
mode. Do not execute factory RPCs or flashing commands from related manuals.

## Related primary service documentation: Boombox 3 Wi-Fi

[Harman service manual, page 7](https://harman-cdn.servify.tech/vendor-partner-docs/Partner-Brand_Collateral_8_2023-02-14.JBLBoombox3WiFi-ServiceManualV1.0.pdf)
documents ADB/WAMP in service work and a signed USB update bundle consisting of
update.zip, update.zip.sign and checksum.txt. This supports investigating the
family's service stack, not transferring its button combinations or hardware
connection instructions to BAR 1300. Its token restore, serial-number writes,
flashing and factory RPCs are outside our observation-only experiment.

## Confirmed BAR 1300 USB baseline

[Official owner manual, page 25](https://mm.jbl.com/on/demandware.static/-/Sites-masterCatalog_Harman/default/dwea5f4027/pdfs/JBL_HA_Bar_1300_OM_Global_V7_EN.pdf)
specifies FAT32 and maximum 64 GB. Documents update input, not arbitrary scripts
or log export. Prefer passive insertion and file comparison first. Update mode
is not needed for our initial probes.

## Firmware dependence

[Official release notes](https://support.harmanaudio.com/howto/bar-1300-1300x-software-update-release-notes-us/000043772.html)
list security enhancements in the July 2025 and January 2026 releases. Therefore
2023 observations may differ on the installed firmware; this does not identify
which particular interfaces changed. Do not update/downgrade for discovery.

## Excluded misleading result

A search hit titled BAR1300 Service Manual actually resolves to the
[PartyBox Stage 320 manual](https://harman-cdn.servify.tech/vendor-partner-docs/Partner-Brand_Collateral_8_2024-03-11.JBLPartyboxStage320-ServiceManualV1.0.pdf).
Its cover and SKU identify Stage 320. None of its key combinations qualify for
BAR 1300. No confirmed BAR 1300 USB diagnostic filename or autorun hook was found
in this search. That is a search outcome, not proof none exists.

## Owner hardware observation, 2026-11-08

Owner inserted and returned the flash drive and tried the remote sequence;
reported exact display: `NO ADBTOGGLE FLAG`. This supersedes assumptions that
that sequence alone necessarily enables ADB on this device. A missing gate is
suggested by the text; its location, filename, content and persistence effects
are unknown. Do not assume an empty USB file named ADBTOGGLE is sufficient.

Read-only inspection of /Volumes/JBLTOOLKIT found the existing Bar 9.1 payload,
with no BAR1300 probe marker or result directory. HARDWARE.txt, STATUS.txt and
RESULT.txt have Nov 5 timestamps and describe the Bar 9.1 installation. They are
not BAR1300 results. No pre-insertion inventory was taken, so this inspection
cannot prove no files changed. The generated research probes have not been
staged on that physical drive. No drive content was modified during inspection.

Exact-string online searches yielded no relevant corroborating flag definition.
Next useful static investigation: locate this message and the surrounding
flag-check logic in firmware, retaining the possibility that installed firmware
differs from the historical archive. Enabling ADB may write persistent state;
resolve this before testing gate files under an observation-only constraint.

## First combined-probe return, 2026-11-08

Owner corrected/reported display `NO ADBTOGGLE_FLAG`. All nine staged files match
the saved SHA-256 baseline; no BAR1300-RESULT exists. Additional files observed
have macOS metadata names (AppleDouble, Spotlight and fseventsd). No collector
execution or BAR1300 diagnostic export is established by this trial.

Exact underscore spelling led to a primary Harman PartyBox Ultimate service
manual documenting `/data/adbtoggle_flag` and `/data/adb_enable` for serial-port
ADB enablement, plus a separate unspecified special USB flash drive procedure:
https://harman-cdn.servify.tech/vendor-partner-docs/Partner-Brand_Collateral_8_2025-02-20.JBLPartyboxUltimate-ServiceManualV1.9.pdf
This identifies real family flag names but not the BAR1300 USB mechanism. An
empty USB-root `adbtoggle_flag` is a better-founded filename hypothesis than our
initial `ADBTOGGLE`; it remains unqualified. Do not infer that USB root maps to
/data, or write either flag to internal storage. No adb_enable marker is needed
for a gate-only USB filename trial.

## Deeper ADB investigation, 2026-11-08

The [Authentics 200/500 primary service manual](https://harman-cdn.servify.tech/vendor-partner-docs/Partner-Brand_Collateral_8_2024-03-09.JBLAuthentics200-ServiceManual-v1.0.pdf)
independently documents serial-console login followed by creating
`/data/adb_enable` and rebooting. Together with the PartyBox Ultimate manual,
this supports an internal enable-marker mechanism in related products. It does
not establish identical behavior on BAR1300. The distinct PartyBox flag names
suggest a toggle gate versus enabled state; this interpretation still needs code
or controlled hardware evidence.

No public recipe for the special USB flash contents was recovered. Possible
mechanisms include a marker, validated service payload or hardware identity;
none has evidence sufficient to select it. The public 2023 firmware archive
link from fj016 was attempted through the web tool and returned 404. No firmware
bytes were acquired or binaries inspected during this session. The exact
BAR1300 message's check location remains unresolved. Do not present USB-root
`adbtoggle_flag` as a documented method.

### Bar 9.1 relevance

Project hardware records already establish root SSH, shell and SFTP on Bar 9.1.
ADB might provide a second transport if an appropriate daemon and USB device
interface exist, but no BAR9.1 ADB support was established in this investigation.
It does not inherently provide more privileges or DSP controls than root SSH,
and does not imply Android application/framework availability. The existing
records describe embedded ARM Linux without a normal APK framework.

The [firsthand Bar 9.1 SSH investigation](https://touch-max.ru/vzlom/zapusk-ssh-na-proshivke-jbl-9-1)
identifies MT8531 and a UART console, plus the AutoScript path already used by
this project. Do not transfer MT8518/WAMP factory procedures from newer bars.
A read-only audit over existing 9.1 SSH should check daemon binaries/startup
references, running processes, USB controller/gadget capability and current
listeners before considering enabling anything. ADB would only be a recovery
channel if it remains available independently of the failure being recovered.
It is not an established bootloader/unbrick interface.

## Firmware recovery and native follow-up completed

The earlier acquisition/tool blockers were resolved in this session. The full
OTA1 archive was recovered through exact Wayback range requests, its pinned
SHA-256 verified, and REA/Ghidra installed and used. See [ADB findings](ADB-FINDINGS.md)
for script observations, native Evidence IDs and current-firmware limitations.
No new ADB flag was written to the flash or the soundbar.
