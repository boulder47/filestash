import { createElement } from "../../lib/skeleton/index.js";
import rxjs from "../../lib/rx.js";
import { qs } from "../../lib/dom.js";
import { MODAL_RIGHT_BUTTON, MODAL_LEFT_BUTTON } from "../../components/modal.js";
import t from "../../locales/index.js";

/*
 * Shown before a Copy/Move when the chosen destination already contains an
 * item with the same name. Three outcomes:
 *   - right button (emphasis) -> "keepboth": save renamed copies (safe default)
 *   - left button             -> "overwrite": replace what's there
 *   - Esc / click-away        -> cancel (promise never resolves)
 * `names` is the list of colliding destination names (for the wording).
 */
export default function(render, { names = [] } = {}) {
    const n = names.length;
    const $modal = createElement(`
        <div class="modal_conflict">
            <div class="modal_conflict--title no-select" data-bind="title"></div>
            <div class="modal_conflict--detail no-select" data-bind="detail"></div>
        </div>
    `);
    qs($modal, `[data-bind="title"]`).textContent = n === 1
        ? t("\"{{VALUE}}\" already exists in this folder", names[0])
        : t("{{VALUE}} items already exist in this folder", String(n));
    qs($modal, `[data-bind="detail"]`).textContent = n === 1
        ? t("Keep both saves a renamed copy; Overwrite replaces the existing one.")
        : t("Keep both saves renamed copies; Overwrite replaces the existing ones.");

    const ret = new rxjs.Subject();
    render($modal, (id) => {
        if (id === MODAL_RIGHT_BUTTON) { ret.next("keepboth"); ret.complete(); }
        else if (id === MODAL_LEFT_BUTTON) { ret.next("overwrite"); ret.complete(); }
        // MODAL_QUIT: leave the promise pending -> treated as cancel
    });
    return ret.toPromise();
}
