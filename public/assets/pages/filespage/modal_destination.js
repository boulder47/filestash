import { createElement } from "../../lib/skeleton/index.js";
import rxjs from "../../lib/rx.js";
import ajax from "../../lib/ajax.js";
import { qs, safe } from "../../lib/dom.js";
import { join, basename, forwardURLParams } from "../../lib/path.js";
import { MODAL_RIGHT_BUTTON } from "../../components/modal.js";
import { mkdir } from "./model_files.js";
import { clearCache } from "./cache.js";
import t from "../../locales/index.js";

const FOLDER_SVG = `<svg viewBox="0 0 24 24" width="16" height="16" fill="currentColor" aria-hidden="true"><path d="M10 4H4c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V8c0-1.1-.9-2-2-2h-8l-2-2z"/></svg>`;

const withURLParams = (url) => forwardURLParams(url, ["share"]);

function normalizeDir(p) {
    if (!p) return "/";
    if (p[0] !== "/") p = "/" + p;
    if (p.slice(-1) !== "/") p += "/";
    return p;
}

function parentOf(dir) {
    const trimmed = dir.replace(new RegExp("/$"), "");
    const idx = trimmed.lastIndexOf("/");
    return trimmed.slice(0, idx + 1) || "/";
}

// Suggest a name for a copy landing in the same folder: "report.pdf" ->
// "report copy.pdf", "photos/" -> "photos copy/".
export function copyName(name, isDir) {
    const stripped = name.replace(new RegExp("/$"), "");
    if (isDir) return stripped + " copy/";
    const dot = stripped.lastIndexOf(".");
    if (dot > 0) return stripped.slice(0, dot) + " copy" + stripped.slice(dot);
    return stripped + " copy";
}

/*
 * A non-blocking folder browser used to choose a destination for Copy/Move.
 * The caller passes:
 *   - mode:       "copy" | "move"  (affects wording + same-location handling)
 *   - startDir:   where to start browsing (server path, e.g. "/foo/")
 *   - name:       the single item's basename (null for a multi-selection)
 *   - isDir:      whether that single item is a directory
 *   - sourcePath: the single item's full path, to reject copying/moving onto itself
 *   - count:      number of selected items
 * It resolves to { dir, name } where `dir` is the chosen folder (server path,
 * trailing slash) and `name` is the (possibly edited) destination name, or null
 * for a multi-selection. It never resolves if the user cancels.
 */
export default function(render, opts) {
    const { mode = "copy", startDir = "/", name = null, isDir = false, sourcePath = null, count = 1 } = opts || {};
    const showName = count === 1 && name !== null;
    let browseDir = normalizeDir(startDir);

    const verb = mode === "copy" ? t("Copy") : t("Move");
    const whatLabel = count === 1 && name !== null
        ? `"${safe(name.replace(new RegExp("/$"), ""))}"`
        : `${count} ${count === 1 ? t("item") : t("items")}`;

    const $modal = createElement(`
        <div class="modal_destination">
            <div class="modal_destination--context no-select">
                <div class="modal_destination--what">${verb} ${whatLabel}</div>
                <div class="modal_destination--from">${t("from")} ${safe(parentOf(browseDir))}</div>
            </div>
            <div class="modal_destination--path">
                <button type="button" data-bind="up" title="${t("Parent directory")}" aria-label="${t("Parent directory")}">&#8593;</button>
                <span data-bind="breadcrumb" class="no-select"></span>
            </div>
            <div class="modal_destination--list" data-bind="list" role="listbox"></div>
            <div class="modal_destination--newfolder">
                <button type="button" data-bind="nf-toggle">+ ${t("New Folder")}</button>
                <form data-bind="nf-form" class="hidden">
                    <input data-bind="nf-input" class="component_input" type="text" autocomplete="off" placeholder="${t("Folder name")}">
                    <button type="submit" data-bind="nf-create">${t("Create")}</button>
                </form>
            </div>
            ${showName ? `
            <form data-bind="name-form" class="modal_destination--name">
                <label for="modal-destination-name" class="no-select">${t("Save as")}:</label>
                <input id="modal-destination-name" data-bind="name" class="component_input" type="text" autocomplete="off" value="">
            </form>` : ""}
            <div class="modal-error-message" data-bind="err"></div>
        </div>
    `);

    const $list = qs($modal, `[data-bind="list"]`);
    const $up = qs($modal, `[data-bind="up"]`);
    const $crumb = qs($modal, `[data-bind="breadcrumb"]`);
    const $err = qs($modal, `[data-bind="err"]`);
    const $nameInput = showName ? qs($modal, `[data-bind="name"]`) : null;

    const ret = new rxjs.Subject();
    const setErr = (m) => { $err.textContent = m || ""; };

    const renderPath = () => {
        $crumb.textContent = browseDir;
        $up.disabled = browseDir === "/";
    };

    let listSub = null;
    const navigateInto = (folderName) => {
        browseDir = browseDir + folderName + "/";
        renderPath();
        loadList();
    };
    function loadList() {
        setErr("");
        $list.replaceChildren(createElement(`<div class="modal_destination--msg no-select">${t("Loading")}...</div>`));
        if (listSub) listSub.unsubscribe();
        listSub = ajax({
            url: withURLParams(`api/files/ls?path=${encodeURIComponent(browseDir)}`),
            method: "GET",
            responseType: "json",
        }).subscribe({
            next: ({ responseJSON }) => {
                const dirs = (responseJSON.results || [])
                    .filter((f) => f.type === "directory")
                    .sort((a, b) => a.name.toLowerCase() < b.name.toLowerCase() ? -1 : 1);
                $list.replaceChildren();
                if (dirs.length === 0) {
                    $list.appendChild(createElement(`<div class="modal_destination--msg no-select">${t("No subfolders here")}</div>`));
                    return;
                }
                dirs.forEach((d) => {
                    const $row = createElement(`<button type="button" class="modal_destination--row" role="option">${FOLDER_SVG}<span></span></button>`);
                    qs($row, "span").textContent = d.name;
                    $row.addEventListener("click", () => navigateInto(d.name));
                    $list.appendChild($row);
                });
            },
            error: () => {
                $list.replaceChildren();
                setErr(t("Can't open this folder"));
            },
        });
    }

    // feature: navigate up
    $up.addEventListener("click", () => {
        if (browseDir === "/") return;
        browseDir = parentOf(browseDir);
        renderPath();
        loadList();
    });

    // feature: inline "New Folder"
    const $nfToggle = qs($modal, `[data-bind="nf-toggle"]`);
    const $nfForm = qs($modal, `[data-bind="nf-form"]`);
    const $nfInput = qs($modal, `[data-bind="nf-input"]`);
    $nfToggle.addEventListener("click", () => {
        $nfForm.classList.toggle("hidden");
        if (!$nfForm.classList.contains("hidden")) $nfInput.focus();
    });
    // Create `folder` under the current browseDir and step into it. Resolves
    // true on success (so the OK handler can then confirm into the new folder),
    // false otherwise (mkdir already surfaced a notification).
    const createFolder = (folder) => new Promise((resolve) => {
        if (!folder) { resolve(false); return; }
        if (folder.indexOf("/") !== -1) { setErr(t("Name can't contain the '/' character")); resolve(false); return; }
        const target = join(location.origin + browseDir, folder) + "/";
        mkdir(target).subscribe({
            next: () => {
                clearCache(browseDir); // so the main browser shows the new folder too
                $nfInput.value = "";
                $nfForm.classList.add("hidden");
                navigateInto(folder); // step into the folder just created
                resolve(true);
            },
            error: () => resolve(false),
        });
    });
    $nfForm.addEventListener("submit", (e) => {
        e.preventDefault();
        createFolder($nfInput.value.trim());
    });
    const pendingFolder = () => (!$nfForm.classList.contains("hidden") && $nfInput.value.trim()) || "";

    // feature: editable destination name (single-item copy/move)
    if (showName) {
        $nameInput.value = name.replace(new RegExp("/$"), "");
        $nameInput.addEventListener("input", () => setErr(""));
    }

    // Validate the name field (single-item) and resolve into the current
    // browseDir. Returns false (and shows an inline error) when not valid.
    const tryResolve = () => {
        let finalName = null;
        if (showName) {
            finalName = $nameInput.value.trim();
            if (!finalName) { setErr(t("Please enter a name")); return false; }
            if (finalName.indexOf("/") !== -1) { setErr(t("Name can't contain the '/' character")); return false; }
            const candidate = join(location.origin + browseDir, finalName) + (isDir ? "/" : "");
            if (sourcePath && candidate === sourcePath) {
                if (mode === "copy") {
                    $nameInput.value = copyName(finalName, isDir).replace(new RegExp("/$"), "");
                    $nameInput.focus();
                    setErr(t("A copy needs a different name — suggested one for you"));
                } else {
                    setErr(t("It's already in that folder"));
                }
                return false;
            }
        }
        ret.next({ dir: browseDir, name: finalName });
        ret.complete();
        return true;
    };

    const closer = render($modal, function(id) {
        if (id !== MODAL_RIGHT_BUTTON) return;
        // If the user typed a new folder name but didn't create it yet, treat
        // OK as "create it, step in, and confirm into it" — then resolve.
        const pending = pendingFolder();
        if (pending) {
            createFolder(pending).then((ok) => { if (ok) tryResolve(); });
            return ret.toPromise(); // stay open until created + resolved (or on failure)
        }
        tryResolve();
        return ret.toPromise();
    });

    // submit the name field with Enter
    if (showName) {
        qs($modal, `[data-bind="name-form"]`).addEventListener("submit", (e) => {
            e.preventDefault();
            closer(MODAL_RIGHT_BUTTON);
        });
    }

    renderPath();
    loadList();
    if (showName) { $nameInput.focus(); $nameInput.select(); }

    return ret.toPromise();
}
