// Talking to /backdrop from the picker (aria.fm-tdjj).
//
// Separate from the component so the failure paths can be tested without a
// DOM — vitest runs "node" here (vitest.config.ts), and these are the parts
// worth testing: what happens when the server refuses, and whether the reason
// it gave survives to the person who has to act on it.

import { BACKDROP_PATH } from "../backdropSource";

/** Mirrors internal/backdrop. Kept in step by hand; the UI states them. */
export const MAX_UPLOAD_BYTES = 16 << 20;
export const ACCEPTED_TYPES = "image/jpeg,image/png,image/gif";

export interface UploadResult {
  version: string;
  width: number;
  height: number;
  sourceWidth: number;
  sourceHeight: number;
}

/**
 * An upload that failed for a reason worth showing.
 *
 * The server answers every refusal with {"error": "..."} naming the rule that
 * was broken, so the picker never has to invent a message — and never shows
 * "something went wrong" for a file that was simply too big.
 */
export class BackdropError extends Error {}

type Fetcher = typeof fetch;

async function readError(res: Response): Promise<string> {
  try {
    const body = (await res.json()) as { error?: unknown };
    if (typeof body.error === "string" && body.error) return body.error;
  } catch {
    // A non-JSON body means something upstream of the handler answered.
  }
  return `the server refused that (${res.status})`;
}

export async function uploadBackdrop(
  file: File,
  fetcher: Fetcher = fetch,
): Promise<UploadResult> {
  // Checked here too, not only by the server. A 16 MB round trip to be told
  // it was 16 MB is a worse answer than an instant one, and on a slow link it
  // is a much worse answer.
  if (file.size > MAX_UPLOAD_BYTES) {
    throw new BackdropError(
      `that image is ${(file.size / (1 << 20)).toFixed(1)} MB, over the ${MAX_UPLOAD_BYTES >> 20} MB limit`,
    );
  }

  const form = new FormData();
  form.append("image", file);

  let res: Response;
  try {
    res = await fetcher(BACKDROP_PATH, { method: "POST", body: form });
  } catch {
    throw new BackdropError("could not reach aria.fm to save that");
  }
  if (!res.ok) throw new BackdropError(await readError(res));

  const body = (await res.json()) as Partial<UploadResult> & { ok?: boolean };
  if (!body.ok || typeof body.version !== "string") {
    throw new BackdropError("the upload finished but aria.fm did not confirm it");
  }
  return {
    version: body.version,
    width: body.width ?? 0,
    height: body.height ?? 0,
    sourceWidth: body.sourceWidth ?? 0,
    sourceHeight: body.sourceHeight ?? 0,
  };
}

export async function removeBackdrop(fetcher: Fetcher = fetch): Promise<void> {
  let res: Response;
  try {
    res = await fetcher(BACKDROP_PATH, { method: "DELETE" });
  } catch {
    throw new BackdropError("could not reach aria.fm to remove that");
  }
  if (!res.ok) throw new BackdropError(await readError(res));
}
