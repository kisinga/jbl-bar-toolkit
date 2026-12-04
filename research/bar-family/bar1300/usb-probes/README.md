# USB observation probes

These are unqualified guesses, not a BAR 1300 installer. No hardware run yet.
Build without touching any drive:

```
python3 research/bar-family/bar1300/usb-probes/build.py build/bar1300-usb-probes
```

The output directory must not already exist. Existing archives are preserved.
Use a separate clean FAT32 stick, at most 64 GB. Extract ONE archive into its
root. Never merge with the Bar 9.1 installer or firmware-update files.

| Archive | Hypothesis |
| --- | --- |
| 00-passive | Observe spontaneous file creation without any execution trigger |
| 01-cli through 04-cli | Bar 9.1 CLI command-file syntax might exist; four guessed mount paths |
| 05-autorun.sh | A conventional lowercase autorun hook might exist |
| 06-autoexec.sh | An autoexec hook might exist |
| 07-AutoRun.sh | A mixed-case autorun hook might exist |

Start with 00, then try each independently on the awake bar. Record the exact
archive, display changes and insertion/removal times. Allow about 30 seconds
for each trial; this is a suggested observation window, not a known device
requirement. Do not press update/reset combinations or power-cycle for these
initial trials. Return the drive to the computer and preserve any new files.
No output is inconclusive. Boot-only hooks remain untested by awake insertion.

If execution works, BAR1300-RESULT/observations.txt contains a completion marker,
identity, bounded reads of selected system/proc files, network addresses and
bounded top-level filename listings. The collector sends no network requests,
starts no services, and writes only to an existing marked /dev/sd* or /dev/usb*
mount. Those device-name assumptions can also cause a false negative. Commands
are ordinary local reads, but no hard execution deadline is enforced. It does
not deliberately change internal files; incidental firmware logging is outside
its control. Keep results private: addresses, identifiers and filenames may
appear. Preserve/remove the result directory on the computer before repeating;
its existence prevents overwrite and another capture.

See ../ONLINE-LEADS.md for evidence-backed alternatives. The script-hook guesses
are preserved separately from those findings.
