import {bounds, button, definitions, element, fillSelect, labelStatus, queryPath, table, trialPath} from "./view.mjs";

const PAGE_SIZE = 25;

export class ObservationsView {
  constructor(form, result, total, pager, details, download) {
    Object.assign(this, {form, result, total, pager, details, download});
    this.observations = [];
    this.page = 0;
    this.selected = "";
    form.addEventListener("submit", event => event.preventDefault());
    form.addEventListener("input", () => {
      this.page = 0;
      this.render();
    });
  }

  load(snapshot, changed) {
    const {brief, review} = snapshot;
    if (changed) {
      this.form.reset();
      this.selected = "";
      this.page = 0;
    }
    const fields = this.form.elements;
    fillSelect(fields.lane, [
      ["-start", "Reference start"],
      ...brief.lanes.map(row => [row.lane, row.lane]),
    ], "All lanes");
    fillSelect(fields.source, brief.sources.map(row => [row.source.id, row.source.id]), "All sources");
    this.brief = brief;
    this.observations = review.replay.observations || [];
    this.render();
  }

  choose(id) {
    const index = this.observations.findIndex(item => item.signal.id === id);
    if (index < 0) {
      return false;
    }
    this.form.reset();
    const fields = this.form.elements;
    fields.lane.value = "";
    fields.source.value = "";
    this.page = Math.floor(index / PAGE_SIZE);
    this.selected = id;
    this.render();
    this.details.focus();
    return true;
  }

  filtered() {
    const {lane, source, status, search} = Object.fromEntries(new FormData(this.form));
    const term = search.trim().toLowerCase();
    return this.observations.filter(item => {
      return (!lane || (item.signal.lane ?? "-start") === lane)
        && (!source || item.signal.source === source)
        && (!status || item.status === status)
        && (!term || item.signal.id.toLowerCase().includes(term));
    });
  }

  render() {
    const query = Object.fromEntries(new FormData(this.form));
    this.download.href = queryPath(trialPath(this.brief.trial, "/workshop/readings.csv"), {
      ...query, revision: this.brief.revision,
    });
    const filtered = this.filtered();
    const pages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
    this.page = Math.min(this.page, pages - 1);
    const low = this.page * PAGE_SIZE;
    const listing = filtered.slice(low, low + PAGE_SIZE);
    const rows = listing.map(item => {
      const signal = item.signal;
      const inspect = button(signal.id, () => {
        this.selected = signal.id;
        this.render();
        this.details.focus();
      });
      inspect.setAttribute("aria-pressed", String(this.selected === signal.id));
      return [inspect, signal.lane, signal.source, signal.kind, signal.raw, bounds(item.time), labelStatus(item.status)];
    });
    this.result.replaceChildren(table(
      ["Signal", "Lane", "Source", "Event", "Original reading", "Reference", "Mapping"],
      rows, "Original observations", "No observations match these filters.",
    ));
    this.total.textContent = filtered.length
      ? `Showing ${low + 1}–${low + listing.length} of ${filtered.length} matching signals.`
      : "No matching signals.";
    this.renderPager(pages);
    this.renderDetails(listing.find(item => item.signal.id === this.selected));
  }

  renderPager(pages) {
    const prior = button("Previous", () => {
      this.page -= 1;
      this.render();
      this.pager.firstElementChild?.focus();
    });
    prior.disabled = this.page === 0;
    const next = button("Next", () => {
      this.page += 1;
      this.render();
      this.pager.lastElementChild?.focus();
    });
    next.disabled = this.page + 1 === pages;
    this.pager.hidden = pages < 2;
    this.pager.replaceChildren(prior, element("span", `Page ${this.page + 1} of ${pages}`), next);
  }

  renderDetails(item) {
    this.details.hidden = !item;
    if (!item) {
      this.details.replaceChildren();
      return;
    }
    const {signal, time} = item;
    this.details.tabIndex = -1;
    this.details.replaceChildren(
      element("h3", `Signal ${signal.id}`),
      definitions([
        ["Original reading", signal.raw],
        ["Source", signal.source],
        ["Lane", signal.lane ?? "Reference start"],
        ["Reference interval", bounds(time)],
        ["Clock status", labelStatus(item.status)],
        ["Calibration marks", item.marks?.join(", ") || "—"],
      ]),
    );
  }
}

