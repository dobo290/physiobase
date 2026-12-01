(() => {
  const kind = document.querySelector("[data-prescription-kind]");
  const list = document.querySelector("[data-measure-list]");
  const template = document.querySelector("[data-measure-template]");
  const add = document.querySelector("[data-add-measure]");

  const syncKind = () => {
    if (!kind) return;
    document.querySelectorAll("[data-gkv-field]").forEach((el) => {
      el.hidden = kind.value !== "gkv";
    });
    document.querySelectorAll("[data-private-field]").forEach((el) => {
      el.hidden = kind.value !== "private";
    });
  };
  kind?.addEventListener("change", syncKind);
  syncKind();

  add?.addEventListener("click", () => {
    if (!list || !template) return;
    const row = template.content.cloneNode(true);
    const name = row.querySelector('[name="measure_name"]');
    if (name) name.required = true;
    row.querySelectorAll("[data-gkv-field]").forEach((el) => {
      el.hidden = kind?.value !== "gkv";
    });
    list.append(row);
  });
  list?.addEventListener("change", (event) => {
    const select = event.target.closest("[data-gkv-rate]");
    if (!select || !select.value) return;
    const option = select.selectedOptions[0];
    const row = select.closest(".prescription-measure");
    const set = (name, value) => {
      const input = row?.querySelector(`[name="${name}"]`);
      if (input) input.value = value || "";
    };
    set("measure_code", option.value);
    set("measure_name", option.dataset.name);
    set("measure_price", option.dataset.price);
    set("measure_copay", option.dataset.copay);
    set("measure_source", option.dataset.source);
    set("measure_valid_from", option.dataset.validFrom);
  });
  list?.addEventListener("click", (event) => {
    const button = event.target.closest("[data-remove-measure]");
    if (button) button.closest(".prescription-measure")?.remove();
  });
})();
