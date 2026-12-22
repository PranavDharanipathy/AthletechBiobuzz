---
name: loop-timing-dt
description: Variable loop time (dt), jitter, spikes, latency and stale reads on the Control Hub, and how to write controllers, filters and timers that stay right when dt changes. Use when writing any loop math (integrals, derivatives, filters, rate limits, timers) or when loop time is slow/spiky.
when_to_use: "dt", "loop time", "Hz", jitter, lag, stale reads, bulk caching, timers late, controller fine in sim but not on robot.
---

# Loop timing and dt

## This robot, measured
- Loop 29-31 ms median (~33 Hz), p95 ~42-47, p99 ~49-61, worst 77-150 ms (GC, I2C, file I/O, Wi-Fi). Plan for p99, survive the max.
- Delays: drive command->motion ~170 ms; turret ~120 ms (caps tracking near 50% of loops within 2 deg); hub velocity is a 50 ms
  count read ~35 ms late; turret servos ignore commands ~1.1 s after START.
- Battery read 2.54 ms; I2C reads (Pinpoint, color/distance) cost ms each and aren't covered by bulk caching.
- Background hardware threads failed (Blaze: lab Hz didn't hold). Hub transactions are serialized: threads don't speed hardware.

## Rules
1. **Measure dt every loop** with `Utility/Clock.seconds()` (nanoTime; sim-safe). Never assume a constant dt in math.
   `loop_margin.py step --assume-dt` shows what a fixed-dt integral does under jitter.
2. **Integrals:** `i += e * dt` with measured dt, clamp |i|, and clamp dt (e.g. to 0.1 s) so one 150 ms spike can't dump a huge step.
3. **Derivatives:** divide by measured dt; prefer derivative of measurement (not error) to avoid setpoint kicks; low-pass it.
   On a 33 Hz loop, a raw derivative of an encoder is mostly quantization noise.
4. **Filters:** EMA alpha from dt: `alpha = 1 - exp(-dt / tau)`. A fixed alpha makes the cutoff move with loop time.
5. **Timers and rate limits** in seconds from the clock, never in loop counts.
6. **Latency compensation:** predict the measurement forward by the known delay (`TURRET_PREDICT_SECONDS`, the flywheel observer
   carries the hub's 35 ms-late reading to now). Lead feedforward by the actuator delay (`TURRET_FEED_LEAD_SECONDS` 0.12).
7. **Every hardware call costs**: one read per device per loop (bulk caching: `LynxModule` BulkCachingMode MANUAL + clear once;
   `HardwareMonitor.get().update()` at the top of every loop). Write only when the value changes (Monitored wrappers help).
8. **No per-loop allocation** in hot paths (GC pauses = the 77-150 ms spikes). Reuse arrays; no streams/boxing/String.format per loop.
9. **One low-priority I/O thread max per job**, never hardware calls off the main thread (AGENTS conventions).
10. **Gains vs delay:** phase lost to delay = 360 * f * delay deg. With 0.12-0.17 s delay, crossover above ~1 Hz rings.
    Check: `python -I .claude/skills/control-theory/scripts/loop_margin.py margins ... --dead 0.12 --dt 0.029 0.049 0.077`.

## Measure
- `python -I .claude/skills/vibration-noise/scripts/signal_stats.py dt run.csv --t time.t` (csv from `tools/robot_log.py csv RUN -c time.t,...`).
- `tools/robot_log.py summary RUN` reports loop stats; the DS "Loop" line (`TickRateChecker`) shows last/avg/worst-5 s.
- Sim: `sim loop` / `predict loop` (`LoopTimingModel`) put loop parts into the profile's `control.*`.
