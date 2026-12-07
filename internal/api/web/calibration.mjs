import {bounds, definitions, element, fillSelect, labelStatus, table} from "./view.mjs";

function nativeRange(first, last) {
  if (first === undefined || last === undefined) {
    return "No observations";
  }
  return first === last ? first : `${first} to ${last}`;
}

function calibrationDetails(row) {
  const entries = [
    ["Source type", row.source.kind],
    ["Clock relationship", labelStatus(row.mode)],
    ["Native sample range", nativeRange(row.first_sample, row.last_sample)],
    ["Native uncertainty radius", row.source.raw_radius],
    ["Mapped signals", `${row.counts.mapped} of ${row.counts.total}`],
    ["Without calibration", row.counts.uncalibrated],
    ["Outside usable anchors", row.counts.outside],
    ["Widest mapped interval", row.counts.widest_mapped_ms === undefined
      ? null : `${row.counts.widest_mapped_ms} ms`],
  ];
  if (row.spacing) {
    entries.push(
      ["Anchor span", nativeRange(row.spacing.raw_from, row.spacing.raw_to)],
      ["Center rate", `${row.spacing.center_rate} reference ms per native unit`],
      ["Change in anchor width", `${row.spacing.reference_width_change} ms`],
    );
  }
  return entries;
}

export class CalibrationView {
  constructor(select, output) {
    this.select = select;
    this.output = output;
    this.sources = [];
    select.addEventListener("change", () => this.render());
  }

  load(brief) {
    this.sources = brief.sources;
    fillSelect(this.select, this.sources.map(row => [row.source.id, row.source.id]));
    this.render();
  }

  render() {
    const row = this.sources.find(item => item.source.id === this.select.value);
    if (!row) {
      this.output.replaceChildren(element("p", "This trial has no clock sources.", "empty"));
      return;
    }
    const rows = row.marks.map(mark => [mark.id, mark.raw, bounds(mark.reference)]);
    const empty = row.mode === "reference"
      ? "The reference clock does not use anchors."
      : "There are no anchors recorded for this source.";
    this.output.replaceChildren(
      definitions(calibrationDetails(row)),
      element("h3", "Recorded calibration marks"),
      table(["Mark", "Native coordinate", "Reference interval"], rows, "Calibration marks", empty),
    );
  }
}

