import {element, fillSelect, sendJSON, trialPath} from "./view.mjs";

const categories = {
  procedure: "Procedure",
  equipment: "Equipment",
  follow_up: "Follow-up",
};

function timestamp(value) {
  const time = new Date(value);
  return time.toLocaleString(undefined, {dateStyle: "medium", timeStyle: "short"});
}

function findingHeading(finding) {
  const subject = finding.subject_id ? `${finding.subject} ${finding.subject_id}` : "whole trial";
  const head = element("header", undefined, "finding-head");
  head.append(
    element("h3", `#${finding.number} · ${categories[finding.kind]} · ${subject}`),
    element("span", finding.resolution ? "Resolved" : "Open"),
  );
  return head;
}

function resolutionDetail(resolution) {
  const box = element("div", undefined, "resolution");
  box.append(
    element("h4", "Resolution"),
    element("p", resolution.text, "finding-body"),
    element("p", `Trial r${resolution.trial_revision} · ${timestamp(resolution.recorded_at)}`, "finding-meta"),
  );
  return box;
}

function resolvingForm(finding, resolve) {
  const wrapper = element("details", undefined, "resolution");
  wrapper.append(element("summary", "Record a resolution"));
  const form = element("form");
  const label = element("label", "Resolution");
  const text = element("textarea");
  text.rows = 2;
  text.required = true;
  text.maxLength = 640;
  label.append(text);
  const submit = element("button", "Mark resolved");
  form.append(label, submit);
  form.addEventListener("submit", event => {
    event.preventDefault();
    resolve(finding.number, text.value, submit);
  });
  wrapper.append(form);
  return wrapper;
}

export class FindingsView {
  constructor(add, filter, target, listing, onChange, status) {
    Object.assign(this, {add, filter, target, listing, onChange, status});
    this.current = null;
    this.pending = false;
    add.elements.subject.addEventListener("change", () => this.renderTargets());
    add.addEventListener("submit", event => this.submitFinding(event));
    filter.addEventListener("submit", event => event.preventDefault());
    filter.addEventListener("change", () => this.renderList());
  }

  load(snapshot, reset) {
    if (reset) {
      this.add.reset();
      this.filter.reset();
    }
    this.current = snapshot.brief;
    this.renderTargets();
    this.renderList();
  }

  renderTargets() {
    if (!this.current) {
      return;
    }
    const fields = this.add.elements;
    const subject = fields.subject.value;
    this.target.hidden = subject === "trial";
    fields.subject_id.disabled = subject === "trial";
    let ids = [];
    if (subject === "lane") {
      ids = this.current.lanes.map(row => row.lane);
    } else if (subject === "source") {
      ids = this.current.sources.map(row => row.source.id);
    }
    fillSelect(fields.subject_id, ids.map(id => [id, id]));
  }

  renderList() {
    const {state, kind} = Object.fromEntries(new FormData(this.filter));
    const records = this.current.inspection.findings.filter(finding =>
      (!kind || finding.kind === kind)
      && (!state || (finding.resolution ? "resolved" : "open") === state),
    );
    if (!records.length) {
      this.listing.replaceChildren(element("p", "No findings match the selected filters.", "empty"));
      return;
    }
    const cards = records.map(finding => {
      const card = element("article", undefined, "subpanel");
      const meta = `Recorded on trial r${finding.trial_revision} · ${timestamp(finding.recorded_at)}`;
      card.append(
        findingHeading(finding),
        element("p", finding.text, "finding-body"),
        element("p", meta, "finding-meta"),
      );
      if (finding.resolution) {
        card.append(resolutionDetail(finding.resolution));
      } else {
        card.append(resolvingForm(finding, (number, text, submit) => this.mutate(
          `/findings/${number}/resolve`, {text}, submit, "Resolution recorded.",
        )));
      }
      return card;
    });
    this.listing.replaceChildren(...cards);
  }

  submitFinding(event) {
    event.preventDefault();
    const fields = Object.fromEntries(new FormData(this.add));
    this.mutate("/findings", fields, event.submitter, "Finding recorded.", () => {
      this.add.elements.text.value = "";
    });
  }

  async mutate(path, data, submit, message, clear) {
    if (!this.current || this.pending) {
      return;
    }
    this.pending = true;
    submit.disabled = true;
    const {trial, revision, inspection} = this.current;
    try {
      const version = {trial: revision, inspection: inspection.version};
      const saved = await sendJSON(trialPath(trial, `/workshop${path}`), {...data, version});
      if (this.current.trial === trial && this.current.revision === revision) {
        clear?.();
        await this.onChange(saved, trial, revision, message);
      }
    } catch (error) {
      if (this.current.trial === trial) {
        const hint = error.status === 409 ? " Open the trial again before retrying." : "";
        this.status(error.message + hint, true, this.add);
      }
    } finally {
      this.pending = false;
      submit.disabled = false;
    }
  }
}

