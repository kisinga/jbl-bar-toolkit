# Readiness (experimental)

The state's `ready` says whether the bar is on and settled: the remote has
nothing left to do that would cut or change the sound. Automations can wait
for it before they play something, and see what is still going on.

```json
"ready": {"ready": false, "pending": ["wake", "eq"]}
"ready": {"ready": true, "after_play": ["eq"], "since_ms": 1796290000000}
```

The firmware gives no such signal itself. Its power flag reads On early in a
wake, while the sound mode, the amplifiers and the remote's own work are still
settling. Nothing known tells when the wireless rears and subwoofer have
joined, so `ready` only covers what the remote can see and does.

## Pending

Each part is listed while it runs or is due, in this order:

| Part | Meaning |
|---|---|
| `power` | in standby, starting or unavailable (alone) |
| `mode` | the firmware's sound mode is neither Standard nor Smart yet, as in the first seconds of a wake |
| `wake` | the wake automation checks the mode, or is about to select Standard (its gesture holds Mute) |
| `control` | a control runs: from the page or Home Assistant, or a background one (the Standard gesture, the Front EQ applied again) |
| `announcement` | an [announcement](ANNOUNCEMENTS.md) plays, or waits to put the bar back |
| `timer_sound` | a [timer](TIMERS.md) chime rings |
| `eq` | the Front EQ is updated, or the kept EQ is about to be applied again (about 2.2 s muted) |
| `center` | a saved center level still has its wake passes to write (4 s and 15 s after the wake) |
| `bass` | the bass offset counts its stable samples before a write |
| `settling` | nothing else is pending, for less than 3 s |

`ready` turns true once nothing has been pending for 3 s. `since_ms` says since
when (Unix ms). The monitors sample every one or two seconds, so a part about
to start (the Front EQ's next pass right after Standard is restored, say) is
seen within that time.

## After play

`after_play` lists what still happens once audio plays. These parts do not
hold `ready` back, since nothing would end them before audio plays:

- `eq`: the kept Front EQ waits for Standard audio on its route. Bluetooth that is not playing does not qualify. It is then applied about 6 s after the audio starts, about 2.2 s muted. It is the same for an EQ turned off while it could not be removed. In Smart Mode the EQ waits for Standard instead, and it is not listed.
- `bass`: the bass offset waits for an audio route in Standard Mode.

## Typical wake

With automatic Standard Mode and a kept Front EQ (Standard was restored about 8–9 s after the wake on the owner's bar, 4 November 2026):

1. `power`;
2. `mode`, `wake`;
3. `wake`, `control` while Standard is selected;
4. `settling`;
5. ready, with `after_play: ["eq"]`. When audio plays, `eq` is pending, then `control` while the EQ is applied (about 8 s), and the bar is ready again.

With a center level set, `center` holds `ready` back until 15 s after the
wake.

## Home Assistant

The [Home Assistant integration](https://github.com/naonak/jbl-bar-toolkit-ha)
(0.16.0 and later) shows it as the binary sensor *Ready*, with `pending`,
`after_play` and `since` as attributes. Its *Bar events* entity fires `ready`
each time the bar becomes ready.

## Tests

`readiness_test.go` covers:
- the 3 s settle, and starting over when something is pending again;
- the wake automation's settled statuses;
- each part from the bar: power, mode, wake, gesture, Front EQ due, updating or waiting for audio or Standard, center passes (done, after a firmware restart, failing, original level), bass offset counting, waiting, paused or applied;
- the order of the parts;
- the remote's own parts: timer chime, announcement, and a state that could not be read;
- the kept EQ no longer due once an EQ is applied or forgotten.

A page check covers the *Sound settled* line in the device details.
