import {bounds, button, element, labelStatus, sendJSON, trialPath} from "./view.mjs";

// A touch qualifies exactly when its projected interval falls fully inside
// the window; the server re-checks this rule on every save.
function qualified(time, window) {
  return Boolean(time) && time.lo_ms >= window.from_ms && time.hi_ms < window.to_ms;
}

export class SelectionsView {
  constructor(root, refresh, status, inspect) {
    Object.assign(this, {root, refresh, status, inspect});
    this.current = null;
    this.pending = false;
  }

  load(snapshot) {
    this.current = snapshot;
    this.render();
  }

  render() {
    const {review} = this.current;
    const times = new Map((review.replay.observations ?? []).map(item => [item.signal.id, item.time]));
    const cards = (review.replay.boundaries ?? []).map(boundary => this.boundaryCard(boundary, times));
    if (!cards.length) {
      this.root.replaceChildren(element("p", "This trial has no planned windows.", "empty"));
      return;
    }
    this.root.replaceChildren(...cards);
  }

  boundaryCard(boundary, times) {
    const touch = boundary.touch;
    const card = element("article", undefined, "subpanel");
    const head = element("header", undefined, "finding-head");
    head.append(
      element("h3", `${boundary.lane} · leg ${boundary.leg}`),
      element("span", labelStatus(touch.status)),
    );
    card.append(head);
    card.append(element("p",
      `Window [${boundary.window.from_ms}, ${boundary.window.to_ms}) ms`, "finding-meta"));
    const saved = touch.selection;
    if (saved?.status === "suspended") {
      card.append(
        element("p",
          `Saved selection ${saved.signal} is suspended: ${saved.reason} Automatic pairing is in use.`,
          "status error"),
        this.withdrawButton(boundary),
      );
    } else if (saved?.status === "active") {
      card.append(
        element("p", `Manually selected ${saved.signal} for this leg.`, "status"),
        this.withdrawButton(boundary),
      );
    }
    if (touch.candidates?.length) {
      card.append(this.candidateList(boundary, times));
    }
    return card;
  }

  candidateList(boundary, times) {
    const touch = boundary.touch;
    const count = touch.candidates.length;
    const box = element("details", undefined, "resolution");
    box.append(element("summary", `${count} touch ${count === 1 ? "candidate" : "candidates"} in this window`));
    const list = element("ul", undefined, "candidate-list");
    for (const id of touch.candidates) {
      const time = times.get(id);
      const item = element("li");
      item.append(button(id, () => this.inspect(id)), document.createTextNode(` · ${bounds(time)}`));
      if (!qualified(time, boundary.window)) {
        item.append(document.createTextNode(" · not fully inside the window"));
      } else if (touch.selection?.status === "active" && touch.selection.signal === id) {
        item.append(document.createTextNode(" · saved for the split"));
      } else {
        const use = button("Use for splits", () => this.choose(boundary, id, use));
        item.append(document.createTextNode(" · "), use);
      }
      list.append(item);
    }
    box.append(list);
    return box;
  }

  withdrawButton(boundary) {
    return button("Withdraw selection", event => this.withdraw(boundary, event.currentTarget));
  }

  seat(boundary) {
    return `/workshop/selections/${encodeURIComponent(boundary.lane)}/${boundary.leg}`;
  }

  choose(boundary, signal, submit) {
    this.mutate("PUT", this.seat(boundary), {signal}, submit,
      `Selected ${signal} for ${boundary.lane} leg ${boundary.leg}.`);
  }

  withdraw(boundary, submit) {
    this.mutate("POST", `${this.seat(boundary)}/withdraw`, {}, submit,
      `Selection withdrawn for ${boundary.lane} leg ${boundary.leg}; automatic pairing restored.`);
  }

  async mutate(method, path, data, submit, message) {
    if (!this.current || this.pending) {
      return;
    }
    this.pending = true;
    submit.disabled = true;
    const {brief} = this.current;
    try {
      const version = {trial: brief.revision, selection: brief.selections.version};
      await sendJSON(trialPath(brief.trial, path), {...data, version}, method);
      await this.refresh(message);
    } catch (error) {
      const stale = error.status === 409;
      this.status(error.message + (stale ? " The view was refreshed to the current state." : ""), true);
      if (stale) {
        await this.refresh();
      }
    } finally {
      this.pending = false;
      submit.disabled = false;
    }
  }
}
