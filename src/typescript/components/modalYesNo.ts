window.bootstrap = require("bootstrap/dist/js/bootstrap.bundle");
import DOMPurify from "dompurify";
import "../../scss/components/modalYesNo.scss"

// HTML Template:  {{template "modalYesNo" .}}

type ShowModalYesNoOptions = {
    centerContent?: boolean;
};

export function ShowModalYesNo(message: string, action: string, options?: ShowModalYesNoOptions): Promise<boolean> {
    document.getElementById("modalYesNoContent")!.textContent = message;
    return confirmAction(action, options);
}

export function ShowModalYesNoHTML(message: string, action: string): Promise<boolean> {
    document.getElementById("modalYesNoContent")!.innerHTML = DOMPurify.sanitize(message, {
        USE_PROFILES: {html: true}, ADD_ATTR: ["target"]
    });
    return confirmAction(action);
}

function confirmAction(action: string, options?: ShowModalYesNoOptions): Promise<boolean> {
    const dialog = document.getElementById("modalYesNo")!;
    const content = dialog.querySelector(".modal-content")!;
    const active = document.querySelector<HTMLElement>(".modal.show:not(#modalYesNo)");
    const current = active?.querySelector<HTMLElement>(".modal-content");
    const yes = document.getElementById("modalYesButton")!;
    const cancel = document.getElementById("modalNoButton")!;
    document.getElementById("modalYesNoBody")!.classList.toggle("modalYesNoBodyCentered", !!options?.centerContent);
    yes.textContent = action;
    return new Promise(resolve => {
        const previous = document.activeElement as HTMLElement | null;
        const finish = (confirmed: boolean) => {
            yes.onclick = cancel.onclick = null;
            active?.removeEventListener("hidden.bs.modal", dismiss);
            if (current) {
                current.hidden = false;
                dialog.querySelector(".modal-dialog")!.appendChild(content);
            } else {
                window.bootstrap.Modal.getInstance(dialog)?.hide();
            }
            previous?.focus({preventScroll: true});
            resolve(confirmed);
        };
        const dismiss = () => finish(false);
        yes.onclick = () => finish(true);
        cancel.onclick = dismiss;
        if (current) {
            active!.addEventListener("hidden.bs.modal", dismiss);
            current.hidden = true;
            current.after(content);
        } else {
            window.bootstrap.Modal.getOrCreateInstance(dialog, {backdrop: "static", keyboard: false}).show();
        }
        cancel.focus();
    });
}
