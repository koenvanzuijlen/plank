// saveQueues holds the last save of each form with data-auto-save. A new save starts after the previous one ends, so
// the requests reach the server in order and the last request carries the latest form state.
const saveQueues = new WeakMap<HTMLFormElement, Promise<void>>();

// showSignedOut shows in statusField that the session has ended, with a link to the sign-in page. After sign-in, the
// sign-in page returns to the current page.
function showSignedOut(statusField: Element): void {
  const link = document.createElement("a");
  const query = new URLSearchParams({
    next: window.location.pathname + window.location.search,
  });
  link.href = `/sign-in?${query.toString()}`;
  link.textContent = "Sign in";

  statusField.replaceChildren(
    "You are signed out. ",
    link,
    " to save your changes.",
  );
}

// formBody returns the fields of form as a URL-encoded body, the encoding of a normal form submit. It leaves out files.
function formBody(form: HTMLFormElement): URLSearchParams {
  const body = new URLSearchParams();
  for (const [name, value] of new FormData(form)) {
    if (typeof value === "string") {
      body.append(name, value);
    }
  }
  return body;
}

// saveForm posts all fields of form to its action and shows the result in the form's [data-save-status] element. The
// server answers a successful save with a redirect, which fetch does not follow, and a request without a valid
// session with a 401. The function never rejects, so a failed save does not stop later saves in the queue. It does
// nothing if the form has no [data-save-status] element.
async function saveForm(form: HTMLFormElement): Promise<void> {
  const statusField = form.querySelector("[data-save-status]");
  if (!statusField) {
    return;
  }
  statusField.textContent = "Saving…";
  try {
    const response = await fetch(form.action, {
      method: "POST",
      body: formBody(form),
      redirect: "manual",
      keepalive: true,
    });
    if (response.type === "opaqueredirect") {
      statusField.textContent = "Saved.";
    } else if (response.status === 401) {
      showSignedOut(statusField);
    } else {
      statusField.textContent = "Couldn't save. Reload the page and try again.";
    }
  } catch {
    statusField.textContent = "Couldn't save. Reload the page and try again.";
  }
}

// A form with the data-auto-save attribute saves when an input or textarea changes. A textarea changes when it loses
// focus after an edit.
document.addEventListener("change", function (event) {
  const field = event.target;
  if (!(
    field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement
  )) {
    return;
  }

  const form = field.form;
  if (!form?.matches("[data-auto-save]")) {
    return;
  }

  saveQueues.set(
    form,
    (saveQueues.get(form) ?? Promise.resolve()).then(() => saveForm(form)),
  );
});
