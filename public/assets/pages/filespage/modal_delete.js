import { createElement } from "../../lib/skeleton/index.js";
import rxjs, { effect, preventDefault } from "../../lib/rx.js";
import { qs } from "../../lib/dom.js";
import { MODAL_RIGHT_BUTTON } from "../../components/modal.js";
import t from "../../locales/index.js";

// The word the user types to confirm a deletion. Compared case-insensitively.
const CONFIRM_WORD = "confirm";

// opts: { name, count } — `name` is the single item's basename (full, not
// truncated); for a multi-selection pass `count` instead.
export default function(render, opts = {}) {
    return document.body.classList.contains("touch-yes")
        ? renderMobile(render, opts)
        : renderDesktop(render, opts);
}

function titleText({ name, count }) {
    if (count && count > 1) return t("Removing {{VALUE}} items", String(count));
    return t("Removing") + " ";
}

function renderDesktop(render, opts) {
    const $modal = createElement(`
        <div class="modal_delete">
            <div class="modal_delete--title"><span class="no-select" data-bind="title"></span><span class="modal_delete--name" data-bind="name"></span></div>
            <label for="modal-delete-input" class="no-select">${t("Type \"{{VALUE}}\" to continue", CONFIRM_WORD)}</label>
            <form style="margin-top: 10px;">
                <input id="modal-delete-input" class="component_input" type="text" autocomplete="new-password" value="" aria-label="${t("Type \"{{VALUE}}\" to continue", CONFIRM_WORD)}">
                <div class="modal-error-message"></div>
            </form>
        </div>
    `);
    qs($modal, `[data-bind="title"]`).textContent = titleText(opts);
    // Full name as plain text (no truncation, no HTML injection).
    if (!(opts.count && opts.count > 1) && opts.name) {
        qs($modal, `[data-bind="name"]`).textContent = "«" + opts.name.replace(new RegExp("/$"), "") + "»";
    }

    const ret = new rxjs.Subject();
    const $input = qs($modal, "input");
    const isValid = () => $input.value.trim().toLowerCase() === CONFIRM_WORD;
    const pressOK = render($modal, (id) => {
        if (id !== MODAL_RIGHT_BUTTON) {
            return;
        } else if (!isValid()) {
            qs($modal, ".modal-error-message").textContent = t("Doesn't match");
            return ret.toPromise();
        }
        ret.next();
        ret.complete();
        return ret.toPromise();
    }).bind(null, MODAL_RIGHT_BUTTON);

    $input.focus();

    effect(rxjs.fromEvent(qs($modal, "form"), "submit").pipe(
        preventDefault(),
        rxjs.tap(pressOK),
    ));

    return ret.toPromise();
}

function renderMobile(_, opts) {
    return new Promise((done) => {
        const label = (opts.count && opts.count > 1)
            ? t("Removing {{VALUE}} items", String(opts.count))
            : t("Removing") + " " + (opts.name || "").replace(new RegExp("/$"), "");
        const value = window.prompt(label + "\n" + t("Type \"{{VALUE}}\" to continue", CONFIRM_WORD), "");
        if (!value || value.trim().toLowerCase() !== CONFIRM_WORD) {
            return;
        }
        done(null);
    });
}
