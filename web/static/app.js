// User interface: generates passphrases locally with PassGen (passgen.js).
// Without JavaScript the form is submitted and the server generates them.
(function () {
  "use strict";

  const cfg = JSON.parse(document.getElementById("config").textContent);
  const m = cfg.messages;
  const $ = (id) => document.getElementById(id);

  const form = $("options");
  const wordsInput = $("words");
  const sep = $("sep");
  const customWrap = $("custom-wrap");
  const langSwitch = $("lang-switch");
  const origin = $("origin");
  const errorBox = $("error");
  const analysisBox = $("analysis");
  const list = $("list");

  const listCache = new Map();

  function loadList(id) {
    if (!listCache.has(id)) {
      const p = fetch("/wordlists/" + encodeURIComponent(id) + ".json")
        .then((r) => {
          if (!r.ok) throw new Error("HTTP " + r.status);
          return r.json();
        })
        .then((d) => d.words);
      p.catch(() => listCache.delete(id));
      listCache.set(id, p);
    }
    return listCache.get(id);
  }

  function readOptions() {
    const f = new FormData(form);
    const int = (name) => {
      const v = String(f.get(name) ?? "").trim();
      return v === "" ? NaN : Number(v);
    };
    return {
      lang: f.get("lang"),
      opts: {
        words: int("words"),
        separator: f.get("sep"),
        customSep: f.get("custom") || "",
        case: f.get("case"),
        appendDigit: f.has("digit"),
        appendSymbol: f.has("symbol"),
        avoidAmbiguous: f.has("noamb"),
        minLength: String(f.get("minlen") ?? "").trim() === "" ? 0 : int("minlen"),
        count: int("count"),
      },
    };
  }

  // syncURL keeps the settings in the address bar (without passphrases),
  // so they can be bookmarked, and carries them over to the language switch.
  function syncURL() {
    const params = new URLSearchParams(new FormData(form));
    history.replaceState(null, "", "/?" + params);
    params.set("ui", langSwitch.hreflang);
    langSwitch.href = "/?" + params;
  }

  function copyButton(text) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "copy";
    btn.textContent = m.copy;
    btn.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(text);
        btn.textContent = m.copied;
        btn.classList.add("done");
      } catch {
        btn.textContent = m.copy_failed;
      }
      setTimeout(() => { btn.textContent = m.copy; btn.classList.remove("done"); }, 1500);
    });
    return btn;
  }

  function showError(text) {
    errorBox.textContent = text;
    errorBox.hidden = false;
    analysisBox.hidden = true;
    origin.hidden = true;
    list.replaceChildren();
  }

  function render(analysis, phrases) {
    errorBox.hidden = true;
    const bits = Math.round(analysis.bits * 10) / 10;
    $("bits").textContent = bits.toFixed(1).replace(/\.0$/, "");
    $("listsize").textContent = analysis.listSize;
    $("meter").value = bits;
    $("strength").textContent = m["strength_" + PassGen.strength(analysis.bits)];
    $("crack").textContent = PassGen.formatDuration(PassGen.crackSeconds(analysis.bits, cfg), m);
    analysisBox.hidden = false;

    origin.textContent = m.generated_local;
    origin.classList.remove("warn");
    origin.hidden = false;

    list.replaceChildren(...phrases.map((p) => {
      const li = document.createElement("li");
      const code = document.createElement("code");
      code.textContent = p;
      li.append(code, copyButton(p));
      return li;
    }));
  }

  let seq = 0;
  async function update() {
    const current = ++seq;
    syncURL();
    const { lang, opts } = readOptions();
    let words;
    try {
      words = await loadList(lang);
    } catch {
      if (current === seq) showError(m.err_network);
      return;
    }
    if (current !== seq) return; // a newer update is running
    try {
      const analysis = PassGen.analyze(words, opts, cfg);
      render(analysis, PassGen.generate(words, opts, cfg));
    } catch (e) {
      if (!(e instanceof PassGen.PassGenError)) throw e;
      showError(e.codes.map((c) => PassGen.message(c, cfg)).join(" "));
    }
  }

  function toggleCustom() {
    customWrap.hidden = sep.value !== "custom";
  }

  wordsInput.addEventListener("input", () => { $("words-out").textContent = wordsInput.value; });
  sep.addEventListener("change", toggleCustom);
  form.addEventListener("change", update);
  form.addEventListener("input", (e) => {
    if (e.target.name === "custom" || e.target.type === "number" || e.target.type === "range") update();
  });
  form.addEventListener("submit", (e) => { e.preventDefault(); update(); });

  toggleCustom();
  update();
})();
