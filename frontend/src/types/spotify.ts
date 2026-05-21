// Mirrors pkg/types/spotify.go. Keep field names + JSON tags in sync.

export interface Artist {
  id: string;
  name: string;
  uri: string;
}

export interface Image {
  url: string;
  width: number;
  height: number;
}

export interface Album {
  id: string;
  name: string;
  uri: string;
  images: Image[];
}

export interface Track {
  id: string;
  name: string;
  uri: string;
  duration_ms: number;
  explicit: boolean;
  artists: Artist[];
  album: Album;
  preview_url?: string;
  track_number: number;
}

export interface Device {
  id: string;
  name: string;
  type: string;
  is_active: boolean;
  is_restricted: boolean;
  is_private_session: boolean;
  volume_percent: number;
}

export interface PlaybackState {
  device: Device;
  repeat_state: string;
  shuffle_state: boolean;
  is_playing: boolean;
  progress_ms: number;
  item: Track | null;
}
