// UX-3 — crash-safe draft recovery for the text editor.
//
// The editor already guards in-app navigation (dirty indicator + save-on-exit
// prompt), but a tab close or browser crash still loses unsaved edits. This
// module persists the working copy to localStorage as the user types and, on
// reopening the same file, offers to restore a draft that is newer than what
// was saved. Drafts are cleared on a successful save.
//
// Everything is best-effort: localStorage may be unavailable (private mode,
// blocked storage, quota) and every access is wrapped so the editor keeps
// working regardless.

const PREFIX = "filestash_draft:";

// draftKey derives the storage key for a file. `id` should be something stable
// and unique per file (the download URL is a good choice).
export function draftKey(id) {
    return PREFIX + String(id || "");
}

// shouldOfferRestore decides whether a stored draft is worth restoring: it must
// exist, be a non-empty string, and differ from the content that was loaded
// from the server (otherwise there is nothing new to recover). Pure — no DOM,
// no storage — so it is unit-testable on its own.
export function shouldOfferRestore(draft, savedContent) {
    if (!draft || typeof draft.content !== "string") return false;
    if (draft.content === "") return false;
    if (draft.content === savedContent) return false;
    return true;
}

export function saveDraft(id, content) {
    try {
        window.localStorage.setItem(draftKey(id), JSON.stringify({
            content: content,
            savedAt: Date.now(),
        }));
    } catch (err) { /* storage full / blocked — not fatal */ }
}

export function loadDraft(id) {
    try {
        const raw = window.localStorage.getItem(draftKey(id));
        if (!raw) return null;
        const d = JSON.parse(raw);
        if (!d || typeof d.content !== "string") return null;
        return d;
    } catch (err) {
        return null;
    }
}

export function clearDraft(id) {
    try {
        window.localStorage.removeItem(draftKey(id));
    } catch (err) { /* ignore */ }
}
