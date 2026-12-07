import {CalibrationView} from "./calibration.mjs";
import {FindingsView} from "./findings.mjs";
import {ObservationsView} from "./observations.mjs";
import {writeOverview} from "./overview.mjs";
import {SelectionsView} from "./selections.mjs";
import {renderTimeline} from "./timeline.mjs";
import {fillSelect, getJSON, queryPath, sendJSON, trialPath} from "./view.mjs";

const byID = id => document.getElementById(id);
const panes = [...document.querySelectorAll("[data-panel]")];
const nav = [...byID("views").querySelectorAll("[data-view]")];
const openForm = byID("open-form");
const idField = byID("trial-id");
const moreTrials = byID("more-trials");
const intakeForm = byID("import-form");
const dropdown = byID("timeline-lane");
const fit = byID("timeline-fit");
const calibration = new CalibrationView(byID("source-id"), byID("calibration-info"));
const observations = new ObservationsView(
  byID("observations-filter"), byID("observation-table"), byID("observation-total"),
  byID("observation-pager"), byID("observation-details"), byID("readings-export"),
);
let snapshot;
let request;
let opening = 0;
let catalogCursor;
let catalogInFlight = false;

function status(message, error = false, within) {
  if (within) {
    let local = within.querySelector(".inline-status");
    if (!local) {
      local = document.createElement("p");
      local.className = "status inline-status";
      local.setAttribute("role", "status");
      within.append(local);
    }
    local.textContent = message;
    local.classList.toggle("error", error);
    return;
  }
  const output = byID("status");
  output.textContent = message;
  output.classList.toggle("error", error);
}

const findings = new FindingsView(
  byID("add-finding"), byID("findings-filter"), byID("finding-target"), byID("findings-list"),
  async (saved, trial, revision, message) => {
    if (snapshot.brief.trial !== trial || snapshot.brief.revision !== revision) {
      return;
    }
    const update = {...snapshot, brief: {...snapshot.brief, inspection: saved}};
    update.brief.finding_counts = {
      open: saved.findings.filter(item => !item.resolution).length,
      resolved: saved.findings.filter(item => item.resolution).length,
      recorded_on_earlier_revision: saved.findings.filter(item => item.trial_revision !== revision).length,
    };
    render(update);
    status(message, false, byID("add-finding"));
  },
  status,
);

function inspect(id) {
  jump("observations");
  observations.choose(id);
}

async function refreshDesk(message) {
  if (!snapshot) {
    return;
  }
  const id = snapshot.brief.trial;
  try {
    const result = await getJSON(trialPath(id, "/workshop"));
    if (snapshot && snapshot.brief.trial === id) {
      render(result);
      if (message) {
        status(message);
      }
    }
  } catch (error) {
    status(error.message, true);
  }
}

const selections = new SelectionsView(byID("touch-selections"), refreshDesk, status, inspect);

function jump(view) {
  for (const panel of panes) {
    panel.hidden = panel.id !== view;
  }
  for (const action of nav) {
    action.setAttribute("aria-pressed", String(action.dataset.view === view));
  }
}

function draw() {
  if (snapshot) {
    renderTimeline(byID("timeline"), snapshot.review.replay, snapshot.brief.lanes, dropdown.value, fit.value);
  }
}

function render(result) {
  const changed = !snapshot || snapshot.brief.trial !== result.brief.trial;
  const {brief} = result;
  snapshot = result;
  document.title = `${brief.trial} · RelayClock`;
  idField.value = brief.trial;
  const badge = byID("revision");
  badge.textContent = `${brief.trial} · trial r${brief.revision} · inspection v${brief.inspection.version}`;
  badge.hidden = false;
  byID("workspace").hidden = false;

  const revision = {revision: brief.revision};
  byID("splits-export").href = trialPath(brief.trial, "/splits.csv");
  byID("calibration-export").href = queryPath(trialPath(brief.trial, "/workshop/calibration.csv"), revision);
  byID("lanes-export").href = queryPath(trialPath(brief.trial, "/workshop/lanes.csv"), revision);
  fillSelect(dropdown, brief.lanes.map(row => [row.lane, row.lane]), "All lanes");
  if (changed) {
    dropdown.value = "";
    fit.value = "combined";
    jump("overview");
    status("", false, byID("add-finding"));
  }
  writeOverview({summary: byID("summary"), lanes: byID("lanes"), splits: byID("splits")}, result, inspect);
  draw();
  calibration.load(brief);
  observations.load(result, changed);
  findings.load(result, changed);
  selections.load(result);
}

function setAddress(id) {
  const url = new URL(location.href);
  url.searchParams.set("trial", id);
  history.replaceState(null, "", url);
}

async function openTrial(id) {
  const sequence = ++opening;
  request?.abort();
  request = new AbortController();
  status(`Opening ${id}…`);
  try {
    const result = await getJSON(trialPath(id, "/workshop"), {signal: request.signal});
    if (sequence === opening) {
      render(result);
      status(`Opened ${id}.`);
      setAddress(id);
    }
  } catch (error) {
    if (sequence === opening) {
      status(error.message, true);
    }
  }
}

function addTrialOption(id) {
  const list = byID("known-ids");
  if ([...list.options].some(item => item.value === id)) {
    return;
  }
  list.append(new Option(id, id));
}

async function loadCatalog() {
  if (catalogInFlight) {
    return;
  }
  catalogInFlight = true;
  moreTrials.disabled = true;
  try {
    const data = await getJSON(queryPath("/workshop/catalog", catalogCursor ? {after: catalogCursor} : {}));
    data.trials.forEach(addTrialOption);
    catalogCursor = data.next;
    moreTrials.hidden = !catalogCursor;
  } catch {
    moreTrials.hidden = false;
    moreTrials.textContent = "Retry trial list";
  } finally {
    catalogInFlight = false;
    moreTrials.disabled = false;
  }
}

async function importTrial(event) {
  event.preventDefault();
  const file = intakeForm.elements.file.files[0];
  if (!file) {
    return;
  }
  if (file.size > 4 * 1024 * 1024) {
    status("The JSON file is larger than the 4 MiB request limit.", true);
    return;
  }
  const sequence = ++opening;
  request?.abort();
  const submit = event.submitter;
  submit.disabled = true;
  status("Importing file…");
  try {
    let data;
    try {
      data = JSON.parse(await file.text());
    } catch {
      throw new Error("The file does not contain a valid JSON document.");
    }
    const trial = await sendJSON("/trials", data);
    intakeForm.reset();
    addTrialOption(trial.id);
    if (sequence === opening) {
      await openTrial(trial.id);
    }
  } catch (error) {
    if (sequence === opening) {
      status(error.message, true);
    }
  } finally {
    submit.disabled = false;
  }
}

openForm.addEventListener("submit", event => {
  event.preventDefault();
  openTrial(idField.value.trim());
});
intakeForm.addEventListener("submit", importTrial);
moreTrials.addEventListener("click", loadCatalog);
for (const tab of nav) {
  tab.addEventListener("click", () => jump(tab.dataset.view));
}
for (const select of [dropdown, fit]) {
  select.addEventListener("change", draw);
}
byID("print-timeline").addEventListener("click", () => window.print());
loadCatalog();
const requestedTrial = new URL(location.href).searchParams.get("trial");
if (requestedTrial && /^[\w-]{1,64}$/.test(requestedTrial)) {
  openTrial(requestedTrial);
}

