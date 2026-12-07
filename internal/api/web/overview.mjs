import {bounds, button, labelStatus, metric, table} from "./view.mjs";

function pickControl(pick, inspect) {
  if (pick.signal) {
    return button(pick.signal, () => inspect(pick.signal));
  }
  if (pick.candidates?.length) {
    return `${labelStatus(pick.status)} (${pick.candidates.length})`;
  }
  return labelStatus(pick.status);
}

function measurementRow(split, kind, measurement, inspect) {
  return [
    split.lane,
    split.leg,
    kind,
    labelStatus(measurement.status),
    bounds(measurement.duration),
    pickControl(measurement.from, inspect),
    pickControl(measurement.to, inspect),
  ];
}

function tally(row) {
  return `${row.observed} observed · ${row.missing} missing · ${row.ambiguous} ambiguous`;
}

export function writeOverview(nodes, snapshot, inspect) {
  const {brief, review} = snapshot;
  const s = brief.capture;
  nodes.summary.replaceChildren(
    metric("Start status", labelStatus(brief.start.status)),
    metric("Observations mapped", `${s.mapped} / ${s.observations}`),
    metric("Recorded reference span", bounds(s.reference)),
    metric("Open inspection findings", brief.finding_counts.open),
  );
  const lanes = brief.lanes.map(row => [
    row.lane, row.planned, tally(row.touches), row.planned > 1 ? tally(row.leaves) : null,
    `${row.mapped_total} / ${row.signal_total}`,
  ]);
  nodes.lanes.replaceChildren(table(
    ["Lane", "Planned legs", "Touch picks", "Leave picks", "Mapped signals"],
    lanes, "Lane coverage", "This trial has no planned lanes.",
  ));
  const splits = [];
  for (const row of review.splits) {
    splits.push(measurementRow(row, "Swim", row.swim, inspect));
    if (row.exchange) {
      splits.push(measurementRow(row, "Exchange", row.exchange, inspect));
    }
  }
  nodes.splits.replaceChildren(table(
    ["Lane", "Leg", "Measure", "Status", "Time range", "From", "To"],
    splits, "Native splits", "This trial has no split rows.",
  ));
}

