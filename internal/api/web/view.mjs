export function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) {
    node.textContent = text;
  }
  if (className) {
    node.className = className;
  }
  return node;
}

export function button(title, activate) {
  const action = element("button", title);
  action.type = "button";
  action.addEventListener("click", activate);
  return action;
}

export function fillSelect(select, options, emptyLabel) {
  const previous = select.value;
  const entries = emptyLabel === undefined ? [] : [["", emptyLabel]];
  entries.push(...options);
  const nodes = entries.map(([value, label]) => new Option(label, value));
  select.replaceChildren(...nodes);
  if (entries.some(([value]) => value === previous)) {
    select.value = previous;
  }
}

export function table(heads, rows, label, empty = "No rows to display.") {
  if (rows.length === 0) {
    return element("p", empty, "empty");
  }
  const table = element("table");
  table.setAttribute("aria-label", label);
  const headerRow = table.createTHead().insertRow();
  for (const title of heads) {
    const th = element("th", title);
    th.scope = "col";
    headerRow.append(th);
  }
  const tbody = table.createTBody();
  for (const row of rows) {
    const tr = tbody.insertRow();
    for (const value of row) {
      const td = tr.insertCell();
      if (value instanceof Node) {
        td.append(value);
      } else {
        td.textContent = value ?? "—";
      }
    }
  }
  const scroller = element("div", undefined, "scroller");
  scroller.tabIndex = 0;
  scroller.setAttribute("aria-label", label);
  scroller.append(table);
  return scroller;
}

export function definitions(entries) {
  const list = element("dl", undefined, "data-list");
  for (const [key, value] of entries) {
    list.append(element("dt", key), element("dd", value ?? "—"));
  }
  return list;
}

export function metric(title, value) {
  const card = element("div", undefined, "metric");
  card.append(element("span", title), element("strong", value));
  return card;
}

export function bounds(interval) {
  if (!interval) {
    return "—";
  }
  if (interval.lo_ms === interval.hi_ms) {
    return `${interval.lo_ms} ms`;
  }
  return `${interval.lo_ms} to ${interval.hi_ms} ms`;
}

export function labelStatus(status) {
  return ({
    active: "Active",
    awaiting_marks: "Awaiting marks",
    bounded: "Bounded",
    ambiguous: "Ambiguous",
    interpolated: "Between marks",
    mapped: "Mapped",
    missing: "Missing",
    observed: "Observed",
    order_conflict: "Order conflict",
    order_uncertain: "Order uncertain",
    outside_calibration: "Outside calibration",
    reference: "Reference clock",
    selected: "Selected",
    suspended: "Suspended",
    uncalibrated: "Missing marks",
    unresolved: "Unresolved",
  })[status] || status;
}

export function queryPath(path, query) {
  return `${path}?${new URLSearchParams(query)}`;
}

export function trialPath(id, resource = "") {
  return `/trials/${encodeURIComponent(id)}${resource}`;
}

export class RequestFailure extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

export async function getJSON(url, init) {
  const response = await fetch(url, init);
  const data = await response.json().catch(() => null);
  if (!response.ok || data === null) {
    throw new RequestFailure(data?.error || `Request returned HTTP ${response.status}`, response.status);
  }
  return data;
}

export function sendJSON(path, content, method = "POST") {
  return getJSON(path, {
    method,
    body: JSON.stringify(content),
    headers: {"Content-Type": "application/json"},
  });
}

