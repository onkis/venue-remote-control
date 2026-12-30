# 35: Channel EDIT View

**Phase:** Run. **Package:** `internal/mixer`, `internal/web`.

**2026-12-18:** selecting a channel and its EQ are now specs 42–46, with Mike's decision that the view follows the console's selection. What is left here is the input section and the dynamics.

**2026-12-30:** the dynamics are specs 49 (COMP) and 50 (GATE), and the input section is read and written by spec 48. Nothing is left here.

**2026-12-29:** the INPUT section's browser side is spec 48. This spec still covers reading and setting those fields on the console.

## Goal

Tap a scribble strip to edit that channel: input section, 4-band EQ, compressor/limiter, expander/gate.

## Behavior

- Opening EDIT selects the channel on the console (the FOH screen follows) and reads every field on its panel with spec 34's reader. The view stays in step while the channel remains selected; if the operator selects another channel, the view says so and offers to follow.
- **Input:** gain, 48V, pad, phase, HPF on/off and frequency, delay.
- **EQ:** in/out, four bands of gain, frequency and Q, drawn as a curve on `<canvas>` computed in the browser from the values. Dragging a band handle sends gain and frequency; pinch or a slider sets Q. Values are sent as typed fields, throttled as in spec 29.
- **Comp/Lim and Exp/Gate:** in/out, threshold, ratio, attack, release, and the other fields shown on the panel, as sliders with numeric entry. Gain-reduction meters are read from the panel when the poll includes it.
- Every write is read back, and the view shows the value the console reports.

## Acceptance

- Dry-run test: opening EDIT on the `inputs.png` frame returns the values shown there.
- Browser unit test: the EQ curve for known band values matches reference points.
- `--demo`: all controls work on iPad. On the console with Mike: one EQ band and the comp threshold on a spare channel.
