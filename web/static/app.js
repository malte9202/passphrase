// Progressive enhancement: live updates and copy buttons.
// Without JavaScript the form works through normal submits.
(function () {
  "use strict";

  const form = document.getElementById("options");
  const wordsInput = document.getElementById("words");
  const wordsOut = document.getElementById("words-out");
  const sep = document.getElementById("sep");
  const customWrap = document.getElementById("custom-wrap");
  const result = document.getElementById("result");

  function toggleCustom() {
    customWrap.hidden = sep.value !== "custom";
  }

  function query() {
    const params = new URLSearchParams(new FormData(form));
    return params.toString();
  }

  function copyButton(text) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "copy";
    btn.textContent = "Kopieren";
    btn.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(text);
        btn.textContent = "Kopiert ✓";
        btn.classList.add("done");
        setTimeout(() => { btn.textContent = "Kopieren"; btn.classList.remove("done"); }, 1500);
      } catch {
        btn.textContent = "Fehler";
      }
    });
    return btn;
  }

  function render(data) {
    result.replaceChildren();
    const err = document.createElement("p");
    err.id = "error";
    err.className = "error";
    if (data.error) {
      err.textContent = data.error;
      result.append(err);
      return;
    }
    const ent = document.createElement("div");
    ent.className = "entropy";
    const label = document.createElement("span");
    label.append("Entropie: ");
    const strong = document.createElement("strong");
    strong.textContent = data.entropy_bits;
    label.append(strong, " Bit pro Passphrase");
    const size = document.createElement("small");
    size.className = "listsize";
    size.textContent = "(" + data.wordlist_size + " Wörter nutzbar)";
    const meter = document.createElement("meter");
    Object.assign(meter, { min: 0, max: 128, low: 50, high: 80, optimum: 128, value: data.entropy_bits });
    const strength = document.createElement("span");
    strength.className = "strength";
    strength.textContent = data.strength;
    ent.append(label, size, meter, strength);

    const ul = document.createElement("ul");
    ul.className = "phrases";
    for (const p of data.passphrases) {
      const li = document.createElement("li");
      const code = document.createElement("code");
      code.textContent = p;
      li.append(code, copyButton(p));
      ul.append(li);
    }
    result.append(ent, ul);
  }

  let pending;
  async function update() {
    const q = query();
    history.replaceState(null, "", "/?" + q);
    const ctrl = new AbortController();
    if (pending) pending.abort();
    pending = ctrl;
    try {
      const res = await fetch("/api/generate?" + q, { signal: ctrl.signal, cache: "no-store" });
      render(await res.json());
    } catch (e) {
      if (e.name !== "AbortError") render({ error: "Verbindung zum Server fehlgeschlagen" });
    }
  }

  // Upgrade server-rendered copy buttons.
  document.querySelectorAll(".phrases li").forEach((li) => {
    const old = li.querySelector("button.copy");
    if (old) old.replaceWith(copyButton(li.querySelector("code").textContent));
  });

  wordsInput.addEventListener("input", () => { wordsOut.textContent = wordsInput.value; });
  sep.addEventListener("change", toggleCustom);
  form.addEventListener("change", update);
  form.addEventListener("input", (e) => { if (e.target.name === "custom") update(); });
  form.addEventListener("submit", (e) => { e.preventDefault(); update(); });
  toggleCustom();
})();
