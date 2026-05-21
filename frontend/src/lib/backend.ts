import { Call } from "@wailsio/runtime";
import type { PlaybackState, Track } from "../types/spotify";

// Typed wrappers around Call.ByName for every aria.fm/app.App method.
// Mirrors wbit's pattern: this module is the ONLY place that calls
// Call.ByName directly. Pages/components import these wrappers.

const APP = "aria.fm/app.App";

export async function GetVersion(): Promise<string> {
  return Call.ByName(`${APP}.GetVersion`);
}

export async function SignIn(): Promise<void> {
  return Call.ByName(`${APP}.SignIn`);
}

export async function SignOut(): Promise<void> {
  return Call.ByName(`${APP}.SignOut`);
}

export async function IsSignedIn(): Promise<boolean> {
  return Call.ByName(`${APP}.IsSignedIn`);
}

export async function StartConnect(name: string): Promise<void> {
  return Call.ByName(`${APP}.StartConnect`, name);
}

export async function GetCurrentTrack(): Promise<Track | null> {
  return Call.ByName(`${APP}.GetCurrentTrack`);
}

export async function GetPlaybackState(): Promise<PlaybackState | null> {
  return Call.ByName(`${APP}.GetPlaybackState`);
}

export async function Pause(): Promise<void> {
  return Call.ByName(`${APP}.Pause`);
}

export async function Resume(): Promise<void> {
  return Call.ByName(`${APP}.Resume`);
}
