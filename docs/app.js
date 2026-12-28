// Copyright (c) 2026 Sanket Patel. MIT license.

const $ = id => document.getElementById(id);
const icon = name => `<svg aria-hidden="true" class="icon"><use href="#i-${name}"/></svg>`;
const esc = value => String(value).replaceAll("&", "&amp;").replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;").replaceAll('"', "&quot;").replaceAll("'", "&#39;");
const projectURL = "https://github.com/sanketpatel32/repo-triage";

function download(filename, value, type) {
  const link = document.createElement("a");
  link.download = filename;
  link.href = URL.createObjectURL(new Blob([value], { type }));
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}

async function copy(node, status) {
  status.textContent = "";
  try {
    await navigator.clipboard.writeText(node.textContent);
    status.textContent = "Copied to clipboard.";
  } catch {
    const preview = node.closest("details");
    if (preview) preview.open = true;
    const range = document.createRange();
    range.selectNodeContents(node);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    node.scrollIntoView({ block: "nearest" });
    status.textContent = "Copy the selected text manually.";
  }
}

// A timestamped report from this project, rendered by the same path as live checks.
const example = Triage.validate(JSON.parse($("example").textContent));
let report = example;
const scanError = $("scan-error");
const repoField = $("repository");
const findingIcons = { failed:"run", pullFailed:"run", blocked:"alert", protected:"alert", reminders:"copy", outdated:"clock", breaking:"alert", ciEvents:"run", forkWrites:"pr",
  reviews:"pr", triage:"issue", release:"branch", aging:"clock", idle:"clock", titles:"pr" };

// These are the outcomes of this project's saved check, never live advice.
const cases = {
  protected: ["priority issues marked stale", "We changed the bot to skip priority issues."],
  reminders: ["duplicate release reminders", "The bot now updates one issue instead of opening another."],
  ciEvents: ["bots missing build results", "The bots now get notified when a GitHub Actions build finishes."],
  forkWrites: ["bots with limited access on forks", "We separated code tests from tasks like adding labels."]
};
const affectedCount = group => Triage.ruleFor(group).affected?.length ?? group.items.length;
$("cases").innerHTML = example.findings.map(group => {
  const { key } = group;
  const [title, outcome] = cases[key];
  return `<li><a href="#example/${key}">
    <span class="case-icon ${key}">${icon(findingIcons[key])}</span>
    <strong>${affectedCount(group)} ${title}</strong><span>${outcome}</span>${icon("caret")}
  </a></li>`;
}).join("");

function reportView(open) {
  $("check").classList.toggle("has-report",open);
  $("report").hidden = !open;
  $("examples").hidden = $("example-intro").hidden = open;
  $("start-over").hidden = !open;
  $("report-link").textContent = open ? "Report" : "Check a repo";
}

function startOver() {
  if (controller) return;
  reportView(false);
  report = example;
  $("report").replaceChildren();
  $("setup").replaceChildren();
  repoField.value = "";
  repoField.removeAttribute("aria-invalid");
  $("workflows").checked = false;
  scanError.textContent = $("scan-status").textContent = "";
  $("recovery").hidden = true;
  if (location.hash.startsWith("#example/")) history.replaceState(null,"","#check");
  window.scrollTo(0,0);
  repoField.focus({preventScroll:true});
}
$("start-over").onclick = startOver;

function timestamp(checked) {
  return new Date(checked).toLocaleString("en-GB", {day:"numeric", month:"short", year:"numeric", hour:"2-digit", minute:"2-digit", timeZoneName:"short", timeZone:"UTC"});
}
function flowLink(flow) {
  const target = Triage.url(report,{kind:"workflows",title:flow.file});
  return `<a class="flow" href="${esc(target)}" target="_blank" rel="noreferrer">${esc(flow.file)} ${icon("out")}</a>`;
}
function changeList(previous) {
  const {added, absent} = Triage.compare(previous,report);
  const date = esc(timestamp(previous.checked));
  const summary = added.length || absent.length ?
    `Since ${date} · ${added.length} new · ${absent.length} no longer seen` :
    `Same affected items as the scan on ${date}`;
  const entries = (matches, name, data) => matches.slice(0,10).map(({key,item}) => `<li>
    ${name} · ${Triage.rules[key].title} · <a href="${esc(Triage.url(data,item))}" target="_blank" rel="noreferrer">${esc(item.title)}</a></li>`).join("");
  return `<details class="changes">
    <summary>${summary}</summary>
    <p>Changes in the checked data only. Sampling and access can differ between reports.</p>
    ${added.length || absent.length ? `<ul>${entries(added,"New",report)}${entries(absent,"No longer seen",previous)}</ul>` : ""}
    ${added.length > 10 || absent.length > 10 ? "<p>Export Markdown for the full comparison.</p>" : ""}
  </details>`;
}

function renderReport(data, label, compare = true, selected = 0) {
  const previous = compare && report && report.repo.toLowerCase() === data.repo.toLowerCase() &&
    Date.parse(report.checked) < Date.parse(data.checked) ? report : null;
  report = Triage.validate(data);
  const { repo, branch, checked, findings, warnings, release } = report;
  const [owner, name] = repo.split("/");
  const sampled = report.coverage?.total > report.issues + report.pulls;
  const coverage = [["issue",sampled ? "Issues sampled" : "Open issues","Issues",report.issues], ["pr",sampled ? "PRs sampled" : "Open pull requests","PRs",report.pulls], ["run","Default branch builds","Builds",report.runs]];
  if (report.coverage?.pullHeads && report.coverage.pullHeads !== report.pulls) coverage.push(["pr","PR commits checked","PR commits",report.coverage.pullHeads]);
  if (report.coverage?.prRuns != null) coverage.push(["run","Pull request builds","PR builds",report.coverage.prRuns]);
  if (report.coverage?.workflowFiles != null) coverage.push(["branch","Workflow files","Files",report.coverage.workflowFiles]);
  if (report.coverage?.reviews) coverage.push(["clock","Review timelines","Timelines",report.coverage.reviews]);
  const notes = [...warnings];
  if (report.archived) notes.unshift("This repository is archived. Unarchive it before making changes.");
  if (!report.issuesEnabled) notes.unshift("Issues are disabled. Bots that open issues require this feature.");
  const showGroups = findings.some(g => Triage.rules[g.key].priority !== "Review");
  const filename = repo.replace("/", "-") + "-report-" + new Date(checked).toISOString().slice(0,10);
  reportView(true);
  if (report !== example && (location.hash.startsWith("#example/") || location.hash === "#example-intro")) history.replaceState(null,"","#check");
  $("recovery").hidden = true;
  $("report").innerHTML = `
    <div class="report-head">
      <div>
        <div class="repo-title">
          <h2 id="report-title" tabindex="-1"><a href="https://github.com/${repo}" target="_blank" rel="noreferrer">${icon("repo")}<span><span class="owner">${esc(owner)} / </span>${esc(name)}</span>${icon("out")}</a></h2>
          <span class="source">${label}</span>${report.private ? '<span class="source">Private</span>' : ""}
        </div>
        <p class="metadata">${icon("branch")} <bdi>${esc(branch)}</bdi> <span>·</span> <time datetime="${esc(checked)}">${esc(timestamp(checked))}</time></p>
      </div>
      <div class="actions">
        ${report.private || report === example ? "" : `<button class="icon-btn refresh" id="refresh" aria-label="Check ${repo} again" title="Check again">${icon("refresh")}</button>`}
        <button class="btn" id="save-json" title="Save a JSON file to reopen here">${icon("download")} Save report</button>
        <button class="btn" id="export" title="Download a Markdown summary">Export Markdown</button>
      </div>
    </div>
    ${report === example ? `<p class="example-note">We’ve since fixed these problems. <button class="text-btn" type="button" id="refresh">Check the repo today ${icon("arrow")}</button></p>` : ""}
    ${notes.length ? `<div class="notice">${notes.map(n => `<p>${esc(n)}</p>`).join("")}${report.coverage?.partial ? '<button type="button" class="text-btn" id="partial-local">Run locally</button>' : ""}</div>` : ""}
    ${previous ? changeList(previous) : ""}
    <div class="workspace">
      <div class="rail">
        <div class="rail-head"><h3>Findings</h3><span class="total">${findings.length}</span></div>
        <div class="findings" role="group" aria-label="Choose a finding">
          ${findings.map((group,i) => {
            const {key} = group;
            const {priority,title} = Triage.rules[key];
            const label = showGroups && (i === 0 || Triage.rules[findings[i-1].key].priority !== priority);
            return `${label ? `<h4 class="rank">${priority}</h4>` : ""}
              <button data-finding="${i}" aria-controls="evidence" aria-pressed="false">
                <span class="signal ${key}">${icon(findingIcons[key])}</span>
                <span>${title}</span><span class="total">${affectedCount(group)}</span>
              </button>`;
          }).join("")}
        </div>
        <div class="coverage"><h3>What we checked</h3>
          <dl>${coverage.map(([symbol,title,short,n]) => `<div><dt>${icon(symbol)}<span class="wide">${title}</span><span class="narrow">${short}</span></dt><dd>${n ?? "Unavailable"}</dd></div>`).join("")}</dl>
          ${release ? `<a class="compare" href="${esc(Triage.url(report, {kind:"compare"}))}" target="_blank" rel="noreferrer">${icon("branch")}${release.ahead} ${release.ahead === 1 ? "commit" : "commits"} since ${esc(release.tag)} ${icon("out")}</a>` : ""}
        </div>
      </div>
      <article id="evidence" aria-labelledby="finding-title"></article>
    </div>`;
  $("export").onclick = () => download(filename + ".md", Triage.markdown(report,previous), "text/markdown");
  $("save-json").onclick = () => download(filename + ".json", JSON.stringify(report,null,2) + "\n", "application/json");
  if ($("partial-local")) $("partial-local").onclick = () => $("local").click();
  if ($("refresh")) $("refresh").onclick = () => {
    repoField.value = report.repo;
    $("workflows").checked = report.coverage?.workflowFiles != null;
    $("scan").requestSubmit();
  };
  for (const button of document.querySelectorAll("[data-finding]")) {
    button.onclick = () => showFinding(Number(button.dataset.finding), true);
  }
  showFinding(selected, false);
}

function showFinding(index, move) {
  const group = report.findings[index];
  const panel = $("evidence");
  document.querySelectorAll("[data-finding]").forEach((button,i) => button.setAttribute("aria-pressed", String(index === i)));
  if (!group) {
    const partial = report.warnings.length > 0 || report.coverage?.partial;
    panel.innerHTML = `<div class="empty${partial ? " limited" : ""}">${icon(partial ? "alert" : "check")}
      <h3 id="finding-title">${partial ? "No problems found so far" : "Nothing needs attention here"}</h3>
      <p>${partial ? "Some checks couldn’t finish. See the notes above for what’s missing." :
        "We found no problems in the activity we checked. Save this report to compare it with a later check."}</p></div>`;
    return;
  }
  const { key, items } = group;
  const rule = Triage.ruleFor(group);
  const bot = bots.find(b => b.name === rule.bot);
  panel.dataset.rule = key;
  const flows = Triage.installed(report,key);
  const existing = rule.existing || flows.length > 0;
  const disabled = report.archived || (!report.issuesEnabled && ["failed","triage","idle","reminders","outdated","release"].includes(key));
  const kinds = new Set(items.map(item => item.kind));
  const unit = ["pullFailed","blocked"].includes(key) ? "run" : kinds.size > 1 ? "item" : ({issues:"issue", pull:"pull request", "actions/runs":"workflow",compare:"comparison",workflows:"workflow"})[items[0].kind];
  const summary = Triage.reminderStatus(report,group);
  const linked = flows.slice(0,3).map(f => `<span>${f.confirmed ? "Found in" : "Possible match in"} ${flowLink(f)}${f.active ? "" : " (inactive)"}</span>`).join("");
  const pulls = new Set(items.map(item => item.pull).filter(Boolean));
  const result = (rule.affected ? rule.affected.length + (rule.affected.length === 1 ? " bot in " : " bots in ") + items.length + " " : items.length + " affected ") + unit + (items.length === 1 ? "" : "s") +
    (pulls.size && items.every(i => i.pull) ? " on " + pulls.size + (pulls.size === 1 ? " PR" : " PRs") : "");
  const action = rule.affected?.length > 1 ? "Review " + rule.affected.length + " bot jobs" :
    rule.existing ? "See the fix" : existing ? "Review setup" : "Set up bot";
  const canTry = !disabled && ["idle","reviews","aging","triage"].includes(key);
  panel.innerHTML = `
    <div class="finding-nav">
      <button type="button" class="text-btn" id="back-to-list">${icon("back")} All findings</button>
      ${report === example ? "<span>Example · fixed</span>" : ""}
    </div>
    <h3 id="finding-title" tabindex="-1">${rule.title}</h3>
    <p class="explain">${rule.reason}</p>
    ${summary ? `<p class="comparison">${icon("branch")} <strong>${esc(summary)}</strong></p>` : ""}
    <section class="fix">
      <div class="fix-head">${icon(rule.manual ? "shield" : "bot")}<h4>${rule.manual ? "What to review" : rule.affected?.length > 1 ? "What to change" : esc(bot.title)}</h4></div>
      <p>${rule.fix}</p>
      ${linked ? `<div class="installed">${linked}</div>` : ""}
      ${canTry ? `<button type="button" class="text-btn" id="try-bot" aria-haspopup="dialog">Preview changes ${icon("arrow")}</button>` : ""}
      ${rule.manual ? "" : disabled ? '<p>Setup is unavailable for this repository.</p>' : `<button type="button" class="text-btn configure" aria-haspopup="dialog">${canTry ? "Full setup" : action} ${canTry ? "" : icon("arrow")}</button>`}
    </section>
    <div class="affected"><h4>${result}</h4>
      ${items.length > 10 ? `<label class="reference-filter">${icon("search")}<span class="sr-only">Search affected items</span><input type="search" id="reference-query" placeholder="Filter by title or number" autocomplete="off" spellcheck="false"></label>` : ""}
    </div>
    <p role="status" class="hint" id="reference-status"></p>
    <ul id="references"></ul><button class="text-btn" type="button" id="more" hidden></button>`;

  $("back-to-list").onclick = () => {
    document.querySelector(".findings [aria-pressed=true]").focus({preventScroll:true});
    document.querySelector(".rail").scrollIntoView({block:"start"});
  };
  let shown = 0;
  let matches = items;
  function showMore() {
    const batch = matches.slice(shown, shown + 10);
    for (const item of batch) {
      const symbol = {pull:"pr", issues:"issue", compare:"branch", "actions/runs":"run", workflows:"branch"}[item.kind];
      const id = item.kind === "workflows" ? "L" + item.line : item.kind === "compare" ? "" : item.pull ? "Logs" : "#" + item.number;
      const li = document.createElement("li");
      const detail = key === "protected" && !/^\[p[012]\]/i.test(item.title) || !["protected","reminders","outdated","titles"].includes(key);
      li.innerHTML = `<a href="${esc(Triage.url(report, item))}" target="_blank" rel="noreferrer">
        ${icon(symbol)}${id ? `<span class="number">${id}</span>` : ""}
        <span class="reference-text"><bdi>${esc(item.title).replace(/^\[([pP][012])\]\s*/, '<span class="priority">$1</span> ')}</bdi>
        ${detail ? `<small>${esc(item.detail)}</small>` : ""}</span>${icon("out")}</a>`;
      if (item.pull) li.insertAdjacentHTML("beforeend", `<a class="related" href="https://github.com/${report.repo}/pull/${item.pull}" target="_blank" rel="noreferrer">PR #${item.pull} ${icon("out")}</a>`);
      $("references").append(li);
    }
    if (shown && batch.length) $("references").children[shown].firstElementChild.focus();
    shown += batch.length;
    $("more").hidden = shown >= matches.length;
    $("more").textContent = `Show ${Math.min(10, matches.length - shown)} more`;
  }
  if ($("reference-query")) $("reference-query").oninput = event => {
    const query = event.target.value.trim().toLowerCase();
    matches = items.filter(item => /^#\d+$/.test(query) ? (item.number === Number(query.slice(1)) || item.pull === Number(query.slice(1))) :
      ("#" + item.number + " " + item.title + " " + item.detail).toLowerCase().includes(query));
    $("references").replaceChildren();
    shown = 0;
    $("reference-status").textContent = !query ? "" : matches.length ? matches.length + " matching" : "No matching items.";
    showMore();
  };
  $("more").onclick = showMore;
  showMore();
  if (canTry) $("try-bot").onclick = () => {
    $("trial-title").textContent = bot.title;
    renderTrial($("trial-body"),report,key);
    $("trial-dialog").showModal();
    $("trial-dialog").scrollTop = 0;
  };
  const configure = panel.querySelector(".configure");
  if (configure) configure.onclick = () => {
    if (rule.existing) return showAdjustment(group);
    openSetup(rule.bot,"actions",items.filter(i => i.workflow || i.ciName),existing,{},true);
  };
  if (move) {
    if (report === example) history.replaceState(null,"","#example/" + key);
    $("scan-status").textContent = rule.title + ". " + result + ".";
    if (matchMedia("(max-width: 48rem)").matches) {
      $("finding-title").focus({preventScroll:true});
      panel.scrollIntoView({block:"start"});
    } else if (panel.getBoundingClientRect().top < 0) panel.scrollIntoView({block:"start"});
  }
}

function showAdjustment(group) {
  const {key,items} = group;
  const {bot,affected} = Triage.ruleFor(group);
  const observed = {};
  let title, body, snippet = "";
  if (key === "protected") {
    title = "Keep priority issues open";
    const labels = items.map(i => i.detail.replace(/ · stale$/,"")).filter(l => /^(?:p[012]|priority[ :/-]+(?:p[012]|high|critical)|critical|urgent)$/i.test(l));
    const exemptions = new Set(["pinned","critical","urgent","P0","P1","P2",...labels]);
    observed.EXEMPT_LABELS = [...exemptions].join(",");
    if (observed.EXEMPT_LABELS.length > 160) delete observed.EXEMPT_LABELS;
    body = `<p>Add the <strong>pinned</strong> label to work you want to keep open. Check who added the stale label before removing it.</p>
      <h2>Tell the bot which issues to skip</h2>
      <p>Add these settings to the job’s <code>env</code> section. Keep any labels you already exclude. The updated bot cancels its own countdowns and leaves other bots’ labels alone.</p>`;
    snippet = `EXEMPT_LABELS: "${observed.EXEMPT_LABELS || "pinned"}"\nEXEMPT_TITLE_PREFIXES: "[P0],[P1],[P2]"\nDRY_RUN: "true"`;
  } else if (key === "reminders" || key === "outdated") {
    const thresholds = [...new Set(items.map(i => i.threshold))];
    if (thresholds.length === 1 && thresholds[0] <= 1000000) observed.THRESHOLD_COMMITS = String(thresholds[0]);
    const resolved = observed.THRESHOLD_COMMITS && report.release?.ahead < thresholds[0];
    title = key === "outdated" ? "Review the old reminder" : "Stop repeat reminders";
    body = `<p>${esc(Triage.reminderStatus(report,group))}</p>
      <h2>${resolved ? "Review before closing" : "Keep one reminder thread"}</h2>
      <p>${resolved ? "The release may already cover these reminders." : "Keep the newest relevant issue."}
      Read the replies and check for unfinished work before closing any threads. The bot leaves duplicates for human review.</p>
      <p>Keep one scheduled job. It checks open <code>release</code> issues for a previous reminder and stops if it can’t check.</p>`;
    snippet = `THRESHOLD_COMMITS: "${observed.THRESHOLD_COMMITS || "20"}"\nDRY_RUN: "true"`;
  } else if (key === "ciEvents") {
    title = "Notify bots when builds finish";
    body = `<p>Replace <code>ci</code> with the exact name of your pull request build. The preview uses it for both the trigger and <code>CI_WORKFLOW_NAME</code>. Keep any triggers for external checks.</p>`;
  } else {
    title = "Separate builds from PR updates";
    body = `<p>Keep builds on <code>pull_request</code> with read access. Give metadata updates a separate workflow that runs reviewed code from the default branch.</p>
      <p>Never run PR code, reuse PR caches or artifacts, or put PR text in shell commands in this workflow.</p>`;
  }
  const jobChoice = affected?.length > 1 ?
    `<div class="form-grid"><label>Bot to update<select id="adjust-job">${affected.map(name=>`<option value="${esc(name)}">${esc(bots.find(b=>b.name === name).title)}</option>`).join("")}</select></label></div>` :
    `<h2>${esc(bots.find(b=>b.name === bot).title)}</h2>`;
  $("modal-title").textContent = title;
  $("setup").innerHTML = `${body}
    ${affected ? jobChoice + '<p id="job-description" role="status"></p>' : ""}
    <pre tabindex="0" role="region" aria-label="${affected ? "Proposed trigger" : "Proposed settings"}"><code id="change">${esc(snippet)}</code></pre>
    <div class="actions">
    <button class="btn primary" id="compare-workflow" type="button">Preview updated workflow ${icon("arrow")}</button>
      ${affected ? "" : `<button class="btn" id="copy-fix" type="button">${icon("copy")} Copy settings</button><span role="status"></span>`}
    </div>
    <p id="existing-jobs"></p>`;
  const picker = $("adjust-job");
  function updateJob() {
    const name = picker?.value || bot;
    const files = affected ? items.filter(i => !i.bots || i.bots.includes(name)).map(i => i.title) :
      Triage.installed(report,key).map(i => i.file);
    $("existing-jobs").innerHTML = files.length ?
      `Check for overlapping jobs in ${files.slice(0,3).map(file => flowLink({file})).join(", ")} before enabling writes.` :
      `<a href="https://github.com/${report.repo}/actions" target="_blank" rel="noreferrer">Review existing workflows ${icon("out")}</a> before enabling writes.`;
    if (!affected) return;
    const selected = bots.find(b => b.name === name);
    $("job-description").textContent = selected.desc;
    $("change").textContent = "on:\n" + Setup.trigger(selected, key === "ciEvents" ? "workflow_run" : "pull_request");
  }
  updateJob();
  if (picker) picker.oninput = updateJob;
  if ($("copy-fix")) $("copy-fix").onclick = e => copy($("change"),e.currentTarget.nextElementSibling);
  $("compare-workflow").onclick = () => {
    openSetup(picker?.value || bot,"actions",[],true,observed,true);
    $("mode").focus({preventScroll:true});
  };
  $("modal").showModal();
  $("modal").scrollTop = 0;
}

const privacyHint = $("privacy").innerHTML;
const scanLabel = $("scan-btn").innerHTML;
let controller;
function recover(message, offerLocal = true) {
  scanError.textContent = message;
  $("report").hidden = true;
  $("previous-report").hidden = $("start-over").hidden;
  $("recovery").hidden = !offerLocal && $("previous-report").hidden;
  $("local-retry").hidden = !offerLocal;
  $("previous-report").textContent = report === example ? "Show example again" : "Show previous report";
}
$("previous-report").onclick = () => {
  $("recovery").hidden = true;
  $("report").hidden = false;
  scanError.textContent = "";
  repoField.removeAttribute("aria-invalid");
  $("report-title").focus();
};
$("local-retry").onclick = () => $("local").click();
$("scan").onsubmit = async event => {
  event.preventDefault();
  if (controller) { controller.abort(); return; }
  scanError.textContent = "";
  $("scan-status").textContent = "";
  let repo;
  try { repo = Triage.repository(repoField.value); } catch (err) {
    repoField.setAttribute("aria-invalid","true");
    recover("Enter a GitHub link like https://github.com/cli/cli or a name like cli/cli.",false);
    repoField.focus();
    return;
  }
  repoField.removeAttribute("aria-invalid");
  const workflows = $("workflows").checked;
  repoField.value = repo;
  controller = new AbortController();
  const signal = controller.signal;
  // A slow optional endpoint should not discard completed checks. Only an
  // explicit cancel invalidates the entire report.
  const network = new AbortController();
  signal.addEventListener("abort",() => network.abort(),{once:true});
  const timer = setTimeout(() => network.abort(), workflows ? 60000 : 35000);
  $("scan-btn").textContent = "Cancel";
  $("scan").classList.add("running");
  $("start-over").disabled = true;
  $("examples").hidden = $("example-intro").hidden = true;
  repoField.readOnly = $("local").disabled = $("import").disabled = $("workflows").disabled = true;
  $("report").hidden = $("recovery").hidden = true;
  $("report").setAttribute("aria-busy","true");
  const onProgress = status => {
    $("scan-status").textContent = $("privacy").textContent = status;
  };
  onProgress("Connecting to GitHub…");
  try {
    const read = async path => {
      try { return await Triage.publicRead(path,network.signal); }
      catch (error) {
        if (network.signal.aborted && !signal.aborted) {
          throw Object.assign(new Error("The scan timed out. Retry or run locally."),{limited:true});
        }
        throw error;
      }
    };
    const result = await Triage.scan(repo,read,Date.now(),{workflows,signal,onProgress});
    signal.throwIfAborted();
    renderReport(result,"Live check",!$("start-over").hidden && (report !== example || workflows));
    $("scan-status").textContent = `Checked ${result.repo}. ${result.findings.length} findings.${result.warnings.length ? " Coverage is limited." : ""}`;
    if (!$("check").hidden && !document.querySelector("dialog[open]")) {
      window.scrollTo(0,0);
      $("report-title").focus({preventScroll:true});
    }
  } catch (err) {
    if (signal.aborted) {
      $("scan-status").textContent = "Scan canceled.";
      $("report").hidden = $("start-over").hidden;
      ($("report").hidden ? repoField : $("report-title")).focus();
    } else {
      recover(err instanceof TypeError ? "Can’t reach GitHub. Check your connection or import a local report." : err.message);
      $("scan-status").textContent = "";
    }
  } finally {
    clearTimeout(timer);
    controller = null;
    $("scan").classList.remove("running");
    $("start-over").disabled = false;
    $("examples").hidden = $("example-intro").hidden = !$("start-over").hidden;
    repoField.readOnly = $("local").disabled = $("import").disabled = $("workflows").disabled = false;
    $("scan-btn").innerHTML = scanLabel;
    $("privacy").innerHTML = privacyHint;
    $("report").removeAttribute("aria-busy");
  }
};
repoField.oninput = () => {
  repoField.removeAttribute("aria-invalid");
  scanError.textContent = "";
  $("local-retry").hidden = true;
  $("recovery").hidden = $("start-over").hidden;
};
$("about-link").onclick = () => $("explain").click();
$("explain").onclick = () => {
  if (!$("rules").children.length) {
    $("rules").innerHTML = Object.values(Triage.rules).map(rule =>
      `<details><summary>${esc(rule.title)}</summary><p>${esc(rule.reason)}</p></details>`).join("");
  }
  $("about").showModal();
};
$("local").onclick = () => {
  let repo;
  try { repo = Triage.repository(repoField.value); } catch {}
  $("local-repo").value = repo || "";
  $("local-workflows").checked = $("workflows").checked;
  const stamp = new Date().toISOString().slice(0,19).replace(/\D/g,"");
  function command() {
    let target;
    try { target = Triage.repository($("local-repo").value); } catch {}
    $("local-error").textContent = "";
    $("local-repo").removeAttribute("aria-invalid");
    $("copy-command").disabled = !target;
    const flags = ($("full-check").checked ? " --full" : "") + ($("local-workflows").checked ? " --workflows" : "");
    $("command").textContent = `node check-repo.mjs ${target || "owner/repo"} --gh${flags} --save report-${stamp}.json`;
    $("local-dialog").querySelector("[role=status]").textContent = "";
  }
  $("local-repo").oninput = command;
  $("local-repo").onblur = () => {
    if ($("copy-command").disabled && $("local-repo").value) {
      $("local-repo").setAttribute("aria-invalid","true");
      $("local-error").textContent = "Enter the owner and repository, like cli/cli.";
    }
  };
  $("full-check").onchange = $("local-workflows").onchange = command;
  command();
  $("local-dialog").showModal();
  $("local-dialog").scrollTop = 0;
};
$("local-dialog").onclose = () => {
  $("local-repo").value = $("command").textContent = "";
};
$("download-checker").onclick = async event => {
  const button = event.currentTarget;
  if (button.ariaDisabled === "true") return;
  const status = $("local-dialog").querySelector("[role=status]");
  button.ariaDisabled = "true";
  try {
    const source = await loadSources();
    if (!source["check-repo.mjs"]) throw new Error("Missing checker");
    download("check-repo.mjs",source["check-repo.mjs"],"text/javascript");
    status.textContent = "Checker ready. Run the command in the download folder.";
  } catch {
    status.textContent = "Download unavailable. Reload the page or run tools/check-repo.mjs from the source repository.";
  } finally { button.ariaDisabled = "false"; }
};
$("copy-command").onclick = event => copy($("command"),event.currentTarget.nextElementSibling);
$("local-import").onclick = () => {
  $("local-dialog").close();
  $("import").click();
};
$("import").onclick = () => $("upload").click();
$("upload").onchange = async event => {
  const file = event.target.files[0];
  if (!file || controller) return;
  event.target.value = "";
  $("scan-btn").disabled = $("import").disabled = true;
  try {
    if (file.size > 32 * 1024 * 1024) throw new Error("Report too large");
    const data = Triage.validate(JSON.parse(await file.text()));
    renderReport(data,"Imported",report !== example);
    scanError.textContent = "";
    repoField.removeAttribute("aria-invalid");
    repoField.value = data.private ? "" : data.repo;
    $("workflows").checked = data.coverage?.workflowFiles != null;
    window.scrollTo(0,0);
    $("report-title").focus({preventScroll:true});
  } catch {
    recover("Open a JSON file saved by Repo Triage, up to 32 MB.",false);
  } finally {
    $("scan-btn").disabled = $("import").disabled = false;
  }
};

reportView(false);

const bots = BOTS.slice().sort((a, b) => a.title.localeCompare(b.title));
$("trial-dialog").onclose = () => {
  $("trial-body").replaceChildren();
  $("trial-review").onclick = null;
};
// Six public examples spanning several delays from the 27 Dec 2026 CLI check.
const sampleItems = [
  [8867, "Allow searching discussions",12751],
  [11157, "Ability to view specific job's step logs",5586],
  [8887, "Add a `--dry-run` flag to `gh release create`",4100],
  [9276, "Support parsing release notes from changelog files",2755],
  [13923, "`gh repo sync` does not update submodules in local repo",1819],
  [3484, "Log Streaming For `gh run watch`",1092],
].map(([number,title,hours])=>({kind:"issues",number,title,hours}));
renderTrial($("sample"),{repo:"cli/cli",checked:"2026-12-27T22:52:31.145Z",findings:[{key:"idle",items:sampleItems}]},"idle",true);
const filters = [$("search"), $("category"), $("trigger"), $("permfilter")];
const access = bot => Object.entries(bot.actions_perms).map(([k,v]) => k + ": " + v);
for (const category of new Set(bots.map(b => b.category))) $("category").add(new Option(category, category));
for (const perm of [...new Set(bots.flatMap(access))].sort()) $("permfilter").add(new Option(perm, perm));
const rows = bots.map(bot => {
  const row = document.createElement("li");
  const symbol = { "Issues":"issue", "Pull requests":"pr", "Releases & CI":"run",
    "Repository hygiene":"repo", "Community & planning":"bot" }[bot.category];
  row.innerHTML = `<span class="bot-icon">${icon(symbol)}</span>
    <div><h2><a href="bots/${bot.name}.html">${esc(bot.title)}</a></h2>
    <p>${esc(bot.desc)}</p></div>
    <span class="trigger">${icon(bot.schedule ? "clock" : "branch")}${esc(bot.events)}</span>
    <button class="btn" data-bot="${bot.name}" aria-label="Set up ${esc(bot.title)}" aria-haspopup="dialog">Set up ${icon("arrow")}</button>`;
  row.querySelector("button").onclick = () => openSetup(bot.name);
  $("bots").append(row);
  const words = [bot.name, bot.title, bot.desc, bot.category, bot.events, ...bot.notes, ...bot.gh_events].join(" ").toLowerCase().replace(/[-_]/g, " ");
  return { row, bot, words };
});

function filterBots() {
  const [query, category, trigger, perm] = filters.map(field => field.value);
  const terms = query.trim().toLowerCase().split(/[\s_-]+/);
  let count = 0;
  for (const { row, bot, words } of rows) {
    row.hidden = !terms.every(term => words.includes(term)) || !!(
      (category && bot.category !== category) || (trigger && bot.type !== trigger) || (perm && !access(bot).includes(perm)));
    if (!row.hidden) count++;
  }
  $("result-count").textContent = count === bots.length ? `${count} bots` : `${count} of ${bots.length} bots`;
  $("no-matches").hidden = count !== 0;
}
for (const input of filters) input.addEventListener("input", filterBots);
$("reset").onclick = () => {
  for (const input of filters) input.value = "";
  filterBots();
  $("search").focus();
};
filterBots();

// Keep existing catalog, setup and self-hosting URLs working.
function route(event) {
  const [path, query] = location.hash.split("?");
  if (path === "#main") return;
  const params = new URLSearchParams(query);
  const generator = path === "#generator";
  const setup = path.startsWith("#setup/");
  const library = setup || generator || path === "#gallery" || path.startsWith("#cat-");
  for (const dialog of document.querySelectorAll("dialog[open]")) dialog.close();
  $("gallery").hidden = !library;
  $("check").hidden = library;
  $(library ? "report-link" : "bots-link").removeAttribute("aria-current");
  $(library ? "bots-link" : "report-link").setAttribute("aria-current", "page");
  document.title = library ? "Bot library · Repo Triage" : "Repo Triage · Check a GitHub repository";
  const exampleKey = path.startsWith("#example/") ? path.slice(9) : "";
  const selected = example.findings.findIndex(g=>g.key===exampleKey);
  if (path === "#example-intro" && !controller) {
    if (!$("start-over").hidden) startOver();
    $("example-intro").scrollIntoView();
    $("sample").querySelector("input:checked").focus({preventScroll:true});
  } else if (selected >= 0 && !controller) {
    repoField.value = example.repo;
    $("workflows").checked = true;
    repoField.removeAttribute("aria-invalid");
    scanError.textContent = "";
    renderReport(example, "Example report", false, selected);
    window.scrollTo(0,0);
    $("report-title").focus({preventScroll:true});
    if (matchMedia("(max-width: 48rem)").matches) showFinding(selected,true);
  } else if (path === "#start" || (!path && report === example)) {
    if (event) startOver();
    if (path === "#start") history.replaceState(null,"","#check");
  } else if (event) {
    window.scrollTo(0, 0);
    $(library ? "library-title" : $("report").hidden ? "check-title" : "report-title").focus({preventScroll:true});
  }
  if (path.startsWith("#cat-")) {
    $("category").value = bots.find(b => "#cat-" + b.category.toLowerCase().replace(/[^a-z]/g, "") === path)?.category || "";
    filterBots();
  }
  if (setup || generator) {
    const name = generator ? params.get("bot") || BOTS[0].name : path.slice(7);
    const target = rows.find(entry => entry.bot.name === name);
    if (!target) return;
    (target.row.hidden ? $("search") : target.row.querySelector("button")).focus({preventScroll:true});
    openSetup(name, params.get("mode") || "actions");
  }
}

$("modal").addEventListener("close", () => {
  if ($("modal").open || !/^#(setup\/|generator)/.test(location.hash)) return;
  history.replaceState(null, "", "#gallery");
  document.activeElement.scrollIntoView({block:"nearest"});
});
window.addEventListener("hashchange", route);
route();


let sources;
function loadSources() {
  if (typeof TRIAGE_SOURCE !== "undefined") return Promise.resolve(TRIAGE_SOURCE);
  if (!sources) sources = new Promise((resolve,reject) => {
    const script = document.createElement("script");
    script.src = "source.js";
    script.onload = () => resolve(TRIAGE_SOURCE);
    script.onerror = () => {sources = null; reject(new Error("Source bundle unavailable."));};
    document.head.append(script);
  });
  return sources;
}

function openSetup(name, initialMode = "actions", workflows = [], updating = false, observed = {}, fromReport = false) {
  const bot = bots.find(entry => entry.name === name);
  const config = Object.fromEntries(Object.entries(Setup.fields[name] || {}).map(([id,[label,value,range]]) => [id,[label, observed[id] ?? value, range]]));
  const modes = {actions:"GitHub Actions", docker:"Docker Compose", binary:"Local Go build"};
  if (initialMode === "agent") modes.agent = "Coding agent prompt";
  const select = (id, label, options) => `<label>${esc(label)}
    <select name="${id}" id="${id}">${(Array.isArray(options) ? options : Object.entries(options)).map(([key, value]) =>
      `<option value="${esc(key)}">${esc(value)}</option>`).join("")}</select></label>`;
  const field = (id, [label, value, range]) => id === "EXEMPT_PRS" ? select(id,label,[["true","Issues only"],["false","Issues and pull requests"]]) : Array.isArray(range) ?
    select(id, label, range.map(v => [v, v])) :
    `<label>${esc(label)}<input name="${id}" id="${id}" ${id === "EXEMPT_TITLE_PREFIXES" ? "" : "required"} maxlength="160" spellcheck="false"
      ${range ? `type="number" min="${id === "CLOSE_AFTER_DAYS" ? 0 : 1}" max="${range}" inputmode="numeric"` : 'type="text" autocapitalize="none"'}
      value="${esc(value)}" aria-describedby="form-error"></label>`;
  const options = workflows.filter(item=>item.workflow).map(item => [item.workflow, item.title + " · " + item.workflow]);
  const choices = [...new Set(workflows.map(item=>item.ciName).filter(value => value && value.toLowerCase() !== name && !Setup.validate("CI_WORKFLOW_NAME",value)))];
  if (choices.length && config.CI_WORKFLOW_NAME) config.CI_WORKFLOW_NAME[1] = choices[0];
  // Fields below can override the defaults quoted in the library.
  const description = {
    "release-reminder": "Keep one reminder open while the default branch is ahead of the latest release by your chosen threshold.",
    "auto-merger": "Merge a labeled PR at the verified commit after its checks pass.",
    "review-reminder": "Mention an individual reviewer once per overdue review request.",
    "issue-triage-reminder": "Add needs-triage to issues that still have no label, assignee or milestone after the delay.",
    "discussion-triage-bot": "List discussions that still have no reply or accepted answer after the delay.",
    "flaky-test-tracker": "Open an issue after a check repeatedly fails and then passes on the same commit.",
  }[name] || bot.desc;
  const warn = {
    "auto-merger": "Without required reviews, a labeled PR can merge without approval.",
    "branch-sweeper": "Check the protected branch list before enabling deletions.",
    "flaky-test-tracker": "Keep the flaky-state.json cache between runs.",
    "project-board-sync": "Use a token with Projects read access for a dry run. Enable Projects write access only for updates. In Actions, store it as GH_PAT.",
  }[name];

  $("modal-title").textContent = bot.title;
  $("setup").innerHTML = `
    <p>${esc(description)} <a href="bots/${name}.html">Bot details</a></p>
    ${warn ? `<p class="notice">${esc(warn)}</p>` : ""}
    <form id="settings" aria-label="Bot settings">
      <div class="form-grid">
        ${select("mode", "Setup method", modes)}
        ${bot.schedule ? select("schedule", "Schedule (UTC)", Setup.schedules) : ""}
        ${field("target", ["Repository", report === example || report.private ? "" : report.repo])}
        ${Object.entries(config).map(([id, spec]) => id === "CI_WORKFLOW" && options.length ? select(id, "Workflow", options) : id === "CI_WORKFLOW_NAME" && choices.length > 1 ? select(id, spec[0], choices.map(value=>[value,value])) : field(id, spec)).join("")}
      </div>
      <label class="dry"><input type="checkbox" id="dry" name="dry" checked>Dry run · show what would change without writing to GitHub</label>
      <p id="impact" role="status" hidden></p>
      <p id="permission-summary"></p>
      <p class="error" id="form-error" role="alert"></p>
    </form>
    <div id="result">
      <p id="setup-note"></p>
      <p id="workflow-file"></p>
      <div class="actions">
        <button class="btn primary" type="button" id="download-kit">${icon("download")} Download setup ZIP</button>
        <button class="btn" id="copy-output" type="button"></button>
        <button class="btn" id="download-output" type="button">Save file</button>
        <span role="status" id="copy-status"></span>
      </div>
      <details class="preview" ${updating ? "open" : ""}><summary>Preview file</summary>
        <pre tabindex="0" role="region" aria-label="Generated setup"><code id="output"></code></pre>
      </details>
    </div>
    <div class="links"><a href="${projectURL}/tree/main/bots/${name}">Source ${icon("out")}</a>
      <a href="${projectURL}/blob/main/docs/deploying-bots.md">Deployment guide ${icon("out")}</a></div>`;
  const mode = $("mode");
  mode.value = Object.hasOwn(modes, initialMode) ? initialMode : "actions";
  $("target").placeholder = "owner/repo";
  if (bot.schedule) $("schedule").value = bot.schedule;

  function generate(showError) {
    const onGitHub = mode.value === "actions" || mode.value === "agent";
    for (const [node, show] of [[$("schedule"), onGitHub], [$("target"), !onGitHub]]) {
      if (node) node.disabled = node.parentElement.hidden = !show;
    }
    for (const input of $("settings").elements) input.removeAttribute("aria-invalid");
    const values = {};
    let error, invalid, repo;
    if (!onGitHub) {
      try { repo = Triage.repository($("target").value); }
      catch (err) { invalid = $("target"); error = err.message; }
    }
    for (const [key, spec] of Object.entries(config)) {
      values[key] = $(key).value.trim();
      if (!error) {
        error = Setup.validate(key, values[key], spec[2]);
        if (key === "CI_WORKFLOW_NAME" && values[key].toLowerCase() === name) error = "Choose the workflow that builds the PR, separate from this bot.";
        if (error) invalid = $(key);
      }
    }
    $("copy-status").textContent = "";
    $("form-error").textContent = "";
    $("result").hidden = Boolean(error);
    $("permission-summary").hidden = Boolean(error);
    $("impact").hidden = true;
    if (error) {
      $("output").textContent = "";
      $("permission-summary").textContent = "";
      if (showError) {
        invalid.setAttribute("aria-invalid", "true");
        $("form-error").textContent = error;
      } else if (invalid === $("target") && !invalid.value) {
        $("form-error").textContent = "Enter a repository to see the setup.";
      }
      return;
    }
    if ($("dry").checked) values.DRY_RUN = "true";
    const selected = mode.value;
    const context = onGitHub ? fromReport : report !== example && repo.toLowerCase() === report.repo.toLowerCase();
    const impact = Triage.impact(context ? report : null,name,values);
    $("impact").hidden = !impact;
    $("impact").textContent = impact;
    const dry = $("dry").checked;
    const writes = Object.keys(bot.actions_perms).filter(k => bot.actions_perms[k] === "write");
    if (name === "project-board-sync") writes.push("projects");
    $("permission-summary").textContent = dry ? "Review the log before enabling changes." :
      (onGitHub && name !== "project-board-sync" ? "Will request write access to " : "Your token needs write access to ") + writes.join(", ") + ".";
    $("permission-summary").className = dry ? "hint" : "notice";
    $("output").textContent = Setup.generate(bot,selected,{config:values,repo,schedule:$("schedule")?.value});
    const file = {actions:name+".yml",agent:name+".txt",docker:"compose.yml",binary:name+".sh"}[selected];
    const help = {
      actions: updating ? "The ZIP contains a preview that won’t run on its own. Copy the changes into your existing workflow and update the bot source." :
        "Unzip at your repository root. Commit the workflow and .github/repo-triage source on your default branch." +
        (bot.schedule ? " Choose Run workflow in Actions to test it." : " Check the next matching event in Actions."),
      agent: "Open the ZIP in your repository. The prompt references the included source.",
      docker: "Unzip into a new folder. Set the referenced secrets and run docker compose up --build there. Ports bind to localhost.",
      binary: "Unzip into a new folder. Install Go 1.25 or later and provide the secret files below. Run sh " + file + ". " +
        (bot.type === "webhook" ? "Forward HTTPS to /webhook and configure the same webhook secret on GitHub." : ""),
    };
    $("setup-note").textContent = help[selected];
    $("workflow-file").textContent = selected === "actions" ? (updating ? ".github/repo-triage/examples/" : ".github/workflows/") + file : file;
    $("download-kit").lastChild.textContent = updating && selected === "actions" ? " Download update ZIP" : " Download setup ZIP";
    $("copy-output").innerHTML = icon("copy") + " " + {actions:"Copy workflow",agent:"Copy prompt",docker:"Copy Compose",binary:"Copy script"}[selected];
    $("download-output").textContent = {actions:"Save YAML",agent:"Save prompt",docker:"Save YAML",binary:"Save script"}[selected];
    $("download-output").onclick = () => download(file,$("output").textContent,"text/plain");
    $("download-kit").onclick = async event => {
      const button = event.currentTarget;
      if (button.ariaDisabled === "true") return;
      const output = $("output").textContent;
      const status = $("copy-status");
      button.ariaDisabled = "true";
      try {
        const source = await loadSources();
        if (!button.isConnected || output !== $("output").textContent) return;
        download(name + (updating && selected === "actions" ? "-update" : "-" + selected) + ".zip", Kit.build(source,name,selected,output,updating),"application/zip");
        status.textContent = "ZIP prepared with your settings and bot source.";
      } catch {
        status.textContent = "Could not load the bot source. Reload the page and try again.";
      } finally {
        button.ariaDisabled = "false";
      }
    };
  }
  $("settings").onsubmit = event => { event.preventDefault(); generate(true); };
  $("settings").oninput = () => generate(false);
  $("settings").addEventListener("focusout", e => generate(e.target.tagName === "INPUT"));
  $("copy-output").onclick = () => copy($("output"), $("copy-status"));
  generate(false);
  if (!$("modal").open) $("modal").showModal();
  $("modal").scrollTop = 0;
}
