// The Themes page's search, filters and sort (#1625). The controls show
// once this runs; without it, every card shows, newest first. A theme shows
// when each word typed is in its name, its author or a tag, and it is of
// the look, the maker and the tag chosen. The address keeps what is chosen,
// ?q=&scheme=&source=&tag=&sort=, leaving out what is as it was at first,
// so that a search can be shared: a choice is a step Back and Forward go
// through, and the words typed change the step they are in.
(() => {
  const d = document;
  const form = d.querySelector("[data-theme-tools]");
  const grid = d.querySelector("[data-theme-grid]");
  if (!form || !grid) return;
  const count = d.querySelector("[data-theme-count]");
  // The words of the page's language, #site-text (#1637), with {name}s filled,
  // or the English ones.
  let text = {};
  try {
    text = JSON.parse(d.getElementById("site-text")?.textContent || "{}");
  } catch {}
  const say = (key, english, values) =>
    typeof text[key] === "string" ? text[key].replace(/\{(\w+)\}/g, (m, k) => (k in values ? String(values[k]) : m)) : english;
  const empty = d.querySelector("[data-theme-empty]");
  const cards = [...grid.querySelectorAll(".theme-card")];
  const total = cards.length;
  // The order the page was built in, newest first: Zola settles the themes of
  // one day, and so does this.
  cards.forEach((c, i) => {
    c.dataset.order = String(i + 1);
  });
  // The tag filter's choices, the tags the themes have, by name.
  const tagField = form.elements.tag;
  for (const tag of [...new Set(cards.flatMap((c) => c.dataset.tags.split(" ").filter(Boolean)))].sort()) {
    // A theme's tag is its own, in English on every language's page.
    const option = new Option(tag, tag);
    option.lang = "en";
    tagField.add(option);
  }
  const fields = { q: form.elements.q, scheme: form.elements.scheme, source: form.elements.source, tag: form.elements.tag, sort: form.elements.sort };
  const firsts = { q: "", scheme: "", source: "", tag: "", sort: "newest" };

  // Words as the search compares them: in lower case and without accents.
  const fold = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
  const words = new Map(cards.map((c) => [c, fold(`${c.dataset.name} ${c.dataset.author} ${c.dataset.tags}`)]));
  const nameOf = (c) => fold(c.dataset.name);
  const names = new Intl.Collator(undefined, { sensitivity: "base", numeric: true });

  // What the address asks for, each value one the controls have.
  const asked = () => {
    const params = new URLSearchParams(location.search);
    const out = {};
    for (const [key, field] of Object.entries(fields)) {
      const v = params.get(key) ?? firsts[key];
      out[key] = key === "q" || [...field.options].some((o) => o.value === v) ? v : firsts[key];
    }
    return out;
  };
  const chosen = () => Object.fromEntries(Object.entries(fields).map(([key, field]) => [key, field.value]));
  const address = (state) => {
    const params = new URLSearchParams();
    for (const [key, v] of Object.entries(state)) {
      if (v.trim() !== firsts[key]) params.set(key, v.trim());
    }
    const query = params.toString();
    return location.pathname + (query ? `?${query}` : "") + location.hash;
  };

  let told = null;
  const show = (state) => {
    const typed = fold(state.q).split(/\s+/).filter(Boolean);
    let shown = 0;
    for (const c of cards) {
      const tags = c.dataset.tags.split(" ");
      const fits =
        typed.every((w) => words.get(c).includes(w)) &&
        (!state.scheme || c.dataset.scheme === state.scheme) &&
        (!state.source || c.dataset.source === state.source) &&
        (!state.tag || tags.includes(state.tag));
      c.hidden = !fits;
      if (fits) shown++;
    }
    // Newest first is the order the page was built in, which settles the
    // themes of one day as it does without this script.
    const order = [...cards].sort((a, b) =>
      state.sort === "newest" ? a.dataset.order - b.dataset.order : names.compare(nameOf(a), nameOf(b)),
    );
    // Moved only where the order changed, so that a card keeps the focus.
    order.forEach((c, i) => {
      if (grid.children[i] !== c) grid.insertBefore(c, grid.children[i] ?? null);
    });
    empty.hidden = shown > 0;
    // Told once the typing pauses, not at each letter; at once the first time.
    const text = shown === total ? say("themes_count", `${total} themes`, { total }) : say("themes_count_of", `${shown} of ${total} themes`, { shown, total });
    clearTimeout(told);
    if (!count.textContent) count.textContent = text;
    else
      told = setTimeout(() => {
        count.textContent = text;
      }, 400);
  };

  const set = (state) => {
    for (const [key, field] of Object.entries(fields)) field.value = state[key];
    show(state);
  };

  form.addEventListener("submit", (e) => e.preventDefault());
  fields.q.addEventListener("input", () => {
    const state = chosen();
    show(state);
    history.replaceState(null, "", address(state));
  });
  for (const key of ["scheme", "source", "tag", "sort"]) {
    fields[key].addEventListener("change", () => {
      const state = chosen();
      show(state);
      history.pushState(null, "", address(state));
    });
  }
  d.querySelector("[data-theme-clear]").addEventListener("click", () => {
    set(firsts);
    history.pushState(null, "", address(firsts));
    fields.q.focus();
  });
  addEventListener("popstate", () => set(asked()));

  form.hidden = false;
  set(asked());
})();
