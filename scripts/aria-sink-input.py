#!/usr/bin/env python3
"""aria-sink-input.py — the sink-input index of aria.fm's playback stream.

Reads `pactl -f json list sink-inputs` on stdin and prints the index of the
first stream that is aria.fm's; prints nothing when there is none (and for
input that isn't JSON). live-proof-run.sh moves that stream onto its probe
sink (aria.fm-i24e.12).

The native app plays through ALSA. Under PipeWire's ALSA plugin its stream
carries no application.process.binary at all: it is named after the
program, node.name "alsa_playback.aria-fm" and application.name
"PipeWire ALSA [aria-fm]". The Electron app's stream (Chromium's PulseAudio
client) and pulseaudio's own ALSA plugin set application.process.binary.
Matching only that refused every native run with "aria-fm has no audio
stream" while the music played (2026-11-14).
"""
import json
import sys

PROGRAM = "aria-fm"


def is_aria(props):
    return (
        props.get("application.process.binary") == PROGRAM
        or props.get("node.name") == "alsa_playback." + PROGRAM
        or str(props.get("application.name", "")).endswith("[" + PROGRAM + "]")
    )


def main():
    try:
        inputs = json.load(sys.stdin)
    except ValueError:
        return 0
    for si in inputs if isinstance(inputs, list) else []:
        if is_aria(si.get("properties") or {}):
            print(si["index"])
            break
    return 0


if __name__ == "__main__":
    sys.exit(main())
