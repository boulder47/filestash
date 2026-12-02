import { createElement } from "../../lib/skeleton/index.js";
import rxjs, { effect, preventDefault } from "../../lib/rx.js";
import { qs } from "../../lib/dom.js";
import { MODAL_RIGHT_BUTTON } from "../../components/modal.js";
import t from "../../locales/index.js";

// Prompts for a destination directory and resolves to the entered path
// (or never resolves if cancelled / unchanged). Mirrors modal_rename.js.
// `label` lets the same picker serve Move and Copy ("Move to" / "Copy to").
export default function(render, currentDir, label) {
    label = label || t("Move to");
    return document.body.classList.contains("touch-yes")
        ? renderMobile(render, currentDir, label)
        : renderDesktop(render, currentDir, label);
}

function renderDesktop(render, currentDir, label) {
    const $modal = createElement(`
        <div>
            <label for="modal-move-input">${label}:</label>
            <form style="margin-top: 10px;">
                <input id="modal-move-input" class="component_input" type="text" autocomplete="off" value="">
                <div class="modal-error-message"></div>
            </form>
        </div>
    `);
    const ret = new rxjs.Subject();
    const $input = qs($modal, "input");
    const pressOK = render($modal, function(id) {
        const value = $input.value.trim();
        if (id !== MODAL_RIGHT_BUTTON) {
            return;
        } else if (!value || value === currentDir) {
            qs($modal, ".modal-error-message").textContent = t("Not Valid");
            return ret.toPromise();
        }
        ret.next(value);
        ret.complete();
    }).bind(null, MODAL_RIGHT_BUTTON);

    $input.value = currentDir;
    $input.focus();

    effect(rxjs.fromEvent(qs($modal, "form"), "submit").pipe(
        preventDefault(),
        rxjs.tap(pressOK),
    ));
    return ret.toPromise();
}

function renderMobile(_, currentDir, label) {
    return new Promise((done) => {
        const value = window.prompt(label, currentDir);
        if (!value || value === currentDir) {
            return;
        }
        done(value);
    });
}
