#!/usr/bin/env bash
# Resize probe for the stats spike (aria.fm-gt8g.3).
#
# Starts its own nested, headless sway (never the desktop's compositor),
# tiles the spike next to a foot window, drags the split in fast steps, and
# reads the spike's Wayland traffic (WAYLAND_DEBUG) and mygo's resize trace
# (MYGO_TRACE_RESIZE, the fork's) to count frames that lag the window's size.
# sway runs with -D txn-timeout=1 so it does not wait for the client before
# resizing, as Hyprland does not; it shows nothing stretched itself, so the
# metrics are protocol counts, not pixels.
#
# usage: cmd/stats-spike/resize-probe/probe.sh            (from the repo root)
# env:   PROBE_DRM_DEVICE  render node sway draws with (default: the first)
#        PROBE_STEPS       px per resize step (default "4 24 60")
#        PROBE_HZ          resize steps per second (default 180)
#        PROBE_RENDERERS   1 = GPU, 0 = MYGO_GPU=0 (default "1 0")
#        PROBE_KEEP        keep the work dir (logs) at the end
#
# Fails when a commit's buffer mismatches the acked size, a paint shows a
# frame of another size than the widget, or frames stay offloaded to a
# subsurface while the window resizes (more than the re-enable transitions).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
for tool in sway swaymsg foot python3; do
	command -v "$tool" >/dev/null || { echo "resize-probe: needs $tool" >&2; exit 2; }
done

work=$(mktemp -d "${TMPDIR:-/tmp}/resize-probe.XXXXXX")
pids=()
cleanup() {
	for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
	wait 2>/dev/null || true
	[ -n "${PROBE_KEEP:-}" ] && echo "resize-probe: logs in $work" || rm -rf "$work"
}
trap cleanup EXIT

(cd "$repo" && go build -o "$work/stats-spike" ./cmd/stats-spike)

cat >"$work/sway.conf" <<'EOF'
output HEADLESS-1 mode 2560x1440@180Hz position 0 0
default_border none
gaps inner 0
focus_follows_mouse no
EOF

export XDG_RUNTIME_DIR=${XDG_RUNTIME_DIR:-/run/user/$(id -u)}
dev=${PROBE_DRM_DEVICE:-$(ls /dev/dri/renderD* | head -1)}
(
	unset WAYLAND_DISPLAY DISPLAY HYPRLAND_INSTANCE_SIGNATURE SWAYSOCK
	export WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDER_DRM_DEVICE=$dev SWAYSOCK=$work/sway.sock
	exec sway -c "$work/sway.conf" -d -D txn-timeout=1 >"$work/sway.log" 2>&1
) &
pids+=($!)
display=
for _ in $(seq 100); do
	display=$(grep -o 'Running compositor on wayland display .wayland-[0-9]*' "$work/sway.log" 2>/dev/null | grep -o 'wayland-[0-9]*' | head -1 || true)
	[ -n "$display" ] && [ -S "$work/sway.sock" ] && break
	sleep 0.1
done
[ -n "$display" ] || { echo "resize-probe: sway did not start" >&2; tail "$work/sway.log" >&2; exit 2; }

WAYLAND_DISPLAY=$display foot -c /dev/null sleep 3600 >/dev/null 2>&1 &
pids+=($!)
sleep 0.7

hz=${PROBE_HZ:-180}
fail=0
printf '%-4s %-5s %s\n' gpu step metrics
for gpu in ${PROBE_RENDERERS:-1 0}; do
	for step in ${PROBE_STEPS:-4 24 60}; do
		log=$work/gpu$gpu-step$step.log
		env -u DISPLAY WAYLAND_DISPLAY="$display" GDK_BACKEND=wayland WAYLAND_DEBUG=1 MYGO_TRACE_RESIZE=1 \
			$([ "$gpu" = 0 ] && echo MYGO_GPU=0) "$work/stats-spike" >"$log" 2>&1 &
		spike=$!
		sleep 2.5
		TILED=1 python3 "$here/drive.py" "$work/sway.sock" "$step" "$hz" 1000 1600 2
		kill "$spike" 2>/dev/null || true
		wait "$spike" 2>/dev/null || true
		m=$(python3 "$here/parse.py" "$log" "$hz")
		printf '%-4s %-5s %s\n' "$gpu" "$step" "$m"
		python3 - "$m" <<'EOF' || fail=1
import json, sys
m = json.loads(sys.argv[1])
bad = []
if m["commits"] == 0: bad.append("no commits measured")
if m["mismatched_commits"]: bad.append(f'{m["mismatched_commits"]} commits mismatch the acked size')
if m["stale_texture_paints"]: bad.append(f'{m["stale_texture_paints"]} paints show a frame of another size')
if m["offload_content_ne_window"]: bad.append(f'{m["offload_content_ne_window"]} commits show an offloaded frame of another size')
if m["sub_commits_during_resize"] > 4: bad.append(f'{m["sub_commits_during_resize"]} offloaded frames while resizing')
if bad:
    print("  FAIL: " + "; ".join(bad))
    sys.exit(1)
EOF
	done
done
exit $fail
