// pressed is the element on which the last press of the pointer started.
let pressed: EventTarget | null = null;

document.addEventListener("pointerdown", function (event) {
  pressed = event.target;
});

// A button with data-dialog opens the dialog with that id. A button with data-dialog-close closes its dialog. A click
// outside a dialog has the dialog itself as its target, because the content covers the whole box. It closes the dialog
// only when the press also started there, and not when the user selects text and lets go outside.
document.addEventListener("click", function (event) {
  const target = event.target;
  if (!(target instanceof Element)) {
    return;
  }
  const id = target.closest<HTMLElement>("[data-dialog]")?.dataset.dialog;
  if (id !== undefined) {
    document
      .querySelector<HTMLDialogElement>(`dialog[id="${id}"]`)
      ?.showModal();
    return;
  }

  if (
    target.closest("[data-dialog-close]") ||
    (target instanceof HTMLDialogElement && target === pressed)
  ) {
    target.closest("dialog")?.close();
  }
});

// Opens the dialog of a form that failed, so the user sees the message.
for (const error of document.querySelectorAll("dialog [data-form-error]")) {
  error.closest("dialog")?.showModal();
}
