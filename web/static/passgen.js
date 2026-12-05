// Passphrase generation in the browser.
//
// This mirrors internal/generator/generator.go exactly (same validation,
// word filtering, entropy and minimum length handling). Keep both in sync;
// TestJSParity in internal/server compares them.
//
// Works in browsers and in Node.js (for tests).
(function (root) {
  "use strict";

  const crypto = root.crypto;

  // randInt returns a uniformly distributed integer in [0, n) using
  // rejection sampling to avoid modulo bias.
  function randInt(n) {
    if (!Number.isInteger(n) || n < 1 || n > 0x100000000) throw new RangeError("bad n");
    const limit = Math.floor(0x100000000 / n) * n;
    const buf = new Uint32Array(1);
    for (;;) {
      crypto.getRandomValues(buf);
      if (buf[0] < limit) return buf[0] % n;
    }
  }

  function randChar(set) {
    return set[randInt(set.length)];
  }

  function title(w) {
    return w ? w[0].toUpperCase() + w.slice(1) : w;
  }

  const runeCount = (s) => [...s].length;

  function digits(o, cfg) { return o.avoidAmbiguous ? cfg.safeDigits : cfg.digits; }
  function symbols(o, cfg) { return o.avoidAmbiguous ? cfg.safeSymbols : cfg.symbols; }

  function sepLength(o, cfg) {
    switch (o.separator) {
      case "digit":
      case "symbol":
        return 1;
      case "custom":
        return runeCount(o.customSep);
      default:
        return runeCount(cfg.fixedSeparators[o.separator] || "");
    }
  }

  function fixedLength(o, cfg) {
    return (o.words - 1) * sepLength(o, cfg) + (o.appendDigit ? 1 : 0) + (o.appendSymbol ? 1 : 0);
  }

  function inRange(v, min, max) {
    return Number.isInteger(v) && v >= min && v <= max;
  }

  // validate returns a list of error codes (empty if valid).
  function validate(o, cfg) {
    const errs = [];
    if (!inRange(o.words, cfg.minWords, cfg.maxWords)) errs.push("words_range");
    if (!inRange(o.count, cfg.minCount, cfg.maxCount)) errs.push("count_range");
    if (!inRange(o.minLength, 0, cfg.maxMinLength)) errs.push("minlen_range");
    switch (o.separator) {
      case "dash": case "dot": case "underscore": case "space":
      case "none": case "digit": case "symbol":
        break;
      case "custom":
        if (runeCount(o.customSep) > cfg.maxSepLength) errs.push("custom_too_long");
        if (/\p{Cc}/u.test(o.customSep)) errs.push("custom_control");
        if (o.avoidAmbiguous && [...o.customSep].some((c) => cfg.ambiguous.includes(c))) {
          errs.push("custom_ambiguous");
        }
        break;
      default:
        errs.push("sep_unknown");
    }
    if (!["lower", "title", "upper", "random"].includes(o.case)) errs.push("case_unknown");
    return errs;
  }

  // filterWords returns the words usable with the options (see Go: Words).
  function filterWords(words, o) {
    if (!o.avoidAmbiguous) return words;
    const forbidden = o.case === "upper" ? "01|!l" : "01|!I";
    return words.filter((w) => {
      let forms;
      switch (o.case) {
        case "upper": forms = w.toUpperCase(); break;
        case "title": forms = title(w); break;
        case "random": forms = w + title(w); break;
        default: forms = w.toLowerCase();
      }
      for (const c of forms) if (forbidden.includes(c)) return false;
      return true;
    });
  }

  function entropy(o, listSize, cfg) {
    let bits = o.words * Math.log2(listSize);
    const seps = o.words - 1;
    if (o.separator === "digit") bits += seps * Math.log2(digits(o, cfg).length);
    if (o.separator === "symbol") bits += seps * Math.log2(symbols(o, cfg).length);
    if (o.case === "random") bits += o.words;
    if (o.appendDigit) bits += Math.log2(digits(o, cfg).length);
    if (o.appendSymbol) bits += Math.log2(symbols(o, cfg).length);
    return bits;
  }

  // lengthProbability: probability that n uniformly drawn words have a
  // total length of at least target.
  function lengthProbability(words, n, target) {
    if (target <= 0) return 1;
    const hist = new Map();
    for (const w of words) {
      const l = runeCount(w);
      hist.set(l, (hist.get(l) || 0) + 1);
    }
    const total = words.length;
    let dist = new Map([[0, 1]]);
    for (let i = 0; i < n; i++) {
      const next = new Map();
      for (const [s, ps] of dist) {
        for (const [l, c] of hist) {
          next.set(s + l, (next.get(s + l) || 0) + (ps * c) / total);
        }
      }
      dist = next;
    }
    let p = 0;
    for (const [s, ps] of dist) if (s >= target) p += ps;
    return Math.min(p, 1);
  }

  class PassGenError extends Error {
    constructor(codes) {
      super("passphrase: " + codes.join(","));
      this.codes = codes;
    }
  }

  // analyze returns {listSize, bits, lengthProbability} or throws PassGenError.
  function analyze(allWords, o, cfg) {
    const errs = validate(o, cfg);
    if (errs.length) throw new PassGenError(errs);
    const words = filterWords(allWords, o);
    if (words.length === 0) throw new PassGenError(["no_words"]);
    const p = lengthProbability(words, o.words, o.minLength - fixedLength(o, cfg));
    if (p < cfg.minLengthProbability) throw new PassGenError(["minlen_unreachable"]);
    return { listSize: words.length, bits: entropy(o, words.length, cfg) + Math.log2(p), lengthProbability: p };
  }

  function separator(o, cfg) {
    switch (o.separator) {
      case "digit": return randChar(digits(o, cfg));
      case "symbol": return randChar(symbols(o, cfg));
      case "custom": return o.customSep;
      default: return cfg.fixedSeparators[o.separator];
    }
  }

  function applyCase(w, mode) {
    switch (mode) {
      case "upper": return w.toUpperCase();
      case "title": return title(w);
      case "random": return randInt(2) === 1 ? title(w) : w;
      default: return w.toLowerCase();
    }
  }

  function pickWords(words, n, target) {
    for (let attempt = 0; attempt < 100000; attempt++) {
      const picked = [];
      let length = 0;
      for (let i = 0; i < n; i++) {
        const w = words[randInt(words.length)];
        picked.push(w);
        length += runeCount(w);
      }
      if (length >= target) return picked;
    }
    throw new PassGenError(["minlen_unreachable"]);
  }

  // generate returns o.count passphrases or throws PassGenError.
  function generate(allWords, o, cfg) {
    analyze(allWords, o, cfg);
    const words = filterWords(allWords, o);
    const target = o.minLength - fixedLength(o, cfg);
    const out = [];
    for (let i = 0; i < o.count; i++) {
      const picked = pickWords(words, o.words, target);
      let p = "";
      picked.forEach((w, j) => {
        if (j > 0) p += separator(o, cfg);
        p += applyCase(w, o.case);
      });
      if (o.appendDigit) p += randChar(digits(o, cfg));
      if (o.appendSymbol) p += randChar(symbols(o, cfg));
      out.push(p);
    }
    return out;
  }

  function strength(bits) {
    if (bits < 50) return "weak";
    if (bits < 65) return "medium";
    if (bits < 80) return "strong";
    return "very_strong";
  }

  function crackSeconds(bits, cfg) {
    return Math.pow(2, bits - 1) / cfg.guessesPerSecond;
  }

  function format(msg, args) {
    let i = 0;
    return msg.replace(/%[ds]/g, () => String(args[i++]));
  }

  function message(code, cfg) {
    const msg = cfg.messages["err_" + code] || code;
    return format(msg, (cfg.errorArgs && cfg.errorArgs[code]) || []);
  }

  // formatDuration mirrors i18n.Catalog.Duration in Go.
  function formatDuration(seconds, m) {
    const minute = 60, hour = 3600, day = 86400, year = 365.25 * day;
    const unit = (v, one, many) => {
      const n = Math.round(v);
      return n === 1 ? "1 " + m[one] : n.toFixed(0) + " " + m[many];
    };
    if (seconds < 1) return m.time_instant;
    if (seconds < minute) return unit(seconds, "time_second", "time_seconds");
    if (seconds < hour) return unit(seconds / minute, "time_minute", "time_minutes");
    if (seconds < day) return unit(seconds / hour, "time_hour", "time_hours");
    if (seconds < year) return unit(seconds / day, "time_day", "time_days");
    const years = seconds / year;
    if (years < 1e4) return unit(years, "time_year", "time_years");
    let exp = Math.floor(Math.log10(years));
    let mant = Math.round((years / Math.pow(10, exp)) * 10) / 10;
    if (mant >= 10) {
      exp++;
      mant = Math.round(mant) / 10;
    }
    const sup = String(exp).replace(/\d/g, (d) => "⁰¹²³⁴⁵⁶⁷⁸⁹"[d]);
    return mant.toFixed(1).replace(".", m.decimal) + " × 10" + sup + " " + m.time_years;
  }

  const PassGen = {
    validate, filterWords, entropy, lengthProbability, analyze, generate,
    strength, crackSeconds, message, formatDuration, randInt, PassGenError,
  };
  root.PassGen = PassGen;
  if (typeof module !== "undefined" && module.exports) module.exports = PassGen;
})(globalThis);
