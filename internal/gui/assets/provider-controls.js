// 搜索和读取共用一套 provider 选择逻辑，不依赖安装向导或指标。
export function createProviderControls(load, t) {
  const selects = [...document.querySelectorAll("select[data-provider-capability]")];
  const savedChoices = new Map();
  let catalog = null;
  let error = false;
  let revision = 0;

  const inventory = document.getElementById("provider-inventory");

  function renderInventory() {
    if (!catalog) {
      inventory.textContent = t(error ? "providerLoadFailed" : "providerLoading");
      return;
    }
    const rows = new Map();
    for (const key of ["search", "reader"]) {
      for (const choice of catalog[key]) {
        if (!rows.has(choice.id)) rows.set(choice.id, {});
        rows.get(choice.id)[key] = choice.status;
      }
    }
    const table = document.createElement("table");
    const header = table.createTHead().insertRow();
    for (const label of ["provider", "searchTest", "readerTest"]) {
      const cell = document.createElement("th");
      cell.scope = "col";
      cell.textContent = t(label);
      header.append(cell);
    }
    const body = table.createTBody();
    const labels = { ready: "providerReady", auth_missing: "authMissing", invalid_config: "providerInvalid" };
    for (const id of [...rows.keys()].sort()) {
      const row = body.insertRow();
      const name = document.createElement("th");
      name.scope = "row";
      name.textContent = id;
      row.append(name);
      for (const key of ["search", "reader"]) {
        const status = rows.get(id)[key];
        const cell = row.insertCell();
        cell.textContent = status ? t(labels[status] || "providerInvalid") : "—";
        cell.className = status === "ready" ? "provider-ready" : status ? "provider-warning" : "provider-unavailable";
      }
    }
    inventory.replaceChildren(table);
    if (error) {
      const warning = document.createElement("p");
      warning.textContent = t("providerLoadFailed");
      inventory.prepend(warning);
    }
  }

  function render() {
    renderInventory();
    for (const select of selects) {
      const capability = select.dataset.providerCapability;
      const status = document.getElementById(`${capability}-provider-status`);
      const message = error ? "providerLoadFailed" : catalog ? "" : "providerLoading";
      status.textContent = message ? t(message) : "";
      status.hidden = !message;
      if (!catalog) continue;

      const preferred = savedChoices.get(select) || select.value;
      const options = [new Option("auto", "auto")];
      for (const choice of catalog[capability]) {
        const reason = choice.status === "auth_missing" ? "authMissing" : "providerInvalid";
        const ready = choice.status === "ready";
        const option = new Option(ready ? choice.id : `${choice.id} (${t(reason)})`, choice.id);
        option.disabled = !ready;
        options.push(option);
      }
      select.replaceChildren(...options);
      select.value = options.some((option) => option.value === preferred && !option.disabled) ? preferred : "auto";
      select.disabled = false;
      savedChoices.delete(select);
    }
  }

  return {
    render,
    restore(select, value) {
      if (typeof value === "string") savedChoices.set(select, value);
    },
    canSubmit(form) {
      return !form.elements.provider.disabled;
    },
    async refresh() {
      const current = ++revision;
      try {
        const data = await load();
        if (current !== revision) return;
        catalog = data;
        error = false;
      } catch {
        if (current !== revision) return;
        error = true;
      }
      render();
    },
  };
}
