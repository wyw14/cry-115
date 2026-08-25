const api = async (path, options = {}) => {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(body.error || `Request failed with ${response.status}`);
  }
  return body;
};

const escapeHTML = (value) => String(value ?? "")
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;")
  .replaceAll("'", "&#039;");

const pill = (value) => `<span class="pill ${escapeHTML(value)}">${escapeHTML(value)}</span>`;

const time = (value) => value ? new Date(value).toLocaleString() : "-";

const showError = (target, error) => {
  target.innerHTML = `<div class="error">${escapeHTML(error.message || error)}</div>`;
};

const formJSON = (form) => Object.fromEntries(new FormData(form).entries());

const bindForm = (form, submit) => {
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const button = form.querySelector("button");
    button.disabled = true;
    try {
      await submit(formJSON(form));
      form.reset();
      document.dispatchEvent(new Event("runwayguard:refresh"));
    } catch (error) {
      window.alert(error.message);
    } finally {
      button.disabled = false;
    }
  });
};

const startPolling = (load) => {
  load();
  document.addEventListener("runwayguard:refresh", load);
  window.setInterval(load, 8000);
};

window.RunwayGuard = { api, escapeHTML, pill, time, showError, formJSON, bindForm, startPolling };
