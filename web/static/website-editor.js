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
