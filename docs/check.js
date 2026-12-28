// Copyright (c) 2026 Sanket Patel. MIT license.

// Browser and command-line checks share the same rules. Only the injected
// GitHub reader touches the network. Reports contain no bodies or file contents.
const Triage = (() => {
  const day = 86400000;
  const rules = {
    failed: {
      title: "Failed default branch checks", bot: "default-branch-ci-watchdog", priority: "Act first",
      reason: "The most recent completed build failed on the default branch. Open the logs to find the step that failed.",
      fix: "The bot opens one issue per failing workflow and closes it when a retry or a newer build passes.",
    },
    protected: {
      title: "Priority work marked stale", bot: "stale-bot", priority: "Act first", existing: true,
      reason: "These items are marked both high priority and stale. A cleanup bot could close them automatically.",
      fix: "Add the pinned label to keep this work open. Update the cleanup bot to skip these priorities and cancel any closures it scheduled.",
    },
    blocked: {
      title:"Builds that need a maintainer", manual:true, priority:"Act first",
      reason:"GitHub needs a maintainer to review a request before these builds can proceed.",
      fix:"Open the run to see what GitHub needs. For a pull request from a fork, review the code before allowing it to run.",
    },
    pullFailed: {
      title:"Failing checks on open PRs", bot:"ci-failure-commenter", priority:"Act first",
      reason:"These builds failed on the latest commit of an open pull request. Open the logs to see why.",
      fix:"The bot comments on the pull request with a link to the failed build. It updates that comment when the build passes.",
    },
    reminders: {
      title: "Duplicate release reminders", bot: "release-reminder", priority: "Review", existing: true,
      reason: "The release bot has several open reminders for the same repository.",
      fix: "Check the replies before closing duplicate issues. Keep one schedule and let the bot update the same reminder each time.",
    },
    outdated: {
      title: "Release reminder may be out of date", bot: "release-reminder", priority: "Review", existing: true,
      reason: "There are fewer unreleased commits than the reminder says are needed for a release.",
      fix: "Check the release comparison. The updated bot closes its tracked reminder when the count falls below the configured threshold.",
    },
    ciEvents: {
      title: "Bots missing build results", bot: "ci-failure-commenter", priority: "Review", existing: true,
      reason: "This workflow listens for external checks, so the bots miss results from GitHub Actions builds.",
      fix: "Keep the external checks. Add a workflow_run trigger for the pull request build so the bots can respond when it finishes, including after a retry.",
    },
    forkWrites: {
      title: "Limited access on forks", bot: "pr-size-labeler", priority: "Review", existing: true,
      reason: "GitHub usually gives pull requests from forks read-only access. That can prevent a bot from adding labels, comments or check results.",
      fix: "Keep tests on pull_request. Run bot updates separately with pull_request_target and trusted code from the default branch. Never run a contributor’s code in that job.",
    },
    breaking: {
      title: "Breaking changes without a label", bot: "breaking-change-guard", priority: "Review",
      reason: "The title or description flags a breaking change, but the pull request is missing the breaking-change label.",
      fix: "Review the migration notes before labeling the PR. The guard reports a failing commit status until a maintainer adds the label.",
    },
    reviews: {
      title: "Overdue reviews", bot: "review-reminder", priority: "Review",
      reason: "These pull requests have waited at least 24 hours for a review. We found no reminder since the latest request.",
      fix: "The bot sends one reminder to each overdue reviewer. If someone requests another review, the wait starts again.",
    },
    triage: {
      title: "Issues waiting for triage", bot: "issue-triage-reminder", priority: "Review",
      reason: "These issues have been open for at least 24 hours without a label, assignee or milestone.",
      fix: "Assign an owner or add a label. The bot marks unattended issues with needs-triage and removes the label when someone picks them up.",
    },
    release: {
      title: "Changes waiting for release", bot: "release-reminder", priority: "Review",
      reason: "The default branch is at least 20 commits ahead of the latest release. Check the comparison to see what would ship.",
      fix: "Choose a threshold that fits your release cycle. The reminder bot maintains one issue until the unreleased count drops below that threshold.",
    },
    idle: {
      title: "Issues quiet for over 30 days", bot: "stale-bot", priority: "Review",
      reason: "These issues have no recent updates, assignee, milestone, priority marker, pinned label or stale label.",
      fix: "The bot can ask for an update after 30 days. By default it leaves issues open. Preview the list before turning it on.",
    },
    aging: {
      title: "Older PRs without an age label", bot: "pr-aging-bot", priority: "Optional",
      reason: "These pull requests have been open for at least a week. Their labels don’t show how long they’ve been waiting.",
      fix: "Check whether the author needs a decision. The age bot updates one label at 7, 14 and 30 days so reviewers can filter the backlog.",
    },
    titles: {
      title: "PR titles outside the convention", bot: "conventional-pr-check", priority: "Optional",
      reason: "These titles do not match the default Conventional Commits pattern. Skip this check if your team uses another convention.",
      fix: "For squash merges, use a title such as “fix(api): handle empty results”. The check reports a commit status on new or edited PRs.",
    },
  };

  const id = value => Number.isSafeInteger(value) && value > 0;
  const count = value => value === 0 || id(value);
  const short = value => typeof value === "string" && value.length <= 1024;
  const validRef = value => short(value) && value.length > 0 && !/[\s~^:?*\\[\u0000-\u001f]|\.\.|\/$|^\/|\/\//u.test(value);
  const workflowFile = value => short(value) && /^[\w. -]+\.ya?ml$/i.test(value);
  const targets = {
    ciEvents:["ci-failure-commenter","flaky-test-tracker","auto-merger"],
    forkWrites:["pr-size-labeler","pr-template-checker","conventional-pr-check","reviewer-assigner","pr-path-labeler",
      "breaking-change-guard","changelog-checker","license-header-checker","first-touch-welcomer","contributor-milestones"],
  };
  const workflowBots = new Set([...Object.values(rules).map(r => r.bot).filter(Boolean),...Object.values(targets).flat()]);
  const failure = new Set(["failure","timed_out","action_required","startup_failure"]);
  const ordered = groups => Object.keys(rules).filter(key => groups[key]?.length).map(key => ({ key, items: groups[key] }));
  const plural = (n, noun) => n + " " + noun + (n === 1 ? "" : "s");
  const ageLabel = days => "aging/" + (days >= 30 ? "ancient" : days >= 14 ? "stale" : "week");
  const clean = text => text.replace(/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/g, " ").slice(0, 1024);

  function repository(input) {
    // A copied GitHub link may point to a specific item. Keep only the repo,
    // never the path, query parameters or fragment. Bare names stay strict.
    const raw = String(input).trim();
    const link = /^https:\/\/github\.com\/([^/?#]+\/[^/?#]+)(?:\/(?:issues|pull|pulls|actions|tree|blob|commit|releases|discussions)(?:\/[^\s?#]*)?)?\/?(?:[?#]\S*)?$/i.exec(raw);
    const name = (link?.[1] || raw).replace(/\/$/, "").replace(/\.git$/i, "");
    const match = /^([a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?)\/([a-z0-9_.-]{1,100})$/i.exec(name);
    if (!match || /^\.{1,2}$/.test(match[2])) throw new Error("Enter owner/repo or a full https://github.com/owner/repo URL.");
    return name;
  }

  function declaration(title, body) {
    if (/^[\w-]+(?:\([^)]+\))?!:/.test(title)) return "Breaking change in title";
    let fence = "";
    for (const text of body.replace(/<!--[\s\S]*?-->/g, "").split("\n")) {
      const line = text.trim();
      if (/^(?:\x60{3}|~~~)/.test(line)) {
        const mark = line.slice(0,3);
        fence = fence === mark ? "" : fence || mark;
        continue;
      }
      const footer = /^breaking[ -]change:\s*(.+)$/i.exec(line)?.[1].trim();
      if (!fence && footer && !/^(?:none|no|n\/?a|false|no breaking changes?)[.!]?$/i.test(footer)) return "Breaking change in PR footer";
    }
    return "";
  }

  // Retain just enough to deduplicate pages and compute the findings. Discard
  // long descriptions and private issue text as soon as each page is read.
  function summarize(t) {
    if (!id(t?.number) || t.state !== "open" || typeof t.title !== "string" ||
        !Array.isArray(t.labels) || !t.labels.every(l => typeof l?.name === "string") ||
        !Array.isArray(t.assignees) || !Number.isFinite(Date.parse(t.created_at)) || !Number.isFinite(Date.parse(t.updated_at))) return null;
    const body = typeof t.body === "string" ? t.body : "";
    const marker = body.split(/\r?\n/,1)[0];
    const reminder = !t.pull_request && marker === "<!-- release-reminder -->";
    const threshold = reminder && Number(/(?:Configured threshold: |count falls below )(\d+) commits/i.exec(body)?.[1]);
    return {
      number:t.number, title:clean(t.title), kind:t.pull_request ? "pull" : "issues", draft:t.draft === true,
      labels:t.labels.map(l => l.name), assigned:!!(t.assignees.length || t.milestone), bot:t.user?.type === "Bot",
      created:Date.parse(t.created_at), updated:Date.parse(t.updated_at),
      alert:Number(/^<!-- default-branch-ci-watchdog:(\d+)(?::\d+:\d+)? -->$/.exec(marker)?.[1]),
      reminder, threshold:id(threshold) ? threshold : undefined,
      breaking:t.pull_request && declaration(t.title,body),
    };
  }

  function analyze(threads, runs, now, release) {
    const groups = {};
    const add = (key, item) => (groups[key] ??= []).push(item);
    const tracked = new Set();
    let reminder = false;
    for (const t of threads) {
      const { kind, number, title } = t;
      const labels = t.labels.map(l => l.toLowerCase());
      const age = Math.floor((now - t.created) / day);
      const idle = (now - t.updated) / day;
      const item = detail => ({ kind, number, title, detail });
      if (t.reminder) {
        reminder = true;
        const entry = item(t.threshold ? "Recorded threshold · " + plural(t.threshold, "commit") : "Open release reminder");
        if (t.threshold) entry.threshold = t.threshold;
        add("reminders", entry);
        continue;
      }
      if (kind === "issues" && t.alert && labels.includes("bot:default-branch-ci")) tracked.add(t.alert);
      if (t.draft || t.bot) continue;
      const prefix = /^\[P[012]\]/i.exec(title.trim())?.[0];
      const label = t.labels.find(l => /^(?:p[012]|priority[ :/-]+(?:p[012]|high|critical)|critical|urgent)$/i.test(l));
      if ((prefix || label) && labels.includes("stale") && !labels.includes("pinned")) {
        const marker = prefix || label;
        const severity = /p0|critical|urgent/i.test(marker) ? 0 : /p1|high/i.test(marker) ? 1 : 2;
        add("protected", {...item(marker + " · stale"), severity});
      }
      if (kind === "pull") {
        if (t.breaking && !labels.includes("breaking-change")) add("breaking", item(t.breaking));
        const tier = ageLabel(age);
        if (age >= 7 && !labels.includes(tier)) add("aging", {...item(age + " days open · " + tier), hours:Math.floor((now-t.created)/3600000)});
        if (!/^(feat|fix|chore|docs|refactor|test|perf|ci|build|style|revert)(\(.+\))?!?: .+/.test(title)) {
          add("titles", item("Nonstandard prefix or description"));
        }
      } else if (!t.assigned) {
        if (idle > 30 && !prefix && !label && !labels.includes("pinned") && !labels.includes("stale")) {
          add("idle", {...item(Math.floor(idle) + " days since the last update"), hours:Math.floor(idle*24)});
        } else if (age >= 1 && !labels.length) {
          add("triage", {...item(plural(age,"day") + " without triage"), hours:Math.floor((now-t.created)/3600000)});
        }
      }
    }
    if (!reminder && release?.ahead >= 20) {
      add("release", {kind:"compare", number:release.ahead, title:clean("Changes since " + release.tag), detail:release.ahead + " commits ahead"});
    }
    if (groups.reminders?.length === 1) {
      const [entry] = groups.reminders;
      if (release && entry.threshold > release.ahead) add("outdated", entry);
      delete groups.reminders;
    }
    groups.reminders?.sort((a,b) => b.number - a.number);
    groups.protected?.sort((a,b) => a.severity - b.severity || a.number - b.number);
    for (const key of ["aging","triage","idle"]) groups[key]?.sort((a,b) => parseInt(b.detail,10) - parseInt(a.detail,10));

    // GitHub lists newest runs first. A canceled run has no verdict. Never
    // surface an older failure after a pass or while the workflow is running.
    for (const run of runs) {
      if (tracked.has(run.workflow_id) || run.event !== "push") continue;
      if (run.status === "completed") {
        if (failure.has(run.conclusion)) {
          add(run.conclusion === "action_required" ? "blocked" : "failed", {kind:"actions/runs", number:run.id, workflow:run.workflow_id, title:clean(run.name || run.path || ("Workflow " + run.workflow_id)),
            detail:"Run #" + (run.run_number || run.id) + " · " + run.conclusion.replaceAll("_", " ")});
        } else if (run.conclusion !== "success") continue;
      }
      tracked.add(run.workflow_id);
    }
    return groups;
  }

  function inspect(threads, runs, now, release) {
    return ordered(analyze(threads.map(summarize).filter(Boolean), runs, now, release));
  }

  const ref = text => encodeURIComponent(text).replaceAll("(", "%28").replaceAll(")", "%29");
  const comparison = (tag, branch) => "/compare/" + ref(tag) + "..." + ref(branch);

  async function compareRelease(base, branch, read) {
    let release;
    try {
      release = await read(base + "/releases/latest");
    } catch (err) {
      if (err.status === 404) return null;
      throw err;
    }
    if (!validRef(release?.tag_name)) throw new Error("Missing release tag.");
    const tag = release.tag_name;
    const result = await read(base + comparison(tag, branch) + "?per_page=1");
    if (!count(result?.ahead_by)) throw new Error("Missing commit count.");
    return {tag, ahead:result.ahead_by};
  }

  function workflowInfo(entry) {
    if (typeof entry?.path !== "string") return null;
    const file = entry.path.replace(/^\.github\/workflows\//,"");
    if (!id(entry?.id) || !workflowFile(file) || entry.path !== ".github/workflows/" + file) return null;
    const name = file.replace(/\.ya?ml$/i,"");
    const hint = [name,entry.name].find(n => workflowBots.has(n));
    return {file,number:entry.id,active:entry.state === "active",hint};
  }

  // Support plain workflow files and direct uses of the published action.
  // This deliberately recognizes a narrow subset. Never execute YAML, shell,
  // expressions or references supplied by the repository.
  function inspectWorkflow(source, file) {
    const lines = source.split(/\r?\n/);
    const bots = [];
    const triggers = new Set();
    let on = false;
    let action = false;
    let write = false;
    let scriptIndent = null;
    for (const [i, raw] of lines.entries()) {
      const text = raw.trim();
      if (!text || text.startsWith("#")) continue;
      const indent = raw.length - raw.trimStart().length;
      if (scriptIndent !== null && indent > scriptIndent) continue;
      scriptIndent = null;
      if (/:\s*[>|][-+]?\s*(?:#.*)?$/.test(text)) { scriptIndent=indent; continue; }
      if (!indent) on = /^(?:on|"on"|'on')\s*:/.test(text);
      if (on) {
        if (indent === 0) {
          for (const event of text.slice(text.indexOf(":")+1).split("#")[0].match(/\b(?:pull_request_target|pull_request|check_run|check_suite|workflow_run)\b/g) || []) triggers.add(event);
        } else if (/^(pull_request_target|pull_request|check_run|check_suite|workflow_run)\s*:/.test(text)) triggers.add(text.split(":")[0].trim());
      }
      if (/^(?:issues|pull-requests|statuses):\s*write\b/.test(text)) write = true;
      if (text.startsWith("- ")) action = false;
      if (/^(?:- )?uses:/.test(text)) {
        action = /^(?:- )?uses:\s*["']?sanketpatel32\/repo-triage@[\w./-]+["']?\s*(?:#.*)?$/i.test(text);
      }
      const direct = /^(?:- )?run:\s*go run \.\/bots\/([\w-]+)\s*(?:#.*)?$/.exec(text);
      const selected = action && /^bot:\s*["']?([\w-]+)["']?\s*(?:#.*)?$/.exec(text);
      const bot = direct?.[1] || selected?.[1];
      if (workflowBots.has(bot) && !bots.some(b => b.bot === bot)) bots.push({bot,line:i+1});
    }
    const findings = [];
    const evidence = (key,detail) => {
      const affected = targets[key].filter(bot => bots.some(b => b.bot === bot));
      if (!file.active || !affected.length) return;
      const line = bots.find(b => b.bot === affected[0]).line;
      findings.push({key,item:{kind:"workflows",number:file.number,title:file.file,line,bots:affected,
        detail:detail + " · " + plural(affected.length,"bot")}});
    };
    if ((triggers.has("check_run") || triggers.has("check_suite")) && !triggers.has("workflow_run")) {
      evidence("ciEvents","External checks only");
    }
    if (write && triggers.has("pull_request") && !triggers.has("pull_request_target")) {
      evidence("forkWrites","pull_request with write permissions");
    }
    return {bots,findings};
  }

  async function readWorkflows(base, read, options, report, groups, warn) {
    const list = await read(base + "/actions/workflows?per_page=100");
    if (!Array.isArray(list?.workflows)) throw new Error("Missing workflow list.");
    const files = list.workflows.map(workflowInfo).filter(Boolean);
    report.coverage.workflows = files.length;
    if (list.total_count > list.workflows.length) warn("Only the first 100 workflows were checked.");
    const candidates = options.workflows ? [...files].sort((a,b) => {
      const likely = f => Number(!!f.hint || /^bots?[-.]/i.test(f.file));
      return likely(b) - likely(a);
    }).slice(0,options.full ? 100 : 12) : [];
    const installations = new Map();
    const register = (f,bot,confirmed) => {
      installations.set(f.number + "/" + bot, {bot,file:f.file,number:f.number,active:f.active,confirmed});
    };
    for (const f of files) if (f.hint) register(f,f.hint,false);
    report.installations = [];
    report.coverage.workflowFiles = options.workflows ? 0 : null;
    for (const f of candidates) {
      try {
        const blob = await read(base + "/contents/.github/workflows/" + ref(f.file));
        if (blob?.encoding !== "base64" || typeof blob.content !== "string" || blob.content.length > 512 * 1024) throw new Error("Unsupported workflow size or format.");
        const text = new TextDecoder().decode(Uint8Array.from(atob(blob.content),c => c.charCodeAt(0)));
        const result = inspectWorkflow(text,f);
        for (const {bot} of result.bots) register(f,bot,true);
        for (const {key,item} of result.findings) (groups[key] ??= []).push(item);
        report.coverage.workflowFiles++;
      } catch (error) {
        if (error.name === "AbortError") throw error;
        warn("Workflow review stopped at " + f.file + ". " + error.message,true);
        break;
      }
    }
    if (options.workflows && candidates.length < files.length) warn("Workflow review sampled up to " + candidates.length + " of " + files.length + " files.");
    report.installations = [...installations.values()];
  }

  function overdueReviews(pr, events, now) {
    if (pr.draft || pr.state !== "open" || pr.user?.type === "Bot" || !Array.isArray(pr.requested_reviewers)) return null;
    const hours = [];
    for (const {login} of pr.requested_reviewers) {
      if (typeof login !== "string" || !/^[\w-]+$/.test(login)) continue;
      let requested = 0;
      let notified = 0;
      const mention = new RegExp("@" + login + "(?![a-z0-9-])","i");
      for (const e of events) {
        const at = Date.parse(e?.created_at);
        if (e?.event === "review_requested" && e.requested_reviewer?.login === login && at > requested) requested = at;
        if (e?.event === "commented" && /^<!-- review-reminder -->\r?\n/.test(e.body) && mention.test(e.body) && at > notified) notified = at;
      }
      if (requested > notified && now - requested >= day) hours.push(Math.floor((now-requested)/3600000));
    }
    if (!hours.length) return null;
    const longest = Math.max(...hours);
    const wait = longest >= 48 ? plural(Math.floor(longest / 24),"day") : plural(longest,"hour");
    return {kind:"pull", number:pr.number, title:clean(pr.title), hours:longest,
      detail:plural(hours.length,"reviewer") + " · oldest request " + wait + " ago"};
  }

  // Failed builds are actionable only on the current head. Fork runs may
  // omit pull_requests, so require a unique repo, branch and SHA match.
  function pullFailures(pulls,runs) {
    const heads = new Map();
    for (const pr of pulls) {
      if (!pr.head?.sha || pr.draft || pr.state !== "open") continue;
      if (!heads.has(pr.head.sha)) heads.set(pr.head.sha,[]);
      heads.get(pr.head.sha).push(pr);
    }
    const verdicts = new Set(), failures = [];
    for (const run of runs) {
      if (run?.event !== "pull_request" || !id(run.id) || !id(run.workflow_id)) continue;
      const linked = Array.isArray(run.pull_requests) ? run.pull_requests : [];
      const candidates = (heads.get(run.head_sha) || []).filter(pr => {
        const repo = pr.head.repo?.full_name;
        if (run.head_repository?.full_name && repo?.toLowerCase() !== run.head_repository.full_name.toLowerCase()) return false;
        if (run.head_branch && run.head_branch !== pr.head.ref) return false;
        return linked.length ? linked.some(p => p.number === pr.number) : !!(run.head_branch && run.head_repository?.full_name);
      });
      if (candidates.length !== 1) continue;
      const [pr] = candidates;
      const key = pr.number + "/" + run.workflow_id;
      if (verdicts.has(key)) continue;
      if (run.status === "completed") {
        if (failure.has(run.conclusion)) {
          const ciName = clean(run.name || "Workflow " + run.workflow_id);
          failures.push({kind:"actions/runs",number:run.id,pull:pr.number,ciName,conclusion:run.conclusion,title:clean(pr.title),
            detail:clean(ciName + " · " + run.conclusion.replaceAll("_"," ") + " · " + run.head_sha.slice(0,7))});
        } else if (run.conclusion !== "success") continue;
      }
      verdicts.add(key);
    }
    return failures;
  }

  async function readPulls(base,read,options,report,groups,warn,now) {
    const coverage = report.coverage;
    const pulls = new Map();
    let hasMore = false;
    for (let page=1; page<=(options.full ? 100 : 1); page++) {
      const order = options.full ? "asc" : "desc";
      const batch = await read(base + "/pulls?state=open&sort=updated&direction=" + order + "&per_page=100&page=" + page);
      if (!Array.isArray(batch)) throw new Error("Missing pull request list.");
      for (const pr of batch) {
        if (!id(pr?.number) || typeof pr.title !== "string" || pr.state !== "open") continue;
        const {number,title,state,draft,created_at,requested_reviewers} = pr;
        pulls.set(number,{number,title,state,draft,created_at,requested_reviewers,user:{type:pr.user?.type},
          head:{sha:pr.head?.sha,ref:pr.head?.ref,repo:{full_name:pr.head?.repo?.full_name}}});
      }
      hasMore = batch.length === 100;
      if (!hasMore) break;
    }
    coverage.pullHeads = pulls.size;
    if (hasMore && (report.pulls > pulls.size || coverage.total > report.pulls + report.issues)) {
      warn("PR build and review checks include " + plural(pulls.size,"open pull request") + ".");
    }
    if (!pulls.size) return;
    try {
      const data = await read(base + "/actions/runs?event=pull_request&per_page=100");
      if (!Array.isArray(data?.workflow_runs)) throw new Error("Missing PR run list.");
      coverage.prRuns = data.workflow_runs.length;
      for (const item of pullFailures(pulls.values(),data.workflow_runs)) {
        const key = item.conclusion === "action_required" ? "blocked" : "pullFailed";
        (groups[key] ??= []).push(item);
      }
    } catch (err) {
      warn("PR runs unavailable. " + err.message,true);
      if (err.limited) return;
    }

    coverage.reviews = 0;
    const candidates = [...pulls.values()].filter(pr => !pr.draft && pr.user?.type !== "Bot" &&
      pr.requested_reviewers?.length && now - Date.parse(pr.created_at) >= day);
    const limit = options.full ? 100 : 3;
    for (const pr of candidates.slice(0,limit)) {
      const events = [];
      let complete = false;
      for (let i=1; i<=(options.full ? 10 : 1); i++) {
        const part = await read(base + "/issues/" + pr.number + "/timeline?per_page=100&page=" + i);
        if (!Array.isArray(part)) throw new Error("Missing timeline.");
        events.push(...part);
        if (part.length < 100) {complete = true; break;}
      }
      if (!complete) continue;
      coverage.reviews++;
      const item = overdueReviews(pr,events,now);
      if (item) (groups.reviews ??= []).push(item);
    }
    groups.reviews?.sort((a,b) => b.hours - a.hours);
    if (coverage.reviews < candidates.length) warn("Review timing verified for " + coverage.reviews + " of " + candidates.length + " PRs with requests. Incomplete timelines were skipped.");
  }

  async function scan(input, reader, now = Date.now(), options = {}) {
    let requests = 0;
    let limit;
    let interrupted = false;
    const warnings = [];
    function warn(message, incomplete = false) {
      if (incomplete) interrupted = true;
      if (!warnings.includes(message)) warnings.push(clean(message));
    }
    async function read(path) {
      options.signal?.throwIfAborted();
      if (limit) throw limit;
      requests++;
      try {
        return await reader(path);
      } catch (error) {
        if (error.limited) limit = error;
        throw error;
      }
    }
    const message = error => error?.message || "GitHub did not return the expected data.";
    const info = await read("/repos/" + repository(input));
    if (!validRef(info?.default_branch) || !info.full_name) throw new Error("GitHub returned incomplete repository information.");
    const repo = repository(info.full_name);
    const branch = info.default_branch;
    const base = "/repos/" + repo;
    const coverage = {total:count(info.open_issues_count) ? info.open_issues_count : null, reviews:null, workflows:null, workflowFiles:null};
    const report = {
      version:1, repo, branch, checked:new Date(now).toISOString(), archived:info.archived === true,
      private:info.private === true, issuesEnabled:info.has_issues !== false, issues:null, pulls:null,
      runs:null, release:null, coverage, warnings, findings:[],
    };
    const threads = base + "/issues?state=open&per_page=100&sort=updated&direction=";
    const runsPath = base + "/actions/runs?event=push&per_page=100&branch=" + encodeURIComponent(branch);
    options.onProgress?.("Checking open issues, pull requests and recent builds…");
    const [queue, checks, release] = await Promise.allSettled([
      read(threads + "asc"), read(runsPath), compareRelease(base,branch,read),
    ]);
    options.signal?.throwIfAborted();
    const readable = Array.isArray(queue.value);
    const firstRuns = checks.value?.workflow_runs;
    if (!readable && !Array.isArray(firstRuns)) throw queue.reason || checks.reason || new Error("No usable issue or workflow data.");
    const items = new Map();
    let invalid = 0;
    const collect = chunk => {
      if (!Array.isArray(chunk)) throw new Error("Missing thread list.");
      for (const raw of chunk) {
        const t = summarize(raw);
        if (t) items.set(t.number,t);
        else invalid++;
      }
    };
    if (readable) {
      collect(queue.value);
      try {
        if (queue.value.length === 100 && (coverage.total == null || coverage.total > 100)) {
          if (options.full) {
            for (let page=2; page<=100; page++) {
              options.onProgress?.("Checking open threads · " + items.size + " read…");
              const chunk = await read(threads + "asc&page=" + page);
              collect(chunk);
              if (chunk.length < 100 || coverage.total !== null && items.size >= coverage.total) break;
            }
          } else collect(await read(threads + "desc"));
        }
      } catch (err) {
        warn("Additional threads unavailable. " + message(err),true);
      }
      if (invalid) warn("Skipped " + plural(invalid,"incomplete thread") + ".",true);
      if (coverage.total > items.size) {
        warn("Sampled " + items.size + " of " + coverage.total + " open threads by last update.");
      }
      report.pulls = [...items.values()].filter(item => item.kind === "pull").length;
      report.issues = items.size - report.pulls;
    } else warn("Issues and pull requests unavailable. " + message(queue.reason),true);

    report.release = release.value || null;
    if (release.status === "rejected") warn("Could not compare the latest release. " + message(release.reason),true);
    const runs = [];
    if (Array.isArray(firstRuns)) {
      runs.push(...firstRuns);
      // Only the newest verdict per workflow matters. A full scan can reach
      // less frequent workflows beyond the first page of a busy repository.
      if (options.full && firstRuns.length === 100) {
        try {
          for (let page=2;page<=10 && (checks.value.total_count == null || runs.length < checks.value.total_count);page++) {
            const more = (await read(runsPath + "&page=" + page))?.workflow_runs;
            if (!Array.isArray(more)) throw new Error("Missing run list.");
            runs.push(...more);
            if (more.length < 100) break;
          }
        } catch (err) { warn("Older push runs unavailable. " + message(err),true); }
      }
      report.runs = runs.length;
    } else warn("Workflow runs unavailable. " + message(checks.reason),true);
    const pushes = runs.filter(r => r?.head_branch === branch && r.event === "push" && id(r.id) && id(r.workflow_id));
    if (pushes.length !== runs.length) warn("Some returned runs were incomplete or for another branch.");
    if (report.runs !== null) report.runs = pushes.length;
    const groups = analyze(items.values(),pushes,now,report.release);
    if (!limit) {
      options.onProgress?.(options.workflows ? "Checking the repository’s bot workflows…" : "Looking for existing workflows…");
      try {
        await readWorkflows(base,read,options,report,groups,warn);
      } catch (err) { warn("Workflow list unavailable. " + message(err),true); }
    }
    if (!limit && (report.pulls > 0 || coverage.total > items.size)) {
      options.onProgress?.("Matching PR builds and verifying review requests…");
      try {
        await readPulls(base,read,options,report,groups,warn,now);
      } catch (err) { warn("PR details unavailable. " + message(err),true); }
    }
    options.signal?.throwIfAborted();
    coverage.requests = requests;
    coverage.partial = interrupted;
    coverage.full = !!options.full;
    report.findings = ordered(groups);
    return validate(report);
  }

  // Report imports are data. URLs, instructions and configuration always
  // come from local rules, validated GitHub identifiers and bounded settings.
  function validate(report) {
    const optionalCount = value => value === null || count(value);
    const invalid = () => { throw new Error("Choose a JSON report saved by Repo Triage."); };
    if (report?.version !== 1 || !short(report.repo) || repository(report.repo) !== report.repo ||
        !validRef(report.branch) || !short(report.checked) || !Number.isFinite(Date.parse(report.checked)) ||
        (report.revision !== undefined && !(short(report.revision) && /^[a-f0-9]{40}$/i.test(report.revision))) ||
        ![report.issues,report.pulls,report.runs].every(optionalCount) ||
        ![report.private,report.archived,report.issuesEnabled].every(v => typeof v === "boolean") ||
        (report.release !== null && !(validRef(report.release?.tag) && count(report.release.ahead))) ||
        !Array.isArray(report.warnings) || report.warnings.length > 24 || !report.warnings.every(short) ||
        !Array.isArray(report.findings) || report.findings.length > Object.keys(rules).length) invalid();
    if (report.coverage !== undefined) {
      const c = report.coverage;
      if (!c || ![c.total,c.reviews,c.workflows,c.workflowFiles,c.pullHeads ?? null,c.prRuns ?? null].every(optionalCount) || !id(c.requests) ||
          typeof c.partial !== "boolean" || typeof c.full !== "boolean") invalid();
    }
    if (report.installations !== undefined && (!Array.isArray(report.installations) || report.installations.length > 2000 ||
        !report.installations.every(i => workflowBots.has(i?.bot) && workflowFile(i.file) && id(i.number) &&
          typeof i.active === "boolean" && typeof i.confirmed === "boolean"))) invalid();
    const keys = new Set();
    for (const group of report.findings) {
      const key = group?.key;
      if (typeof key !== "string" || !Object.hasOwn(rules,key) || keys.has(key) ||
          !Array.isArray(group.items) || !group.items.length || group.items.length > 10000) invalid();
      keys.add(key);
      const seen = new Set();
      for (const item of group.items) {
        if (!id(item?.number) || !short(item.title) || !short(item.detail) || seen.has(item.number)) invalid();
        seen.add(item.number);
        if (item.hours !== undefined && (!["idle","reviews","triage","aging"].includes(key) || !count(item.hours))) invalid();
        if (item.severity !== undefined && (key !== "protected" || ![0,1,2].includes(item.severity))) invalid();
        if (item.threshold !== undefined && (!["outdated","reminders"].includes(key) || !id(item.threshold))) invalid();
        if (key !== "failed" && key !== "blocked" && item.workflow !== undefined) invalid();
        if (key !== "pullFailed" && key !== "blocked" && (item.ciName !== undefined || item.pull !== undefined)) invalid();
        if (key === "pullFailed" || key === "blocked" && item.pull !== undefined) {
          if (item.kind !== "actions/runs" || !id(item.pull) || !short(item.ciName) || item.workflow !== undefined) invalid();
        } else if (key === "failed" || key === "blocked") {
          if (item.kind !== "actions/runs" || !id(item.workflow)) invalid();
        } else if (key === "release") {
          if (item.kind !== "compare" || item.number !== report.release?.ahead) invalid();
        } else if (["ciEvents","forkWrites"].includes(key)) {
          if (item.kind !== "workflows" || !workflowFile(item.title) || !id(item.line)) invalid();
          if (item.bots !== undefined && (!Array.isArray(item.bots) || !item.bots.length || item.bots.length > targets[key].length ||
              !item.bots.every(name => targets[key].includes(name)))) invalid();
        } else if (key === "protected" ? !["issues","pull"].includes(item.kind) :
            item.kind !== (["reviews","breaking","aging","titles"].includes(key) ? "pull" : "issues")) invalid();
      }
    }
    return report;
  }

  function url(report, item) {
    const target = "https://github.com/" + report.repo;
    const revision = report.revision || report.branch;
    if (item.kind === "compare") return target + comparison(report.release.tag,revision);
    if (item.kind === "workflows") {
      const file = ref(item.title);
      if (!item.line && !report.revision) return target + "/actions/workflows/" + file;
      return target + "/blob/" + ref(revision) + "/.github/workflows/" + file + (item.line ? "#L" + item.line : "");
    }
    return target + "/" + item.kind + "/" + item.number;
  }

  function ruleFor(group) {
    const rule = rules[group.key];
    if (!targets[group.key]) return rule;
    const affected = [...new Set(group.items.flatMap(i => i.bots || [rule.bot]))];
    return {...rule,bot:affected[0],affected};
  }

  function installed(report, key) {
    const group = report.findings.find(g => g.key === key);
    const bot = group ? ruleFor(group).bot : rules[key].bot;
    const found = report.installations?.filter(i => i.bot === bot) || [];
    return found.sort((a,b) => Number(b.confirmed) - Number(a.confirmed) || Number(b.active) - Number(a.active));
  }

  // A later sample can omit an item for many reasons. Do not claim a fix.
  function compare(before, after) {
    if (before.repo.toLowerCase() !== after.repo.toLowerCase()) throw new Error("Compare two reports from the same repository.");
    const flatten = r => new Map(r.findings.flatMap(({key,items}) => items.map(item =>
      [key + "/" + (item.kind === "compare" ? "release" : item.workflow || item.number), {key,item}])));
    const old = flatten(before);
    const current = flatten(after);
    const diff = (a,b) => [...a].filter(([id]) => !b.has(id)).map(([,v]) => v);
    return {added:diff(current,old), absent:diff(old,current)};
  }

  async function publicRead(path, signal) {
    const response = await fetch("https://api.github.com" + path, {
      signal, credentials:"omit", referrerPolicy:"no-referrer", headers:{ Accept:"application/vnd.github+json" },
    });
    if (!response.ok) {
      if (response.status === 429 || response.status === 403 &&
          (response.headers.get("X-RateLimit-Remaining") === "0" || response.headers.has("Retry-After"))) {
        const seconds = Number(response.headers.get("Retry-After"));
        const reset = seconds ? Date.now() + seconds*1000 : Number(response.headers.get("X-RateLimit-Reset"))*1000;
        const retry = reset > Date.now() ? " after " + new Date(reset).toLocaleTimeString([], {hour:"2-digit",minute:"2-digit"}) : " later";
        throw Object.assign(new Error("GitHub’s public request limit was reached. Retry" + retry + " or import a local report."), {limited:true,status:response.status});
      }
      if (response.status === 404) throw Object.assign(new Error("GitHub couldn’t find this public resource. Check the name or import a local report."), {status:404});
      throw Object.assign(new Error("GitHub returned HTTP " + response.status + ". Check access or try again later."),{status:response.status});
    }
    return response.json();
  }

  // Limit estimates to the evidence actually saved. Shorter delays can make
  // additional work eligible, and a scheduled sweep re-reads the repository.
  function impact(report, bot, values) {
    const group = key => report?.findings.find(g => g.key === key)?.items || [];
    if (bot === "release-reminder" && report?.release) {
      const {ahead} = report.release;
      const threshold = Number(values.THRESHOLD_COMMITS);
      const duplicates = group("reminders");
      const below = ahead < threshold;
      const result = below ? "below" : "at or above";
      const decision = duplicates.length ?
        (below ? "Closure pauses until the duplicate threads are reviewed." : "Only the newest matching reminder can be updated. No new issue is needed.") :
        (below ? "No new reminder is needed." : "The bot looks for one existing thread before opening a reminder.");
      return plural(ahead,"commit") + " in the comparison, " + result + " your threshold of " + threshold + ". " + decision;
    }
    if (!values.MAX_ITEMS_PER_RUN) return "";
    const cap = Number(values.MAX_ITEMS_PER_RUN);
    const key = {"stale-bot":"idle","review-reminder":"reviews","issue-triage-reminder":"triage","pr-aging-bot":"aging"}[bot];
    const items = group(key);
    const threshold = Number(values.STALE_DAYS)*24 || Number(values.REMIND_AFTER_HOURS) || Number(values.GRACE_HOURS);
    let estimate = "";
    if (items.length && threshold && items.every(i => count(i.hours))) {
      const n = items.filter(i => i.hours >= threshold).length;
      estimate = n + " of " + items.length + " listed items meet this delay. ";
    } else if (items.length) {
      estimate = "The report found " + items.length + (items.length === 1 ? " match" : " matches") + " at the default thresholds. ";
    }
    const closure = bot !== "stale-bot" ? "" : values.CLOSE_AFTER_DAYS === "0" ?
      " Automatic closure is off." : " A new warning allows " + plural(Number(values.CLOSE_AFTER_DAYS),"day") + " before closure.";
    return estimate + "The bot can change up to " + plural(cap,"item") + " per run." + closure;
  }

  function reminderStatus(report, group) {
    if (!["outdated","reminders"].includes(group.key) || !report.release) return "";
    const {ahead,tag} = report.release;
    const thresholds = [...new Set(group.items.map(i => i.threshold))];
    const threshold = thresholds.length === 1 && thresholds[0];
    return plural(ahead,"commit") + " since " + tag +
      (threshold ? " · " + (ahead < threshold ? "below" : "at or above") + " the recorded threshold of " + threshold + "." : ".");
  }

  const plain = text => clean(text).replace(/@/g,"@\u200b").replace(/:\/\//g,":\u200b//")
    .replace(/[\\*_\x60<>\[\]~|#]/g,"\\$&");

  // Only offer work already observed in the snapshot. Shortening a delay
  // cannot tell us about new issues, pending requests or changes since then.
  function trialPreview(report, key, delay) {
    const group = report.findings.find(g => g.key === key);
    if (!group || !["idle","triage","reviews","aging"].includes(key)) throw new Error("No trial for this finding");
    const days = key === "idle";
    const threshold = key === "aging" ? 0 : days ? delay * 24 : delay;
    if (key !== "aging" && (!id(delay) || delay > (days ? 365 : 8760))) throw new Error("Invalid delay");
    const waiting = new Map();
    if (key === "reviews") {
      for (const g of report.findings) {
        if (g.key !== "blocked" && g.key !== "pullFailed") continue;
        for (const i of g.items) if (i.pull && !waiting.has(i.pull)) waiting.set(i.pull,i);
      }
    }
    const message = {
      idle: `This issue has been inactive for over ${delay} days and is now marked stale. This is a reminder only. It will stay open.`,
      triage: "Add the needs-triage label if the issue still has no label, assignee or milestone.",
      reviews: "Mention the overdue reviewers and ask “Could you review this PR when you have a chance?”",
      aging: "Update the age label based on the opening date. Keep any unrelated labels.",
    }[key];
    const rows = group.items.map(item => {
      // Version 1 reports initially recorded PR age only in the detail line.
      const legacy = key === "aging" && /^(\d{1,6}) days open · aging\/(week|stale|ancient)$/.exec(item.detail);
      const hours = item.hours ?? (legacy ? Number(legacy[1])*24 : undefined);
      const build = waiting.get(item.number);
      let skip = "";
      if (build) skip = "Check build first";
      else if (hours === undefined && threshold > (days ? 720 : 24)) skip = "Age unknown";
      else if (hours < threshold) skip = "Too recent";
      const action = {idle:"Warn", triage:"Label", reviews:"Remind",
        aging:hours === undefined ? "Age label" : ageLabel(Math.floor(hours/24))}[key];
      return {item, action, skip, hours, build};
    });
    return {rows,message,delay:key === "aging" ? "" : plural(delay,days ? "day" : "hour"),held:rows.filter(row=>row.build)};
  }

  function trialMarkdown(report,key,preview,numbers) {
    const selected = preview.rows.filter(row => !row.skip && numbers.has(row.item.number));
    const lines = ["# Repo Triage · " + report.repo, "", "## " + rules[key].title,
      "", "Checked " + plain(report.checked) + (preview.delay ? " · Delay of " + preview.delay : "") + ".",
      "", key === "idle" ? "Proposed comment after adding the stale label\n\n> " + preview.message : preview.message,
      "", "Selected " + selected.length + " of " + preview.rows.length + " items in this finding.", ""];
    if (report.private) lines.push("Private repository. Review titles before sharing.", "");
    for (const {item,action} of selected) {
      lines.push(`- [ ] ${action} [#${item.number}](${url(report,item)}) ${plain(item.title).trim()}`);
    }
    lines.push("", "This plan uses a saved check. Verify the current state before applying changes.");
    return lines.join("\n") + "\n";
  }

  function markdown(report, previous) {
    const link = (item, source = report) => "[" + (item.kind === "compare" ? "Compare" : item.kind === "workflows" ? "Line " + item.line : "#" + item.number) +
      "](" + url(source,item) + ") " + plain(item.title);
    const lines = [
      "# Repo Triage · " + report.repo, "", "Checked " + plain(report.checked) + " on " + plain(report.branch) + ".",
      [["issues","issue"],["pulls","pull request"],["runs","push run"]].map(([key,noun]) =>
        report[key] === null ? noun + " count unavailable" : plural(report[key],noun)).join(" · "),
      ...(report.coverage?.prRuns != null ? [plural(report.coverage.prRuns,"PR run") + " matched against " +
        plural(report.coverage.pullHeads,"open PR head") + "."] : []),
      ...(report.coverage?.reviews != null ? [plural(report.coverage.reviews,"complete review timeline") + " checked."] : []),
      ...(report.release ? [plural(report.release.ahead,"commit") + " ahead of [" + plain(report.release.tag) + "](" + url(report,{kind:"compare"}) + ")."] : []),
      ...(report.coverage?.workflowFiles != null ? [plural(report.coverage.workflowFiles, "workflow file") + " checked."] : []),
      ...(report.coverage?.requests ? [plural(report.coverage.requests,"GitHub request") + "."] : []),
      ...(report.private ? ["","Private repository. Review titles before sharing."] : []),
      ...(report.archived ? ["","Archived repository. Changes require unarchiving."] : []),
      ...(report.issuesEnabled ? [] : ["","Issues are disabled in this repository."]),
      ...report.warnings.map(text => "> " + plain(text)),
    ];
    if (previous) {
      const {added,absent} = compare(previous,report);
      lines.push("", "## Changes since " + plain(previous.checked), "", added.length + " newly observed · " + absent.length + " no longer seen in the data checked.");
      for (const [label,group,source] of [["New",added,report],["No longer seen",absent,previous]]) {
        for (const {key,item} of group) lines.push("- " + label + " · " + rules[key].title + " · " + link(item,source));
      }
    }
    if (!report.findings.length) lines.push("", "No matches in the data checked.");
    for (const group of report.findings) {
      const {key,items} = group;
      const rule = ruleFor(group);
      lines.push("", "## " + rule.title + " (" + items.length + ")", "", "**" + rule.priority + "** · " + rule.reason, "");
      const status = reminderStatus(report,group);
      if (status) lines.push(plain(status),"");
      for (const item of items) lines.push("- " + link(item) + " — " + plain(item.detail) + (item.workflow && !rule.manual ? " · CI_WORKFLOW=" + item.workflow : "") +
        (item.pull ? " · [PR #" + item.pull + "](https://github.com/" + report.repo + "/pull/" + item.pull + ")" : ""));
      if (rule.affected?.length) lines.push("", "Affected jobs · " + rule.affected.join(", "));
      lines.push("",rule.fix);
      for (const flow of installed(report,key)) {
        const target = url(report,{kind:"workflows",title:flow.file});
        lines.push("", (flow.confirmed ? "Existing bot reference" : "Possible matching workflow") + " · [" + plain(flow.file) + "](" + target + ")" + (flow.active ? "" : " (inactive)"));
      }
      if (!rule.manual) lines.push("", "Review [" + rule.bot + "](https://github.com/sanketpatel32/repo-triage/tree/main/bots/" + rule.bot + ").");
    }
    return lines.join("\n") + "\n";
  }

  return {repository, rules, ruleFor, inspect, inspectWorkflow, pullFailures, overdueReviews, declaration, scan, url, publicRead, markdown, validate, installed, compare, reminderStatus, impact, trialPreview, trialMarkdown};
})();

if (typeof module !== "undefined") module.exports = Triage;
