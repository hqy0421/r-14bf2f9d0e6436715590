import {bounds, element} from "./view.mjs";

const NS = "http://www.w3.org/2000/svg";
const LEFT = 112;
const RIGHT = 976;
const TOP = 38;
const TRACK = 36;
const MAX_SIGNALS = 2400;

function svg(tag, attrs, title, value) {
  const node = document.createElementNS(NS, tag);
  for (const [key, v] of Object.entries(attrs)) {
    node.setAttribute(key, String(v));
  }
  if (title) {
    node.append(svg("title", {}, undefined, title));
  }
  if (value !== undefined) {
    node.textContent = value;
  }
  return node;
}

function captureRange(observations) {
  let lo = Infinity;
  let hi = -Infinity;
  for (const {time} of observations) {
    lo = Math.min(lo, time.lo_ms);
    hi = Math.max(hi, time.hi_ms);
  }
  return lo <= hi ? {lo, hi} : null;
}

function planRange(windows) {
  let lo = Infinity;
  let hi = -Infinity;
  for (const {window} of windows) {
    lo = Math.min(lo, window.from_ms);
    hi = Math.max(hi, window.to_ms);
  }
  return lo < hi ? {lo, hi} : null;
}

function viewport(windows, observations, fit) {
  const plan = planRange(windows);
  const capture = captureRange(observations);
  if (fit === "schedule") {
    return plan;
  }
  if (fit === "capture") {
    return capture;
  }
  if (!plan || !capture) {
    return plan || capture;
  }
  return {lo: Math.min(plan.lo, capture.lo), hi: Math.max(plan.hi, capture.hi)};
}

function tickValues(lo, hi) {
  if (hi <= lo) {
    return [lo];
  }
  const ideal = (hi - lo) / 7;
  const power = 10 ** Math.floor(Math.log10(ideal));
  const step = Math.max(1, [1, 2, 5, 10].find(n => n * power >= ideal) * power);
  const list = [];
  for (let value = Math.ceil(lo / step) * step; value <= hi; value += step) {
    list.push(value);
  }
  return list;
}

function renderAxis(chart, range, x, height) {
  const format = new Intl.NumberFormat("en", {notation: "compact", maximumFractionDigits: 2});
  for (const value of tickValues(range.lo, range.hi)) {
    const offset = x(value);
    chart.append(
      svg("line", {x1: offset, x2: offset, y1: TOP - 6, y2: height - 14, class: "tick"}),
      svg("text", {x: offset, y: 22, "text-anchor": "middle", fill: "currentColor"},
        `${value} reference ms`, format.format(value)),
    );
  }
}

function laneOffsets(chart, ids) {
  const pairs = ids.map((id, index) => [id, TOP + (index + .5) * TRACK]);
  for (const [id, y] of pairs) {
    const label = id === "" ? "Reference" : id;
    const display = label.length > 14 ? label.slice(0, 13) + "…" : label;
    const text = svg("text", {x: LEFT - 10, y: y + 4, "text-anchor": "end", fill: "currentColor"});
    text.append(document.createTextNode(display), svg("title", {}, undefined, label));
    chart.append(text);
  }
  return new Map(pairs);
}

function stops(range, x, low, high) {
  if (high < range.lo || low > range.hi) {
    return null;
  }
  return [x(Math.max(range.lo, low)), x(Math.min(range.hi, high))];
}

function renderWindows(chart, ranges, positions, range, x) {
  for (const {lane, leg, window} of ranges) {
    const edges = stops(range, x, window.from_ms, window.to_ms);
    if (!edges || window.to_ms <= range.lo) {
      continue;
    }
    const [a, b] = edges;
    const y = positions.get(lane);
    chart.append(svg("rect", {
      x: a, y: y - 13, width: Math.max(1, b - a), height: 26, rx: 3, class: "window",
    }, `${lane}, leg ${leg}, [${window.from_ms}, ${window.to_ms}) ms`));
    if (b - a >= 20) {
      chart.append(svg("text", {x: a + 4, y: y + 4, fill: "currentColor"}, undefined, leg));
    }
  }
}

function renderObservations(chart, observations, positions, range, x) {
  for (const {signal, time} of observations.slice(0, MAX_SIGNALS)) {
    const edges = stops(range, x, time.lo_ms, time.hi_ms);
    if (!edges) {
      continue;
    }
    const [a, b] = edges;
    const y = positions.get(signal.lane ?? "") + (signal.kind === "leave" ? 9 : -8);
    const css = `signal-${signal.kind}`;
    const label = `${signal.id} · ${signal.kind} · ${bounds(time)}`;
    if (b - a <= 1) {
      chart.append(svg("circle", {cx: a, cy: y, r: 3, class: css}, label));
    } else {
      chart.append(
        svg("line", {x1: a, x2: b, y1: y, y2: y, class: `stem ${css}`}, label),
        svg("line", {x1: a, x2: a, y1: y - 3, y2: y + 3, class: css}),
        svg("line", {x1: b, x2: b, y1: y - 3, y2: y + 3, class: css}),
      );
    }
  }
}

export function renderTimeline(out, replay, laneReports, lane, fit) {
  const laneIDs = laneReports.map(row => row.lane).filter(id => !lane || id === lane);
  const selected = new Set(laneIDs);
  const windows = (replay.boundaries || []).filter(item => selected.has(item.lane));
  const observations = (replay.observations || []).filter(item =>
    item.time && (!item.signal.lane || selected.has(item.signal.lane)),
  );
  const range = viewport(windows, observations, fit);
  if (!range) {
    out.replaceChildren(element("p", "There is no timed content in this range.", "empty"));
    return;
  }
  if (range.lo === range.hi) {
    range.lo -= 1;
    range.hi += 1;
  }
  const tracks = laneIDs.includes("") ? laneIDs : ["", ...laneIDs];
  const height = TOP + tracks.length * TRACK + 14;
  const chart = svg("svg", {
    role: "img", viewBox: `0 0 1000 ${height}`, class: "timeline-svg",
    "aria-label": `Reference timeline from ${range.lo} to ${range.hi} milliseconds`,
  });
  const x = value => LEFT + (value - range.lo) * (RIGHT - LEFT) / (range.hi - range.lo);
  renderAxis(chart, range, x, height);
  const positions = laneOffsets(chart, tracks);
  renderWindows(chart, windows, positions, range, x);
  const visible = observations.filter(({time}) => stops(range, x, time.lo_ms, time.hi_ms));
  renderObservations(chart, visible, positions, range, x);
  const scroller = element("div", undefined, "scroller");
  scroller.tabIndex = 0;
  scroller.append(chart);
  const legend = element("p",
    "Pale blocks show planned windows. Green marks are touches, orange marks are departures, and violet marks are starts.",
    "legend",
  );
  scroller.append(legend);
  if (visible.length > MAX_SIGNALS) {
    scroller.append(element("p",
      `Drawing the first ${MAX_SIGNALS} of ${visible.length} visible observations. The observations view lists all readings.`,
      "legend",
    ));
  }
  out.replaceChildren(scroller);
}

