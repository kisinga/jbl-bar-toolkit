# BAR 1300 ADB findings, 2026-11-08

## Scope and identity

Owner reports BAR 1300 with no X/MK2 suffix. Installed firmware is unknown.
The remote sequence displays `NO ADBTOGGLE_FLAG` on that device. The combined
USB observation trial produced no collector receipt; it did not establish
execution of any guessed hook. Empty USB-root `ADBTOGGLE` was present.

The historical shared 800/1000/1300 OTA1 archive 23.16.21.80.00 was recovered
from the Wayback capture linked by [fj016's firsthand investigation](https://fj016.fr/blog/exploring-iot-jbl-wifi-speakers/).
Its full SHA-256 matches the previously pinned artifact:
`14a748acae0ac08d036d682fa7a93827a521a2a31b2e87b71e3d70741fa02e8c`.
ZIP CRC and the vendor update.zip MD5 checks passed. Detached signature retained,
not cryptographically verified. No image was flashed, booted or mounted.

## Direct firmware-script observations

| File | Static observation |
| --- | --- |
| `/sbin/interface_setup.sh` | Checks `/data/adb_enable`; when present, writes `idle`, waits 40 ms, then writes `device` to `/sys/devices/platform/mt_usb/swmode`. |
| `/sbin/adbd_srv.sh` | Sources `android-gadget-setup rndis_adb`, then invokes `/usr/bin/adbd`. |
| `/usr/bin/android-gadget-setup` | Its `rndis_adb` branch configures MediaTek USB VID `0x0E8D`, PID `0x2005`, an RNDIS function and an ADB FunctionFS function. Other script branches describe different USB configurations; these are not all enabled concurrently. |
| `/sbin/post_adbd.sh` | Checks `/data/network_adb`; otherwise attempts binding `musb-hdrc` as the gadget controller. |
| `/init.rc` | Contains startup actions for adbd_srv, post_adbd and interface_setup. This is startup code, not a captured boot trace. |

These establish a USB-device/ADB implementation in this historical image. They
do not establish the exposed connector, required cable wiring, authentication,
privileges, hardware operation, or the owner's current firmware behavior.
A USB mass-storage stick cannot itself act as an ADB computer client.

## Bounded negative searches

A read-only EXT parser inspected 4,475 regular files in system.ext4 and 1,115 in
recovery.ext4, with no reported scan errors or files exceeding the 128 MiB bound.
Literal byte needles included `adbtoggle`, `ADBTOGGLE`, `NO ADB`, `adb_enable`,
`AutoScript`, `autorun.sh`, and `autoexec.sh`. No toggle-flag/error string or
literal guessed script hook was found in those regular-file contents. This did
not recursively unpack nested archives, scan boot/MCU/companion images, or observe
runtime-generated text. Absence here does not prove absence on the device.

The actual `/data/adb_enable` references were found in boot scripts and several
binaries. A reference can select development logging or environment behavior;
it is not automatically a way to enable ADB.

## Evidence and reproducibility

Raw vendor files and full scan findings remain under ignored
`research/private/bar-family/`. Script identities are in
`evidence/adb-boot-scripts/identities.json`; scan reports are under
`evidence/adb-usb-system-scan/` and `evidence/adb-usb-recovery-scan/`.

REA 6.8.0 is installed privately with isolated Node 22.23.4, JDK 21.0.13+9 and
Ghidra 12.1.4. An ARM-native Ghidra decompiler was built from its bundled source.
All scoped Ghidra readiness checks passed. No agent registration was changed.
The local wrapper is `research/private/bar-family/tools/rea-6.8.0/rea`.

REA confirmed the `/data/adb_enable` defined string at `0x3333ec` in
`remote-debugging`, SHA-256
`1ede095e0cee5b85cc9ab2787fe80ac6c43d3ef94dd63408d051700237cc88a9`.
String Evidence: `ev_c0bfd7a7fc680b16763e1a929cd0de5d3157e6a40d5fe01109718d76baeb58af`.
The corrected exact-string xref resolves through `0x9675c` to
`RemoteDebugging::isTestDevice()` at `0x96580`. REA decompilation shows an
`access("/data/adb_enable", 0)` existence check in a classification path, alongside
serial-number and region checks. It does not create that file. The observed
caller, `handleMessage()` at `0x968ac`, uses the classification to populate an
`endUserDevice` response field. Thus this particular binary reference is not a
USB unlock or flag-provisioning route.

The same handler reads its firmware-version value from `/sw_version.txt` via a
command selecting the `firmware` line. This is a concrete identity-file candidate
for a future shell collector, not evidence that current USB probes can read it.

Native Evidence IDs:

- Exact string xrefs: `ev_3ef0e9a370166c1d5b546ed9e8aaf85e374fca3ab0950b2099401be1191838d4`
- Containing function: `ev_3ee1823d6d325250f82a43e6e1991ccc30d1dd527f470440170f152b9561fbe8`
- isTestDevice pseudocode: `ev_44e50c200be3c81e9315c5b2d66ce24b847c4da6d76e735d65816bafcc23a56b`
- handleMessage pseudocode: `ev_721442c629c07618ee14843a81af799d3795190fda5e27b2c9501a6bd6131f54`

Full outputs are under `evidence/remote-debugging-rea-followup2/`. This is static
native analysis, not an observed device boot or ADB connection.

## Remaining questions

- Locate the current firmware's exact `NO ADBTOGGLE_FLAG` handler and its gate.
- Determine whether service USB provisioning checks a filename, signed payload,
  device identity or another condition. No mechanism has been established.
- Trace enable/disable side effects and a verified restoration procedure before
  changing the device's internal markers.
- Determine whether ADB's USB interface is physically accessible and how it
  authenticates, without assuming a generic USB-A-to-A cable is appropriate.

## Follow-up: latest-version assumption and the actual button handler

The owner requested assuming latest firmware. The latest original-generation
release listed on [JBL's original 1300 release notes](https://support.harmanaudio.com/howto/bar-1300-1300x-software-update-release-notes-us/000043772.html)
is **25.52.31.80.00**, dated 2026-01-12. This is a working assumption, not an
observed device version. No latest-version image was acquired in this pass.
Public version/download searches found release notes but no matching payload.
The available native results below still belong to historical 23.16.21.80.00.

### Correction to the earlier handler search

The narrow initial searches missed the mixed-case exported `Key_ADBToggle`
symbol. Absence of the exact display error did not prevent locating an older
ADB handler. The full symbol is
`_ZN11AUIKeyEvent13Key_ADBToggleESt10shared_ptrIN8autobahn15wamp_event_implEE`.
REA decompiled its entry at **0xb3a08** in the pinned audio-ui binary
(SHA-256 `13ca77508d7b3f93707c55edf7dd95fe8b51b8253f32934aef3c2f9da4efc93c`).

Observed historical function behavior:

1. Uses a steady-clock guard to limit repeated handling.
2. Reads `/sys/devices/platform/mt_usb/swmode` and searches for `device`.
3. If not in device mode, publishes `ADB ON` to
   `com.harman.mcu-cli.led.lcdis`, then writes idle/host/idle/device with
   100 ms pauses between transitions.
4. If already in device mode, publishes `ADB OFF`, then writes
   idle/device/idle/host with the same pauses.

No flag-file, flash-file, USB VID/PID, volume-label or signature check appears
in this function. No persistent marker write appears in it. This is bounded
function evidence, not proof that no checks exist earlier in another component.

REA followed references at 0x996d8/0x996e8 into `RegisterKeyMap()` at 0x98f58.
That function registers this handler with event name **`otgSwitch`**. Registration
is not proof of the physical remote sequence's complete upstream path, and is
not an exposed network API qualification. No event was sent to a device.

Native Evidence:

- Button handler: `ev_8eb2a61a5647cfefd6d0251a4ef6910a16c9543ddc02c2877eaeccff9c8469df`
- References: `ev_e0770f7efba4dcfbd1a67dd8d79be413ff56b7e8092ae8cb8c53cde1752a7ee5`
- Registration: `ev_86c84e79ffbd524bc33222df575f1e5e269434161b1cd6da1732b33979e9a420`

Private full results: `evidence/audio-ui-adb-rea/`, with exported `evidence.json`.

### Wider historical-image search

The follow-up scanned regular files with case-insensitive patterns and traversed
recognized nested ZIP, tar and gzip containers. It inspected 729,374,114 bytes
including expanded content and recorded 920 container observations (many are
ordinary gzip-compressed documentation files). This includes product configuration
tarballs, the nested Cast OTA ZIP, and raw MCU blobs in the filesystem. Two
embedded gzip candidate signatures in boot.img failed decompression; these were
false/unusable candidates rather than a complete boot-image interpretation.

The actual boot.img is a FIT/FDT image. Its declared LZ4 kernel and six device
trees were extracted offline; the legacy LZ4 kernel frame was subsequently
expanded separately, with its trailing expanded-size field verified. The kernel
scan record is under `evidence/boot-fit/kernel-scan.json`. No execution occurred.
The wider search found the mixed-case handler but not the exact toggle-flag
error. Compressed/encrypted formats not recognized by this bounded scanner and
runtime-generated text remain unqualified.

### Newer firmware acquisition lead

REA decompiled `wmota_request_check()` at 0x4b753a54 in the historical
`libwmota.so` (SHA-256
`eb023903609005b8517b8396d7071b12d00ddad6301885c79a9413dd46c14d8a`).
The function calls a signing helper, constructs an encoded check body, and sends
to `https://<configured endpoint>/check`. Header fields include accessKey,
nonce, projectId, timestamp and sign. Body fields include firmware version,
project, language, MAC and optional serial/device UID and image versions.
The hm-ota binary contains the production endpoint `ota.onecloud.harman.com`.
No signed request was sent, and no vendor credentials were extracted or used.

Evidence: `ev_a4e0ad2e2284b026962e5544c086b78736e4eb3047e25f04c839533fb84a40ff`.
This establishes the historical client mechanism, not a current server response
or an acquired latest image. The boot role-switch implementation plus the newer
observed error is consistent with a later toggle gate; the gate location and
special-USB validator are still unresolved. No USB clone is established.
