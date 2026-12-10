# Power behaviour

`ComputerSystem.Reset` returns HTTP 204 and the state machine continues. Ironic polls `PowerState`. The MQTT switch is the command to the plug. The two differ when a graceful action still has mains applied.

The power state is kept in memory. Until a mains reading or a reset arrives, a process start does not publish the switch, so a proxy restart does not by itself change the retained command. `PowerState` starts at `Off`.

Defaults are `powerOnDelay` 4s, `forceOffDelay` 2s, `gracefulShutdownDelay` 30s, `cycleOffDelay` 8s, and `gracefulRestartDelay` 20s.

| ResetType | Starting state | Plug | PowerState |
|---|---|---|---|
| `On`, `ForceOn` | `Off` | `ON` immediately | `PoweringOn` for 4s, then `On` |
| `On`, `ForceOn` | `On` | unchanged | HTTP 204, stays `On` |
| `ForceOff` | `On` | `OFF` immediately | `PoweringOff` for 2s, then `Off` |
| `ForceOff` | `Off` | unchanged | HTTP 204, stays `Off` |
| `GracefulShutdown` | `On` | stays `ON` for 30s, then `OFF` | stays `On` for 30s, then `PoweringOff` for 2s, then `Off` |
| `GracefulShutdown` | `Off` | unchanged | HTTP 204 |
| `ForceRestart`, `PowerCycle` | `On` | `OFF` immediately, stays `OFF` for 8s, then `ON` | `Off` for 8s, then `PoweringOn` for 4s, then `On` |
| `ForceRestart`, `PowerCycle` | `Off` | same sequence as `On` from `Off` | same sequence as `On` from `Off` |
| `GracefulRestart` | `On` | stays `ON` for 20s, then `OFF` for 8s, then `ON` | `Off` from the moment the reset is accepted, then `PoweringOn`, then `On` |
| `GracefulRestart` | `Off` | same sequence as `On` from `Off` | same sequence as `On` from `Off` |

`GracefulRestart` reports `Off` while the plug is still on. Current Ironic treats `PoweringOff` as power on, so a `PoweringOff` report would end the reboot wait before the plug cycles. `Off` keeps the conductor polling until the machine is commanded back on.

The plug cannot send an ACPI power-button event. `GracefulShutdown` and `GracefulRestart` use a delay and then remove mains. The graceful shutdown delay is the stand-in for an operating-system shutdown.

A second request with the same action name, while that transition is running, returns HTTP 204 and leaves the timer. A different `ResetType` cancels the timer and starts its own sequence. `PushPowerButton`, `Nmi`, and the sleep `ResetType` values return HTTP 400.

When `PowerState` reaches `On` after a reset, a boot override of `Once` is cleared to `Disabled` / `None`. `Continuous` is left as stored. The proxy records the override so Ironic can read it back. Firmware boot order stays the order set in the firmware setup. See [firmware](firmware.md).

If `[conductor] power_state_change_timeout` is set in Ironic, set it above `gracefulShutdownDelay` + `forceOffDelay`. `GracefulShutdown` leaves `PowerState` at `On` for the graceful delay, and the conductor keeps polling until it sees `Off`.

## Blueprint timing

The blueprint waits `debounce_seconds` (default 1), then reads the switch again. It turns the plug off, or turns it on after the plug has been off for `minimum_off_seconds` (default 5), only when the switch still asks for that state. A mains publish does not cancel that wait.

Keep the debounce shorter than `cycleOffDelay`. An off pulse shorter than the debounce is absorbed and the plug stays closed. The off gap the machine sees is the longer of `cycleOffDelay` and `minimum_off_seconds`.

## Mains readings

The Mains binary sensor is the power-good signal. The blueprint publishes the smart-plug state there. The proxy subscribes. See [Home Assistant](home-assistant.md) for the topic.

The proxy ignores a repeated reading. It ignores a reading that still shows the old contact after a command has asked for the other one, and the power timer keeps running. A reading that matches the command confirms that the plug moved. A reading that changes after the two matched is someone else changing the plug. The proxy cancels its timer and follows the contact. It publishes the switch to that same contact, so the blueprint does not drive the plug back.

Power loss reports `Off` at once. `PoweringOff` would still look like power-on to current Ironic. Mains applied to a machine that is not `On` report `PoweringOn` for `powerOnDelay`, then `On`. A `Once` boot override is cleared when that `On` is reached.

The first reading after a process start is not a new boot. If the plug is already `ON`, `PowerState` becomes `On` immediately, the switch is published to match, and the boot override is left as stored.
