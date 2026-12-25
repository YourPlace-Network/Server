window.bootstrap = require("bootstrap/dist/js/bootstrap.bundle");
import DOMPurify from "dompurify";
import "../../scss/components/modalDialog.scss"

// HTML Template:  {{template "modalDialog" .}}

// Blur focused element before modal hides to prevent aria-hidden accessibility warning
document.addEventListener("DOMContentLoaded", () => {
    const modalDialog = document.getElementById("modalDialog");
    if (modalDialog) {
        modalDialog.addEventListener("hide.bs.modal", () => {
            if (modalDialog.contains(document.activeElement)) {
                (document.activeElement as HTMLElement).blur();
            }
        });
    }
});

function showMessage(message: string | DocumentFragment) {
    const active = document.querySelector<HTMLElement>(".modal.show:not(#modalDialog)");
    const content = active?.querySelector(".modal-content");
    if (active && content) {
        let notice = content.querySelector<HTMLElement>(".dialogNotice");
        if (!notice) {
            notice = document.createElement("div");
            notice.className = "dialogNotice";
            notice.setAttribute("role", "alert");
            content.prepend(notice);
            active.addEventListener("hidden.bs.modal", () => notice?.remove(), {once: true});
        }
        const body = document.createElement("div");
        body.append(message);
        const close = document.createElement("button");
        close.type = "button";
        close.className = "btn btn-secondary";
        close.textContent = "Dismiss";
        close.onclick = () => notice.remove();
        notice.replaceChildren(body, close);
        notice.scrollIntoView({block: "nearest"});
        return;
    }
    document.getElementById("modalDialogContent")!.replaceChildren(message);
    window.bootstrap.Modal.getOrCreateInstance(document.getElementById("modalDialog")!).show();
}

export function ShowDialogModal(message: string) {
    showMessage(message);
}
export function ShowDialogModalHTML(message: string) {
    showMessage(DOMPurify.sanitize(message, {
        USE_PROFILES: {html: true}, ADD_ATTR: ["target"], RETURN_DOM_FRAGMENT: true
    }));
}
export function HideDialogModal() {
    document.querySelector(".modal.show .dialogNotice")?.remove();
    let element = document.getElementById("modalDialog")!;
    let modal = window.bootstrap.Modal.getOrCreateInstance(element);
    if (element.contains(document.activeElement)) {
        (document.activeElement as HTMLElement).blur();
    }
    modal.hide();
}
export function DisableDialogModalOkBtn() {
    document.querySelector<HTMLButtonElement>("#modalDialog .yp-modal-btn")!.hidden = true;
}
export function DisableDialogModalExit() {
    let modalDialog = document.getElementById("modalDialog")! as HTMLDivElement;
    let attributeBackdrop = document.createAttribute("data-bs-backdrop");
    let attributeKeyboard = document.createAttribute("data-bs-keyboard");
    attributeBackdrop.value = "static";
    attributeKeyboard.value = "false";
    modalDialog.attributes.setNamedItem(attributeBackdrop);
    modalDialog.attributes.setNamedItem(attributeKeyboard);
}
export function EnableDialogModalOkBtn() {
    document.querySelector<HTMLButtonElement>("#modalDialog .yp-modal-btn")!.hidden = false;
}
export function EnableDialogModalExit() {
    let modalDialog = document.getElementById("modalDialog")! as HTMLDivElement;
    modalDialog.removeAttribute("data-bs-backdrop");
    modalDialog.removeAttribute("data-bs-keyboard");
}
export function ShowDialogModalWithCallback(message: string, action: string, onOk: () => void) {
    document.getElementById("modalDialogContent")!.textContent = message;
    let element = document.getElementById("modalDialog")!;
    let okBtn = element.querySelector(".yp-modal-btn")! as HTMLButtonElement;
    okBtn.textContent = action;
    okBtn.hidden = false;
    DisableDialogModalExit();
    let modal = window.bootstrap.Modal.getOrCreateInstance(element);
    const handleOk = () => {
        okBtn.removeEventListener("click", handleOk);
        okBtn.textContent = "Close";
        EnableDialogModalExit();
        modal.hide();
        onOk();
    };
    okBtn.addEventListener("click", handleOk);
    modal.show();
}