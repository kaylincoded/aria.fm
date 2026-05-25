import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { Trash2 } from "lucide-react";
import { addCreatedPlaylistWithUris } from "./addToPlaylist";
import * as backend from "./backend";
import { formatError } from "./format";
import { dropPlaylist } from "./userContext";
import { Toggle } from "../components/Toggle";
import { useToast } from "../components/Toast";
import type { Playlist } from "../types/spotify";

// Events the open PlaylistPage listens for so its header reflects an
// edit / delete without a refetch — the detail carries the new values.
export const PLAYLIST_CHANGED = "aria:playlist-changed";
export const PLAYLIST_DELETED = "aria:playlist-deleted";

export interface PlaylistChangedDetail {
  id: string;
  name: string;
  description: string;
  public: boolean;
}

interface PlaylistOpsCtx {
  // Open the edit-details modal for an owned playlist.
  editPlaylist: (p: Playlist) => void;
  // Open the delete (unfollow-own) confirmation for an owned playlist.
  deletePlaylist: (p: Playlist) => void;
}

const Ctx = createContext<PlaylistOpsCtx | null>(null);

export function usePlaylistOps(): PlaylistOpsCtx {
  const c = useContext(Ctx);
  if (!c) throw new Error("usePlaylistOps() outside <PlaylistOpsProvider>");
  return c;
}

// Module-level trigger for the "+ New playlist" name prompt, registered
// by the mounted provider. Lets the track menu's add-to-playlist submenu
// open the prompt without threading a callback through every page that
// builds a track menu. uris seed the new playlist on create.
let openNewPlaylistPrompt: ((uris: string[]) => void) | null = null;

export function requestNewPlaylist(uris: string[]): void {
  openNewPlaylistPrompt?.(uris);
}

// PlaylistOpsProvider owns the edit-details modal + delete confirmation
// for owned playlists, triggered from the playlist context menu. Mount
// once at the app root (sibling to ContextMenuProvider).
export function PlaylistOpsProvider({ children }: { children: ReactNode }) {
  const toast = useToast();
  const [editing, setEditing] = useState<Playlist | null>(null);
  const [deleting, setDeleting] = useState<Playlist | null>(null);
  // Pending "+ New playlist": the track URIs to seed the new playlist
  // with once the user names it.
  const [creating, setCreating] = useState<string[] | null>(null);

  const editPlaylist = useCallback((p: Playlist) => setEditing(p), []);
  const deletePlaylist = useCallback((p: Playlist) => setDeleting(p), []);
  const value = useMemo(
    () => ({ editPlaylist, deletePlaylist }),
    [editPlaylist, deletePlaylist],
  );

  // Register the module-level new-playlist trigger for the lifetime of
  // the provider.
  useEffect(() => {
    openNewPlaylistPrompt = (uris: string[]) => setCreating(uris);
    return () => {
      openNewPlaylistPrompt = null;
    };
  }, []);

  return (
    <Ctx.Provider value={value}>
      {children}
      {editing && (
        <EditDetailsModal
          playlist={editing}
          onClose={() => setEditing(null)}
          toast={toast.push}
        />
      )}
      {deleting && (
        <DeleteConfirm
          playlist={deleting}
          onClose={() => setDeleting(null)}
          toast={toast.push}
        />
      )}
      {creating && (
        <NewPlaylistModal
          uris={creating}
          onClose={() => setCreating(null)}
          toast={toast.push}
        />
      )}
    </Ctx.Provider>
  );
}

function NewPlaylistModal({
  uris,
  onClose,
  toast,
}: {
  uris: string[];
  onClose: () => void;
  toast: (msg: string, kind?: "info" | "error") => void;
}) {
  const [name, setName] = useState("New Playlist");
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const create = async () => {
    const trimmed = name.trim();
    if (!trimmed || creating) return;
    setCreating(true);
    try {
      await addCreatedPlaylistWithUris(trimmed, uris, toast);
      onClose();
    } finally {
      setCreating(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/60 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label="New playlist"
        className="relative w-[420px] max-w-[90vw] bg-card border border-border rounded-lg shadow-2xl p-5 flex flex-col gap-4"
        onClick={(e) => e.stopPropagation()}
      >
        <h2 className="text-sm font-medium text-foreground/90">New playlist</h2>
        <label className="flex flex-col gap-1">
          <span className="text-[10px] uppercase tracking-widest text-muted-foreground/70">
            Name
          </span>
          <input
            autoFocus
            value={name}
            onChange={(e) => setName(e.target.value)}
            onFocus={(e) => e.target.select()}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void create();
              }
            }}
            className="px-3 py-2 bg-secondary/40 border border-border rounded text-sm focus:border-muted-foreground/40"
          />
        </label>
        <div className="flex justify-end gap-2">
          <button
            onClick={onClose}
            className="px-3 py-1.5 text-xs text-muted-foreground/80 hover:text-foreground transition"
          >
            Cancel
          </button>
          <button
            onClick={create}
            disabled={creating || !name.trim()}
            className="px-4 py-1.5 text-xs bg-primary hover:bg-primary/90 text-primary-foreground rounded-full disabled:opacity-40 transition"
          >
            {creating ? "Creating…" : "Create"}
          </button>
        </div>
      </div>
    </div>
  );
}

function EditDetailsModal({
  playlist,
  onClose,
  toast,
}: {
  playlist: Playlist;
  onClose: () => void;
  toast: (msg: string, kind?: "info" | "error") => void;
}) {
  const [name, setName] = useState(playlist.name);
  const [description, setDescription] = useState(playlist.description ?? "");
  const [isPublic, setIsPublic] = useState(playlist.public);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const save = async () => {
    const trimmed = name.trim();
    if (!trimmed || saving) return;
    setSaving(true);
    try {
      await backend.ChangePlaylistDetails(
        playlist.id,
        trimmed,
        description,
        isPublic,
      );
      window.dispatchEvent(
        new CustomEvent<PlaylistChangedDetail>(PLAYLIST_CHANGED, {
          detail: { id: playlist.id, name: trimmed, description, public: isPublic },
        }),
      );
      toast("Playlist updated", "info");
      onClose();
    } catch (e) {
      toast(formatError(e, "Couldn't update playlist"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/60 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label="Edit playlist details"
        className="relative w-[460px] max-w-[90vw] bg-card border border-border rounded-lg shadow-2xl p-5 flex flex-col gap-4"
        onClick={(e) => e.stopPropagation()}
      >
        <h2 className="text-sm font-medium text-foreground/90">Edit details</h2>
        <label className="flex flex-col gap-1">
          <span className="text-[10px] uppercase tracking-widest text-muted-foreground/70">
            Name
          </span>
          <input
            autoFocus
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="px-3 py-2 bg-secondary/40 border border-border rounded text-sm focus:border-muted-foreground/40"
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-[10px] uppercase tracking-widest text-muted-foreground/70">
            Description
          </span>
          <textarea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            rows={3}
            className="px-3 py-2 bg-secondary/40 border border-border rounded text-sm resize-none focus:border-muted-foreground/40"
          />
        </label>
        <div className="flex items-center justify-between gap-2 text-sm text-foreground/90">
          <span>Public playlist</span>
          <Toggle
            checked={isPublic}
            onChange={setIsPublic}
            label="Public playlist"
          />
        </div>
        <div className="flex justify-end gap-2 mt-1">
          <button
            onClick={onClose}
            className="px-3 py-1.5 text-xs text-muted-foreground/80 hover:text-foreground transition"
          >
            Cancel
          </button>
          <button
            onClick={save}
            disabled={saving || !name.trim()}
            className="px-4 py-1.5 text-xs bg-primary hover:bg-primary/90 text-primary-foreground rounded-full disabled:opacity-40 transition"
          >
            {saving ? "Saving…" : "Save"}
          </button>
        </div>
      </div>
    </div>
  );
}

function DeleteConfirm({
  playlist,
  onClose,
  toast,
}: {
  playlist: Playlist;
  onClose: () => void;
  toast: (msg: string, kind?: "info" | "error") => void;
}) {
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const confirm = async () => {
    if (deleting) return;
    setDeleting(true);
    try {
      await backend.UnfollowPlaylist(playlist.id);
      dropPlaylist(playlist.id);
      window.dispatchEvent(
        new CustomEvent<{ id: string }>(PLAYLIST_DELETED, {
          detail: { id: playlist.id },
        }),
      );
      toast("Playlist deleted", "info");
      onClose();
    } catch (e) {
      toast(formatError(e, "Couldn't delete playlist"));
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/60 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label="Delete playlist"
        className="relative w-[400px] max-w-[90vw] bg-card border border-border rounded-lg shadow-2xl p-5 flex flex-col gap-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2 text-destructive">
          <Trash2 size={16} />
          <h2 className="text-sm font-medium">Delete playlist</h2>
        </div>
        <p className="text-sm text-muted-foreground/90">
          Delete <span className="text-foreground">{playlist.name}</span>? This
          removes it from your library. Spotify keeps it recoverable for a
          while from the web player.
        </p>
        <div className="flex justify-end gap-2">
          <button
            onClick={onClose}
            className="px-3 py-1.5 text-xs text-muted-foreground/80 hover:text-foreground transition"
          >
            Cancel
          </button>
          <button
            onClick={confirm}
            disabled={deleting}
            className="px-4 py-1.5 text-xs bg-destructive hover:bg-destructive/90 text-destructive-foreground rounded-full disabled:opacity-40 transition"
          >
            {deleting ? "Deleting…" : "Delete"}
          </button>
        </div>
      </div>
    </div>
  );
}
