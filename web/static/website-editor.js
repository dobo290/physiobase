// The editable Markdown remains the source of truth (including without JavaScript).
document.addEventListener("click", event => {
  const button = event.target.closest("[data-website-bild]");
  const editor = document.querySelector("#website-inhalt");
  if (!button || !editor) return;
  const position = button.closest("article").querySelector("[data-website-position]").value;
  const code = button.dataset.websiteBild.replace(/\)$/, position ? "#" + position + ")" : ")");
  editor.setRangeText(code, editor.selectionStart, editor.selectionEnd, "end");
  editor.focus();
  editor.dispatchEvent(new Event("input", { bubbles: true }));
});

const editorForm = document.querySelector("#website-editor");
const previewButton = editorForm.querySelector('[value="vorschau"]');
const phone = document.querySelector("#website-phone");
const frame = document.querySelector('iframe[name="website-preview"]');
const previewStatus = document.querySelector("#website-status");
let timer;
let dirty = false;
editorForm.addEventListener("input", () => {
  dirty = true;
  clearTimeout(timer);
  previewStatus.textContent = previewStatus.dataset.loading;
  timer = setTimeout(() => {
    if (editorForm.checkValidity()) editorForm.requestSubmit(previewButton);
    else previewStatus.textContent = previewStatus.dataset.invalid;
  }, 500);
});
editorForm.addEventListener("submit", event => {
  clearTimeout(timer);
  if (event.submitter?.value === "vorschau") {
    previewStatus.textContent = dirty ? previewStatus.dataset.unsaved : previewStatus.dataset.private;
  } else {
    dirty = false;
  }
});
window.addEventListener("beforeunload", event => {
  if (dirty) {
    event.preventDefault();
    event.returnValue = true;
  }
});
phone.addEventListener("click", () => {
  phone.setAttribute("aria-pressed", String(frame.classList.toggle("phone")));
});
