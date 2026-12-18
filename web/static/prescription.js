(() => {
  // Bei der freien Verordnung ist die Art ein verstecktes Feld; die Sichtbarkeit
  // der GKV-/Privat-Felder hängt trotzdem am Wert.
  const kind = document.querySelector("[data-prescription-kind]") || document.querySelector('input[name="kind"]');
  const blanko = document.querySelector("[data-blanko]");
  const list = document.querySelector("[data-measure-list]");
  const template = document.querySelector("[data-measure-template]");
  const add = document.querySelector("[data-add-measure]");
  const diagList = document.querySelector("[data-diag-measure-list]");
  const diagTemplate = document.querySelector("[data-diag-measure-template]");
  const addDiag = document.querySelector("[data-add-diag-measure]");

  const syncKind = () => {
    if (!kind) return;
    document.querySelectorAll("[data-gkv-field]").forEach((el) => {
      el.hidden = kind.value !== "gkv";
    });
    document.querySelectorAll("[data-private-field]").forEach((el) => {
      el.hidden = kind.value !== "private";
    });
  };
  const syncBlanko = () => {
    const isBlanko = blanko?.checked ?? false;
    document.querySelectorAll("[data-blanko-field]").forEach((el) => {
      el.hidden = isBlanko;
      if (isBlanko) {
        const inp = el.querySelector("input, select");
        if (inp) inp.required = false;
      }
    });
    document.querySelectorAll("[data-blanko-diagnostic]").forEach((el) => {
      el.hidden = !isBlanko;
    });
  };

  const setMeasureFields = (select, prefix) => {
    if (!select || !select.value) return;
    const option = select.selectedOptions[0];
    const row = select.closest(".prescription-measure");
    const set = (name, value) => {
      const input = row?.querySelector(`[name="${prefix}${name}"]`);
      if (input) input.value = value || "";
    };
    set("code", option.value);
    set("name", option.dataset.name);
    set("price", option.dataset.price);
    set("copay", option.dataset.copay);
    set("source", option.dataset.source);
    set("valid_from", option.dataset.validFrom);
  };

  kind?.addEventListener("change", syncKind);
  syncKind();

  blanko?.addEventListener("change", syncBlanko);
  syncBlanko();

  const copayExempt = document.querySelector("[name=copay_exempt]");
  const syncCopayExempt = () => {
    const exempt = copayExempt?.checked ?? false;
    document.querySelectorAll("[data-copay-field]").forEach((el) => {
      el.hidden = exempt;
    });
  };
  copayExempt?.addEventListener("change", syncCopayExempt);
  syncCopayExempt();

  add?.addEventListener("click", () => {
    if (!list || !template) return;
    const row = template.content.cloneNode(true);
    const name = row.querySelector('[name="measure_name"]');
    if (name) name.required = true;
    row.querySelectorAll("[data-gkv-field]").forEach((el) => {
      el.hidden = kind?.value !== "gkv";
    });
    row.querySelectorAll("[data-private-field]").forEach((el) => {
      el.hidden = kind?.value !== "private";
    });
    list.append(row);
  });
  list?.addEventListener("change", (event) => {
    const select = event.target.closest("[data-gkv-rate], [data-private-rate]");
    if (!select || !select.value) return;
    setMeasureFields(select, "measure_");
  });
  list?.addEventListener("click", (event) => {
    const button = event.target.closest("[data-remove-measure]");
    if (button) button.closest(".prescription-measure")?.remove();
  });

  addDiag?.addEventListener("click", () => {
    if (!diagList || !diagTemplate) return;
    const row = diagTemplate.content.cloneNode(true);
    diagList.append(row);
  });
  diagList?.addEventListener("change", (event) => {
    const select = event.target.closest("[data-gkv-rate]");
    if (!select || !select.value) return;
    setMeasureFields(select, "diag_measure_");
  });
  diagList?.addEventListener("click", (event) => {
    const button = event.target.closest("[data-remove-measure]");
    if (button) button.closest(".prescription-measure")?.remove();
  });
})();