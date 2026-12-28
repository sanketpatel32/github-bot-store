// Copyright (c) 2026 Sanket Patel. MIT license.

// The homepage uses the same preview as a real report, without a workflow
// download. Selections live only for the duration of the report dialog.
function renderTrial(root, data, key, demo = false) {
  const bot = BOTS.find(b => b.name === Triage.rules[key].bot);
  const field = Setup.trialFields[bot.name];
  const issue = key === "idle" || key === "triage";
  const unit = issue ? "issues" : "pull requests";
  const delays = key === "idle" ? [30,90,180,365] : [24,48,72,168];
  const label = {idle:"Warn after",triage:"Label after",reviews:"Remind after"}[key];
  let delay = demo ? 90 : delays[0];
  const selected = new Set();
  const excluded = new Set();
  const pageSize = 6;
  let preview, matches, offset = 0;
  const find = selector => root.querySelector(selector);
  const date = new Date(data.checked).toLocaleDateString("en-GB",{day:"numeric",month:"short",year:"numeric",timeZone:"UTC"});
  root.innerHTML = `
    <div class="trial-settings">
      ${field ? `<fieldset><legend>${label}</legend>
        <div class="delay-options">${delays.map(n=>`<label>
          <input type="radio" name="${root.id}-delay" value="${n}" ${n===delay ? "checked" : ""}>
          <span>${key === "idle" ? n + " days" : n === 24 ? "1 day" : (n/24) + " days"}</span></label>`).join("")}
        </div></fieldset>` : "<h2>Age labels</h2>"}
      <p class="trial-summary" role="status"></p>
      <div class="trial-bar" aria-hidden="true"><span></span></div>
      <details class="trial-hold" hidden><summary></summary><p></p></details>
      <div class="trial-effect">
        <h3>${icon("bot")} ${({idle:"Add the stale label and comment",triage:"Add a label",reviews:"Post one comment per PR",aging:"Update the age label"})[key]}</h3>
        <p></p>
      </div>
    </div>
    <div class="trial-items">
      <div class="trial-source"><strong>${icon("repo")} ${esc(data.repo)}</strong><span>${demo ? "6 example issues · " : ""}${date}</span></div>
      ${demo ? "" : `<div class="trial-tools">
        <label class="reference-filter">${icon("search")}<span class="sr-only">Search trial items</span>
          <input type="search" placeholder="Title or #123" autocomplete="off" spellcheck="false">
        </label>
        <button type="button" class="text-btn pick">Select visible</button>
      </div>`}
      <div class="trial-rows"></div>
      <div class="trial-pages" hidden>
        <button type="button" class="text-btn prev">${icon("back")} Previous</button>
        <span role="status"></span>
        <button type="button" class="text-btn next">Next ${icon("arrow")}</button>
      </div>
    </div>
    <div class="trial-end">
      ${demo ? "" : `<div class="trial-selection">
        <span role="status"></span><button class="text-btn clear" type="button">Clear all</button>
        <div class="chosen"></div>
      </div>
      <p class="trial-change" role="status"></p>
      <p>Choose up to ten items. The manual workflow rechecks only those numbers and logs changes by default.</p>`}
      <div class="actions">
        ${demo ? "" : `<button class="btn primary trial-zip" type="button">${icon("download")} Download trial ZIP</button>`}
        <button class="${demo ? "text-btn" : "btn"} save-plan" type="button">${icon("download")} Save ${demo ? "example " : ""}plan</button>
      </div>
      ${demo ? "" : `<details class="trial-help"><summary>How to run the trial</summary>
        <p>Review the ZIP and commit its <code>.github</code> folder to the default branch of <bdi>${esc(data.repo)}</bdi>. In GitHub Actions, choose <code>trial-${bot.name}</code> and <strong>Run workflow</strong>.</p>
        <p>Leave <strong>Apply changes</strong> off. Read the proposed action for each item in the run summary. To allow changes, start a new run with that option checked. It never runs on a schedule.${key === "idle" ? " This trial never closes issues." : ""}</p>
        <p>${data.private ? "Keep the plan private. It includes item titles." : "The plan is a Markdown checklist for sharing or review."} The ZIP includes the repository and selected numbers, without item titles.</p>
      </details>
      <p class="trial-status" role="status"></p>`}
    </div>`;

  const rows = find(".trial-rows");
  const query = find("input[type=search]");
  const visible = () => matches.slice(offset,offset+pageSize);
  function pageSelection() {
    const allowed = visible().filter(row=>!row.skip).map(row=>row.item.number);
    const available = allowed.filter(n=>!selected.has(n));
    const add = available.slice(0,10-selected.size);
    const remove = allowed.filter(n=>selected.has(n));
    return {add,remove,limited:available.length > add.length};
  }
  function updateSelection() {
    find(".save-plan").disabled = !selected.size;
    for (const input of rows.querySelectorAll("input")) {
      input.checked = selected.has(Number(input.value));
      input.disabled = !input.checked && selected.size >= 10;
      if (demo) input.closest(".trial-row").querySelector(".trial-action").textContent = input.checked ? "Warn" : "Skip";
    }
    if (demo) {
      find(".trial-summary").innerHTML = `<strong>${selected.size} of ${preview.rows.length}</strong> issues would get a reminder.`;
      find(".trial-bar span").style.inlineSize = (selected.size / preview.rows.length * 100) + "%";
      return;
    }
    find(".trial-status").textContent = "";
    find(".trial-zip").disabled = find(".clear").disabled = !selected.size;
    find(".trial-selection span").textContent = `${selected.size} of 10 selected`;
    $("trial-review").textContent = `Review (${selected.size})`;
    $("trial-review").disabled = !selected.size;
    find(".chosen").innerHTML = [...selected].map(n =>
      `<button type="button" class="btn" value="${n}" aria-label="Remove #${n}">#${n} ${icon("close")}</button>`).join("");
    const {add,remove,limited} = pageSelection();
    find(".pick").disabled = !add.length && !remove.length;
    find(".pick").textContent = add.length ? (limited ? "Select first " : "Select ") + add.length :
      remove.length ? "Clear page" : limited ? "Limit reached" : "Select visible";
  }
  function list() {
    const batch = visible();
    rows.innerHTML = batch.map(({item,skip,action,hours})=>{
      const n = item.number;
      const age = hours == null ? "" : hours < 48 ? hours + " hr" : Math.floor(hours/24).toLocaleString("en") + " days";
      const what = key === "idle" ? "quiet" : key === "reviews" ? "waiting" : "open";
      return `<div class="trial-row${skip ? " skipped" : ""}">
        ${skip ? '<span></span>' : `<label class="pick-one"><input type="checkbox" value="${n}" aria-label="Select #${n} ${esc(item.title)}"></label>`}
        <a href="${esc(Triage.url(data,item))}" target="_blank" rel="noreferrer">
          <span class="number">#${n}</span><bdi>${esc(item.title).replace(/\x60([^\x60]+)\x60/g,"<code>$1</code>")}</bdi></a>
        <span class="trial-age">${age ? age + " " + what : "Age unknown"}</span>
        <span class="trial-action">${esc(demo && skip ? "Skip" : skip || action)}</span>
      </div>`;
    }).join("") || '<p class="trial-empty" role="status">No matches. Try a different title or number.</p>';
    find(".trial-pages").hidden = matches.length <= pageSize;
    find(".trial-pages span").textContent = `${offset+1}–${offset+batch.length} of ${matches.length}`;
    find(".prev").disabled = !offset;
    find(".next").disabled = offset + pageSize >= matches.length;
    updateSelection();
  }
  function filter() {
    const value = query?.value.trim().toLowerCase() || "";
    matches = preview.rows.filter(({item}) => /^#\d+$/.test(value) ? "#" + item.number === value :
      ("#" + item.number + " " + item.title).toLowerCase().includes(value));
    offset = 0;
    list();
  }
  function calculate() {
    preview = Triage.trialPreview(data,key,delay);
    const eligible = preview.rows.filter(row=>!row.skip);
    const total = preview.rows.length;
    const noun = total === 1 ? unit.slice(0,-1) : unit;
    if (!demo) {
      find(".trial-summary").innerHTML = `<strong>${eligible.length} of ${total}</strong> ${noun} eligible for this trial.`;
      find(".trial-bar span").style.inlineSize = (eligible.length / total * 100) + "%";
    }
    find(".trial-effect p").textContent = preview.message;
    const held = preview.held;
    find(".trial-hold").hidden = !held.length;
    if (held.length) {
      find(".trial-hold summary").textContent = `${held.length} ${held.length===1?"PR":"PRs"} skipped for build problems`;
      find(".trial-hold p").innerHTML = "Check the failed or blocked runs before asking for review. " +
        held.map(({build})=>`<a href="${esc(Triage.url(data,build))}" target="_blank" rel="noreferrer">PR #${build.pull} build ${icon("out")}</a>`).join(" ");
    }
    const previousSize = selected.size;
    for (const {item,skip} of preview.rows) {
      if (skip) selected.delete(item.number);
      else if (demo && !excluded.has(item.number)) selected.add(item.number);
    }
    if (!demo) {
      const removed = previousSize-selected.size;
      find(".trial-change").textContent = removed ? `Removed ${removed} ${removed === 1 ? "item that no longer meets" : "items that no longer meet"} the delay.` : "";
    }
    filter();
  }
  find(".delay-options")?.addEventListener("change",e=>{
    delay = Number(e.target.value);
    calculate();
  });
  find(".save-plan").onclick = () => download(bot.name+"-plan.md", Triage.trialMarkdown(data,key,preview,selected),"text/markdown");
  rows.onchange = e => {
    const n = Number(e.target.value);
    if (e.target.checked && selected.size < 10) {
      selected.add(n);
      excluded.delete(n);
    } else {
      selected.delete(n);
      if (demo) excluded.add(n);
    }
    updateSelection();
  };
  if (!demo) {
    $("trial-review").onclick = () => find(".trial-zip").focus();
    query.oninput = filter;
    find(".pick").onclick = () => {
      const {add,remove} = pageSelection();
      if (add.length) for (const n of add) selected.add(n);
      else for (const n of remove) selected.delete(n);
      updateSelection();
    };
    find(".clear").onclick = () => { selected.clear(); updateSelection(); query.focus(); };
    find(".chosen").onclick = e => {
      const button = e.target.closest("button");
      if (!button) return;
      selected.delete(Number(button.value));
      updateSelection();
      (find(".chosen button") || query).focus();
    };
    function turnPage(step) {
      offset += pageSize * step;
      list();
      rows.querySelector("input:enabled, a").focus();
    }
    find(".prev").onclick = () => turnPage(-1);
    find(".next").onclick = () => turnPage(1);
    find(".trial-zip").onclick = async e => {
      const button = e.currentTarget;
      const status = find(".trial-status");
      if (button.ariaDisabled === "true" || !selected.size) return;
      button.ariaDisabled = "true";
      status.textContent = "Preparing the workflow…";
      const numbers = [...selected];
      const original = preview;
      try {
        const source = await loadSources();
        if (!button.isConnected || original !== preview || numbers.join() !== [...selected].join()) return;
        const yaml = Setup.trial(bot,data.repo,numbers,delay);
        download("trial-"+bot.name+".zip",Kit.build(source,bot.name,"trial",yaml),"application/zip");
        status.textContent = "Trial ready. Review the workflow before committing it.";
        find(".trial-help").open = true;
      } catch {
        status.textContent = "Couldn’t build the trial. Reload the page and try again.";
      } finally { button.ariaDisabled = "false"; }
    };
  }
  calculate();
}
