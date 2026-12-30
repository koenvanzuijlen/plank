// gameCheckBox is the selector of the checkboxes that choose games in a form with data-selection.
const gameCheckBox = 'input[name="igdb_id"]';

// updateSelectionCount shows the number of checked games of form in its [data-selection-count] element. It does nothing
// if the form has no such element.
function updateSelectionCount(form: HTMLFormElement): void {
  const countField = form.querySelector("[data-selection-count]");
  if (!countField) {
    return;
  }
  const count = form.querySelectorAll(`${gameCheckBox}:checked`).length;
  countField.textContent = `${count} selected`;
}

// A button with data-select="all" or "none" checks or unchecks every game of its form. Setting checked fires no change
// event, so the count is updated here.
document.addEventListener("click", function (event) {
  if (!(event.target instanceof Element)) {
    return;
  }

  const button = event.target.closest<HTMLButtonElement>("button[data-select]");
  if (!button) {
    return;
  }
  const form = button.form;
  if (!form?.matches("[data-selection]")) {
    return;
  }
  for (const input of form.querySelectorAll<HTMLInputElement>(gameCheckBox)) {
    input.checked = button.dataset.select === "all";
  }
  updateSelectionCount(form);
});

// A change of a game checkbox in a form with data-selection updates the count of its form.
document.addEventListener("change", function (event) {
  if (
    event.target instanceof HTMLInputElement &&
    event.target.matches(gameCheckBox)
  ) {
    const form = event.target.form;
    if (form?.matches("[data-selection]")) {
      updateSelectionCount(form);
    }
  }
});

// Shows the selection tools of each form with data-selection, and its first count. The browser can restore the checks
// on a back navigation, so the first count is not always 0.
for (const form of document.querySelectorAll<HTMLFormElement>(
  "form[data-selection]",
)) {
  form.querySelector("[data-selection-tools]")?.removeAttribute("hidden");
  updateSelectionCount(form);
}
