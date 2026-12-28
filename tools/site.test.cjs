// No package install or GitHub access required. Run with node --test tools/site.test.cjs.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { readFileSync } = require("node:fs");
const bots = require("../manifest.json");
const check = require("../docs/check.js");
const setup = require("../docs/setup.js");

const now = Date.parse("2026-06-18T12:00:00Z");
const daysAgo = days => new Date(now - days * 86400000).toISOString();
const issue = (number, extra = {}) => ({
  number, title: "Report " + number, state: "open", created_at: daysAgo(9), updated_at: daysAgo(2),
  assignees: [], labels: [], milestone: null, ...extra,
});
const pr = (n, extra) => issue(n, { pull_request: {}, title: "fix: sync", ...extra });
const run = (id, conclusion, workflow_id = 7) => ({
  id, event: "push", head_branch: "trunk", name: "Build", run_number: id, status: "completed", workflow_id, conclusion,
});
const metadata = { full_name: "demo/team", default_branch: "trunk", has_issues: true };
const mock = (items, runs) => async path => {
  if (path === "/repos/demo/team") return metadata;
  if (path.endsWith("/releases/latest")) throw Object.assign(new Error("No release"), {status:404});
  if (path.includes("/issues?")) return items;
  if (path.includes("/actions/workflows?")) return {workflows:[]};
  if (path.includes("/pulls?")) return [];
  assert.match(path, /\/actions\/runs\?event=push.*branch=trunk/);
  return { workflow_runs: runs };
};

test("accepts repository names and GitHub URLs, never arbitrary paths or flags", async () => {
  for (const input of ["demo/team", "https://github.com/demo/team/", " demo/team.git ",
    "https://github.com/demo/team/issues/13#issuecomment-20", "https://github.com/demo/team/pull/7/files",
    "https://github.com/demo/team/actions/runs/10/job/14", "https://github.com/demo/team?tab=readme-ov-file",
    "https://github.com/demo/team/blob/main/src/index.js#L5"]) {
    assert.equal(check.repository(input), "demo/team");
  }
  for (const bad of ["owner", "-H/args", "demo/..", "foo/bar?q=abc", "a/b/c", "https://other.test/demo/team", "demo/../../me", "foo/bar#x", "a/%2f",
    "https://github.com.example/demo/team/pull/2", "https://github.com/demo/../issues/3", "https://github.com/demo/team/not-a-page"]) {
    await assert.rejects(check.scan(bad, () => assert.fail("unexpected request")), /owner\/repo/);
  }
});

test("the public check makes credential-free reads and explains GitHub's request limit", async t => {
  const fetch = t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url,"https://api.github.com/repos/demo/team");
    assert.equal(init.credentials,"omit");
    assert.equal(init.referrerPolicy,"no-referrer");
    assert.equal(init.method || "GET","GET");
    assert.equal(new Headers(init.headers).has("authorization"),false);
    return new Response(null,{status:403,headers:{"X-RateLimit-Remaining":"0"}});
  });
  await assert.rejects(check.scan("demo/team", check.publicRead), /public request limit.*local report/);
  assert.equal(fetch.mock.callCount(),1);
});

test("each finding identifies the affected item and an actual bot", async () => {
  const reminder = { body: "<!-- release-reminder -->\nDetails", user: { type: "Bot" } };
  const report = check.validate(await check.scan("demo/team", mock([
    issue(10), issue(11, { labels: [{ name: "stale" }], title: "[P1] urgent" }),
    issue(12, reminder), issue(13, reminder), issue(14, { updated_at: daysAgo(31), created_at: daysAgo(40) }),
    pr(15, { title: "feat!: change API" }), pr(16, { title: "new API", labels: [{ name: "aging/week" }] }),
  ], [run(42, "failure")]), now));
  assert.deepEqual(Object.fromEntries(report.findings.map(f => [f.key, f.items.map(i => i.number)])), {
    failed: [42], protected: [11], reminders: [13,12], breaking: [15], triage: [10], aging: [15], idle: [14], titles: [16],
  });
  assert.equal(report.pulls, 2);
  assert.equal(report.issues, 5);
  assert.match(check.markdown(report), /github.com\/demo\/team\/pull\/15/);
  assert.match(check.markdown(report), /CI_WORKFLOW=7/);
  assert.ok(!JSON.stringify(report).includes("<!--"));
  for (const {bot,manual} of Object.values(check.rules)) assert.ok(manual || bots.some(b => b.name === bot));
});

test("skip exempt, already managed, triaged, draft, recent, or unrelated items", () => {
  const tasks = [
    issue(1, { labels: [{name:"needs-triage"}] }), issue(2, { assignees:[{}] }),
    issue(3, { milestone:{} }), issue(4, { created_at:daysAgo(.9) }), issue(5, { state:"closed" }),
    issue(6, { labels:[{name:"pinned"},{name:"stale"}], title:"[P1] pinned", updated_at:daysAgo(38) }),
    issue(7, { body:"<!-- release-reminder -->" }), pr(8, { draft:true }),
    pr(9, { title:"fix(api)!: support old clients", labels:[{name:"breaking-change"},{name:"aging/week"}] }),
    pr(10, { user:{type:"Bot"} }), issue(11, { body:"<!-- default-branch-ci-watchdog:7:10:1 -->", labels:[{name:"bot:default-branch-ci"}] }),
  ];
  assert.deepEqual(check.inspect(tasks, [run(10,"failure")], now), []);
});

test("a newer pass or pending run supersedes a failure, a cancellation does not", async () => {
  const runs = [
    run(14, "success"), run(13, "failure"), { ...run(12, null, 8), status: "in_progress" },
    run(11,"failure",8), run(10,"cancelled",9), run(9,"timed_out",9),
    {...run(8,"failure",10),head_branch:"feature"}, {...run(7,"failure",11),event:"pull_request"},
  ];
  const report = await check.scan("demo/team", mock([],runs), now);
  assert.deepEqual(report.findings[0].items.map(i => i.number), [9]);
});

test("a partial scan is distinguished from a clean result, a total outage fails", async () => {
  const read = async path => {
    if (path.includes("/actions")) throw new Error("Forbidden");
    return mock([issue(1)], [])(path);
  };
  const result = await check.scan("demo/team", read, now);
  assert.equal(result.runs, null);
  assert.match(result.warnings[0], /Forbidden/);
  assert.equal(result.findings[0].key, "triage");
  await assert.rejects(check.scan("demo/team", async path => {
    if (path.endsWith("team")) return metadata;
    throw new Error("No access");
  }), /No access/);
});

test("sample both ends of a busy queue, deduplicate, and disclose coverage", async () => {
  const result = await check.scan("demo/team", async path => {
    if (path.endsWith("team")) return {...metadata, open_issues_count: 434};
    if (path.endsWith("/releases/latest")) return null;
    if (path.includes("/actions")) return {workflow_runs: []};
    return Array.from({length:100}, (_,i) => issue(1+i+(path.endsWith("desc") ? 99 : 0)));
  }, now);
  assert.equal(result.issues, 199);
  assert.match(result.warnings[0], /199 of 434/);
});

test("compare the release tag with the actual branch and avoid duplicating an existing reminder", async () => {
  const read = async path => {
    if (path.endsWith("/releases/latest")) return {tag_name:"build/1"};
    if (path.includes("/compare/")) {
      assert.equal(path,"/repos/demo/team/compare/build%2F1...trunk?per_page=1");
      return {ahead_by: 22};
    }
    return mock([],[])(path);
  };
  const report = check.validate(await check.scan("demo/team", read, now));
  assert.equal(report.findings[0].key,"release");
  assert.match(check.markdown(report), /22 commits ahead/);
  assert.deepEqual(check.inspect([issue(7, {body:"<!-- release-reminder -->"})], [], now, report.release), []);
  assert.deepEqual(check.inspect([], [], now, {tag:"v2", ahead: 19}), []);
});

test("the saved example and JSON imports only allow known findings and GitHub targets", () => {
  const html = readFileSync(require.resolve("../docs/index.html"), "utf8");
  const saved = check.validate(JSON.parse(html.match(/id="example">(.+)<\/script>/)[1]));
  const item = saved.findings[0].items[0];
  assert.match(check.url(saved, item), /^https:\/\/github\.com\//);
  assert.equal(saved.repo, "sanketpatel32/repo-triage");
  assert.match(saved.revision, /^[a-f0-9]{40}$/);
  const file = saved.findings.find(g => g.key === "ciEvents").items[0];
  assert.equal(check.url(saved,file),`https://github.com/${saved.repo}/blob/${saved.revision}/.github/workflows/${file.title}#L${file.line}`);
  assert.ok(check.url(saved,{kind:"compare"}).endsWith("..." + saved.revision));
  assert.throws(() => check.validate({...saved,revision:"main/../other"}));
  assert.throws(() => check.validate({...saved,repo:"other.test/#/bad"}));
  assert.throws(() => check.validate({...saved,findings:[{key:"__proto__",items:[item]}]}));
  assert.throws(() => check.validate({...saved,findings:[{key:"triage",items:[{...item,kind:"../../"}]}]}));
});

test("every bot has a valid default, a workflow, an agent prompt and self-hosting instructions", () => {
  const script = readFileSync(require.resolve("../docs/catalog.js"), "utf8");
  assert.deepEqual(JSON.parse(script.split("const BOTS = ")[1].trim().slice(0,-1)), bots);
  for (const bot of bots) {
    const config = {};
    for (const [key, [,def,range]] of Object.entries(setup.fields[bot.name] || {})) {
      config[key] = def || (key === "PROJECT_OWNER" ? "demo" : "1");
      assert.equal(setup.validate(key, config[key], range), "", key);
    }
    for (const key of bot.required_env) assert.ok(key === "REPO" || config[key]);
    const yaml = setup.generate(bot, "actions", {config});
    assert.match(yaml, /^name: [a-z-]+\non:\n/);
    assert.ok(!yaml.includes("change-me") && !yaml.includes("undefined"));
    for (const event of bot.gh_events) {
      const trigger = event === "pull_request" ? "pull_request_target" : event;
      assert.ok(yaml.includes("\n  "+trigger+":"),bot.name);
    }
    for (const [scope, value] of Object.entries(bot.actions_perms)) assert.ok(yaml.includes("\n  "+scope+": "+value));
    for (const key of bot.required_env) assert.ok(yaml.includes(key));
    if (bot.type === "cron") {
      assert.ok(setup.schedules[bot.schedule]);
      assert.match(yaml, /workflow_dispatch/);
      assert.match(yaml, /\$\{\{ github.repository \}\}/);
    }
    {
      const dry = setup.generate(bot, "actions", {config: {...config, DRY_RUN:"true"}});
      assert.doesNotMatch(dry, /: write\b/);
      assert.match(dry, /DRY_RUN/);
    }
    assert.ok(setup.generate(bot,"agent",{config}).includes(yaml));
    assert.match(setup.generate(bot,"binary",{config}), /GITHUB_TOKEN_FILE/);
    assert.match(setup.generate(bot,"docker",{config}), /GITHUB_TOKEN/);
  }
});

test("generated triggers, permissions, durable state and token references match the handlers", () => {
  const yaml = name => setup.generate(bots.find(bot => bot.name === name),"actions", {config:{PROJECT_OWNER:"demo",PROJECT_NUMBER:"1"}});
  for (const name of ["branch-sweeper","release-drafter","contributor-milestones"]) {
    assert.match(yaml(name), /pull_request_target:\n    types: \[closed\]/);
    assert.doesNotMatch(yaml(name), /schedule:|push:/);
  }
  assert.doesNotMatch(yaml("merge-conflict-detector"), /pull_request:/);
  assert.match(yaml("discussion-triage-bot"), /discussions: read/);
  for (const name of ["changelog-checker","license-header-checker","breaking-change-guard","conventional-pr-check"]) {
    assert.match(yaml(name), /statuses: write/);
  }
  assert.match(yaml("project-board-sync"), /secrets.GH_PAT/);
  assert.match(yaml("stale-bot"), /path: .github\/repo-triage\/stale-state.json/);
  assert.match(yaml("flaky-test-tracker"), /path: .github\/repo-triage\/flaky-state.json/);
});

test("only the live flake tracker opts in to saving state on workflow completion", () => {
  const workflow = readFileSync(require.resolve("../.github/workflows/bots-checks.yml"),"utf8").replace(/\r\n/g,"\n");
  assert.equal(workflow.match(/cache-mode:/g)?.length,1);
  assert.match(workflow,/^  flaky-test-tracker:\n(?:    .*\n)*?    cache-mode: write$/m);
  for (const bot of bots) {
    const config = {PROJECT_OWNER:"org",PROJECT_NUMBER:"1"};
    const live = setup.generate(bot,"actions",{config});
    const dry = setup.generate(bot,"actions",{config:{...config,DRY_RUN:"true"}});
    assert.doesNotMatch(dry,/cache-mode: write|actions\/cache@/);
    if (bot.name === "flaky-test-tracker") {
      assert.match(live,/^    cache-mode: write$/m);
      assert.match(live,/actions\/cache@/);
      assert.match(dry,/actions\/cache\/restore@/);
    } else assert.doesNotMatch(live,/cache-mode: write/);
  }
});

test("settings reject template injection, out-of-range numbers and invalid thresholds", () => {
  assert.ok(setup.validate("BRANCH", "feature/\nnext: xyz"));
  assert.ok(setup.validate("SKIP_LABEL", "${{ secrets.TOKEN }}"));
  assert.ok(setup.validate("CI_WORKFLOW", "../ci.yml"));
  assert.ok(setup.validate("STALE_DAYS", "366", 365));
  assert.ok(setup.validate("SIZE_TIER_MAX", "50,20,40,80"));
  assert.equal(setup.validate("CI_WORKFLOW", "ci.yml"), "");
});

test("templates, examples and negative sentences do not declare breaking changes", () => {
  for (const body of ["There are no breaking changes.", "## Breaking changes", "BREAKING CHANGE: n/a",
    "<!--\nBREAKING CHANGE: template\n-->", "~~~\nBREAKING CHANGE: sample\n~~~", "BREAKING CHANGE:"]) {
    assert.equal(check.declaration("docs: improve guide",body),"");
  }
  assert.match(check.declaration("fix(api)!: change",""),/title/);
  assert.match(check.declaration("fix: change","More\nBreaking-change: removed route"),/footer/);
});

test("one old reminder is actionable only below its own recorded threshold", () => {
  const tracked = issue(8,{user:{type:"Bot"},body:"<!-- release-reminder -->\nConfigured threshold: 10 commits (THRESHOLD_COMMITS)."});
  const release = {tag:"v1",ahead:4};
  const [group] = check.inspect([tracked],[],now,release);
  assert.equal(group.key,"outdated");
  assert.match(check.reminderStatus({release},group),/4 commits.*below.*10/);
  assert.deepEqual(check.inspect([tracked],[],now,{tag:"v1",ahead:10}),[]);
  assert.deepEqual(check.inspect([tracked],[],now,null),[]);
});

test("review timing uses pending requests, re-requests and managed reminders", () => {
  const pending = {...pr(15),requested_reviewers:[{login:"alex"}]};
  const request = days => ({event:"review_requested",created_at:daysAgo(days),requested_reviewer:{login:"alex"}});
  const reminder = (days,name="alex") => ({event:"commented",created_at:daysAgo(days),body:"<!-- review-reminder -->\n@"+name});
  assert.equal(check.overdueReviews(pending,[request(8),reminder(5),request(.25)],now),null);
  assert.equal(check.overdueReviews(pending,[request(8),reminder(2)],now),null);
  assert.match(check.overdueReviews(pending,[request(8),reminder(5),request(2)],now).detail,/2 days/);
  assert.match(check.overdueReviews(pending,[request(1),reminder(.5,"alexander")],now).detail,/24 hours/);
  assert.equal(check.overdueReviews({...pending,draft:true},[request(1)],now),null);
  assert.equal(check.overdueReviews({...pending,requested_reviewers:[]},[request(3)],now),null);
});

test("a partial timeline cannot prove when the last review was requested", async () => {
  const candidate = {...pr(8),requested_reviewers:[{login:"amy"}]};
  const timeline = Array.from({length:100},()=>({event:"review_requested",created_at:daysAgo(2),requested_reviewer:{login:"amy"}}));
  const read = async path => {
    if (path.includes("/timeline?")) return path.endsWith("page=2") ? [] : timeline;
    if (path.includes("/pulls?")) return [candidate];
    return mock([candidate],[])(path);
  };
  const partial = await check.scan("demo/team",read,now);
  assert.equal(partial.coverage.reviews,0);
  assert.equal(partial.findings.some(g=>g.key==="reviews"),false);
  assert.match(partial.warnings.join(" "),/timeline/);
  const full = await check.scan("demo/team",read,now,{full:true});
  assert.equal(full.coverage.reviews,1);
  assert.equal(full.findings[0].key,"reviews");
  assert.ok(!JSON.stringify(full).includes("amy"));
});

test("full mode reads the middle of a busy issue queue and has no 200-item import cutoff", async () => {
  const read = async path => {
    if (path.endsWith("team")) return {...metadata,open_issues_count:212};
    if (path.includes("/issues?")) {
      const page = Number(new URL("https://api.github.com"+path).searchParams.get("page")||1);
      return Array.from({length: page === 3 ? 12 : 100}, (_,i) => issue((page-1)*100+i+1,{body:"Private text"}));
    }
    return mock([],[])(path);
  };
  const result = await check.scan("demo/team",read,now,{full:true});
  assert.equal(result.issues,212);
  assert.equal(check.validate(result).findings[0].items.length,212);
  assert.deepEqual(result.warnings,[]);
  assert.ok(!JSON.stringify(result).includes("Private text"));
});

test("missing and malformed pages never appear as an all-clear result",async () => {
  const result = await check.scan("demo/team",path => path.includes("/issues?") ?
    [{number:1},issue(2,{labels:null}),issue(3)] : mock([],[])(path),now);
  assert.equal(result.issues,1);
  assert.equal(result.coverage.partial,true);
  assert.match(result.warnings.join(" "),/incomplete/);
  assert.equal(result.findings[0].items[0].number,3);
});

test("workflow file inspection is opt-in, bounded and reports file and line without source",async () => {
  const calls = [];
  const workflow = {id:17,state:"active",name:"checks",path:".github/workflows/bots-checks.yml"};
  const yaml = "on:\n  check_run:\n    types: [completed]\njobs:\n  run:\n    steps:\n      - run: go run ./bots/ci-failure-commenter\n# PRIVATE_SOURCE";
  const read = async path => {
    calls.push(path);
    if (path.includes("/actions/workflows?")) return {workflows:[workflow,{...workflow,id:18,path:".github/workflows/../../bad.yml"}]};
    if (path.includes("/contents/")) return {encoding:"base64",content:Buffer.from(yaml).toString("base64")};
    return mock([],[])(path);
  };
  const first = await check.scan("demo/team",read,now);
  assert.equal(first.coverage.workflowFiles,null);
  assert.ok(!calls.some(p=>p.includes("/contents/")));
  const result = await check.scan("demo/team",read,now,{workflows:true});
  assert.equal(calls.filter(p=>p.includes("/contents/")).length,1);
  assert.equal(result.findings[0].key,"ciEvents");
  assert.equal(check.installed(result,"ciEvents")[0].confirmed,true);
  assert.match(check.url(result,result.findings[0].items[0]),/\/blob\/trunk\/.github\/workflows\/bots-checks.yml#L7$/);
  assert.ok(!JSON.stringify(result).includes("PRIVATE_SOURCE"));
  assert.equal(check.inspectWorkflow(yaml.replace("check_run:","workflow_run:"),workflow).findings.length,0);
  assert.equal(check.inspectWorkflow(yaml.replace("- run: go","- run: |\n          # go"),workflow).bots.length,0);
});

test("detects pinned Repo Triage steps with or without a display name", () => {
  const file = {file:"test.yml", number:44, active:true};
  const steps = [
    "- uses: sanketpatel32/repo-triage@v0.1.1",
    "- name: Check CI\n        uses: 'sanketpatel32/repo-triage@" + "a".repeat(40) + "' # reviewed",
  ];
  for (const step of steps) {
    const source = "on: check_run\njobs:\n  test:\n    steps:\n      " + step + "\n        with:\n          bot: ci-failure-commenter";
    const result = check.inspectWorkflow(source,file);
    assert.equal(result.findings[0].key,"ciEvents");
    assert.deepEqual(result.findings[0].item.bots,["ci-failure-commenter"]);
    assert.equal(check.inspectWorkflow(source.replace("repo-triage@", "repo-triage-copy@"), file).bots.length,0);
    assert.equal(check.inspectWorkflow(source.replace("sanketpatel32/", "other/"), file).bots.length,0);
  }
});

test("inactive exact matches and unconfirmed workflow names are distinct",async () => {
  const report = await check.scan("demo/team",path => path.includes("/actions/workflows?") ? {
    workflows:[{id:88,name:"scheduled",path:".github/workflows/stale-bot.yml",state:"disabled_manually"}]
  } : mock([],[])(path),now);
  assert.deepEqual(check.installed(report,"idle"),[{bot:"stale-bot",file:"stale-bot.yml",number:88,active:false,confirmed:false}]);
});

test("quota exhaustion stops optional reads and preserves the evidence already collected",async () => {
  const calls = [];
  const read = async path => {
    calls.push(path);
    if (path.includes("/actions/workflows?")) return {workflows:[1,2].map(id=>({id,name:"test",path:".github/workflows/job"+id+".yml",state:"active"}))};
    if (path.includes("/contents/")) throw Object.assign(new Error("Limit reached"),{limited:true});
    return mock([pr(4)],[])(path);
  };
  const report = await check.scan("demo/team",read,now,{workflows:true});
  assert.equal(report.coverage.partial,true);
  assert.equal(calls.filter(p=>p.includes("/contents/")).length,1);
  assert.ok(!calls.some(p=>p.includes("/pulls?")));
  assert.equal(report.findings[0].key,"aging");
  assert.match(report.warnings[0],/Limit reached/);
});

test("aborting a scan does not publish a truncated result",async () => {
  const controller = new AbortController();
  await assert.rejects(check.scan("demo/team",async path => {
    if (path.includes("/issues?")) controller.abort();
    return mock([],[])(path);
  },now,{signal:controller.signal}),{name:"AbortError"});
});

test("comparisons label absence without claiming a resolution and restrict the target repo",async () => {
  const before = await check.scan("demo/team",mock([issue(5),issue(6)],[]),now);
  const after = await check.scan("demo/team",mock([issue(6),issue(7)],[]),now+86400000);
  const changes = check.compare(before,after);
  assert.deepEqual(changes.added.map(x=>x.item.number),[7]);
  assert.deepEqual(changes.absent.map(x=>x.item.number),[5]);
  assert.match(check.markdown(after,before),/1 newly observed · 1 no longer seen/);
  assert.throws(()=>check.compare(before,{...after,repo:"other/repo"}));
});

test("Markdown keeps earlier workflow lines and bot references on the checked revision", () => {
  const html = readFileSync(require.resolve("../docs/index.html"),"utf8");
  const before = check.validate(JSON.parse(html.match(/id="example">(.+)<\/script>/)[1]));
  const after = check.validate({...before,revision:undefined,branch:"next",findings:[],installations:[]});
  const diff = check.markdown(after,before);
  const files = before.findings.flatMap(g=>g.items).filter(i=>i.kind==="workflows");
  assert.ok(files.length);
  for (const item of files) assert.ok(diff.includes(check.url(before,item)));
  const first = check.installed(before,"protected")[0];
  assert.ok(check.markdown(before).includes(`/blob/${before.revision}/.github/workflows/${first.file}`));
  assert.ok(check.markdown({...before,revision:undefined}).includes(`/actions/workflows/${first.file}`));
});

test("Markdown can compare a previous release against missing or changed release data",async () => {
  const after = await check.scan("demo/team",mock([],[]),now);
  const release = {tag:"build/1",ahead:23};
  const before = check.validate({...after,checked:daysAgo(1),release,findings:check.inspect([],[],now,release)});
  for (const current of [null,{tag:"v2",ahead:1}]) {
    const text = check.markdown({...after,release:current},before);
    assert.match(text,/No longer seen .*\/compare\/build%2F1\.\.\.trunk/);
    if (current) assert.match(text,/\/compare\/v2\.\.\.trunk/);
  }
});

test("imports reject malformed references, duplicated groups and forged workflow URLs",async () => {
  const report = await check.scan("demo/team",mock([issue(1)],[]),now);
  assert.throws(()=>check.validate({...report,findings:[...report.findings,...report.findings]}));
  assert.throws(()=>check.validate({...report,branch:"../../bad"}));
  assert.throws(()=>check.validate({...report,installations:[{file:"../../bad.yml",number:7,bot:"stale-bot",active:true,confirmed:true}]}));
  const group = {key:"forkWrites",items:[{kind:"workflows",title:"bad.yml?x",number:7,line:6,detail:"X"}]};
  assert.throws(()=>check.validate({...report,findings:[group]}));
  assert.ok(!check.markdown({...report,findings:[{key:"triage",items:[{kind:"issues",number:1,title:"[link](javascript:x)\n@user",detail:"OK"}]}]}).includes("\n@user"));
});

test("PR feedback requires a unique current head, including forks with no association in the run", async () => {
  const pull = {...pr(7),head:{sha:"abc1234",ref:"fix/bug",repo:{full_name:"fork/team"}}};
  const current = {...run(100,"failure"),event:"pull_request",pull_requests:[],head_sha:pull.head.sha,
    head_branch:pull.head.ref,head_repository:pull.head.repo};
  const previous = {...current,id:97,head_sha:"older"};
  assert.deepEqual(check.pullFailures([pull],[previous]),[]);
  assert.deepEqual(check.pullFailures([pull],[{...current,head_repository:{full_name:"other/team"}}]),[]);
  assert.deepEqual(check.pullFailures([pull,{...pull,number:8}],[current]),[]);
  assert.deepEqual(check.pullFailures([pull],[{...current,conclusion:"success"},current]),[]);
  assert.deepEqual(check.pullFailures([pull],[{...current,status:"in_progress"},current]),[]);
  assert.equal(check.pullFailures([pull],[current])[0].pull,7);
  const report = await check.scan("demo/team",async path=>{
    if (path.includes("/pulls?")) return [pull];
    if (path.includes("event=pull_request")) return {workflow_runs:[current,{...current,id:101,workflow_id:10,conclusion:"action_required"}]};
    return mock([pull],[])(path);
  },now);
  assert.equal(report.coverage.prRuns,2);
  assert.equal(report.findings.find(g=>g.key==="pullFailed").items.length,1);
  assert.equal(report.findings.find(g=>g.key==="blocked").items[0].number,101);
  assert.equal(check.rules.blocked.manual,true);
  const text = check.markdown(report);
  assert.match(text,/\/actions\/runs\/100/);
  assert.match(text,/\/pull\/7/);
  assert.doesNotMatch(text,/undefined/);
});

test("the sample shows the original problems and this checkout corrects both workflow triggers", () => {
  const html = readFileSync(require.resolve("../docs/index.html"),"utf8");
  const saved = check.validate(JSON.parse(html.match(/id="example">(.+)<\/script>/)[1]));
  for (const [file,key,trigger] of [["bots-pr.yml","forkWrites","pull_request_target"],["bots-checks.yml","ciEvents","workflow_run"]]) {
    const old = saved.findings.find(group=>group.key===key);
    assert.equal(old.items[0].title,file);
    const workflow = readFileSync(require.resolve("../.github/workflows/"+file),"utf8");
    const result = check.inspectWorkflow(workflow,{file,number:1,active:true});
    assert.ok(result.bots.some(row=>row.bot===check.rules[key].bot));
    assert.deepEqual(result.findings,[]);
    assert.match(workflow,new RegExp("^  "+trigger+":","m"));
    assert.match(workflow,/^permissions: \{\}$/m);
    assert.match(workflow,/ref: \$\{\{ github.event.repository.default_branch \}\}/);
    assert.doesNotMatch(workflow,/pull_request\.head|workflow_run\.head|download-artifact|persist-credentials: true/);
  }
});

test("each job in the report previews its own workflow trigger", () => {
  const html = readFileSync(require.resolve("../docs/index.html"),"utf8");
  const saved = check.validate(JSON.parse(html.match(/id="example">(.+)<\/script>/)[1]));
  for (const [key,event,count] of [["forkWrites","pull_request",10],["ciEvents","workflow_run",3]]) {
    const {affected} = check.ruleFor(saved.findings.find(group => group.key === key));
    assert.equal(affected.length,count);
    for (const name of affected) {
      const bot = bots.find(b => b.name === name);
      const preview = setup.trigger(bot,event);
      const file = setup.generate(bot,"actions",{config:{DRY_RUN:"true"}});
      assert.ok(file.includes("\n" + preview + "\n"),name);
      if (event === "pull_request") {
        assert.equal(preview,`  pull_request_target:\n    types: [${bot.event_types.pull_request.join(", ")}]`);
        if (name === "contributor-milestones") {
          assert.match(preview,/types: \[closed\]/);
          assert.match(file,/if: github\.event\.pull_request\.merged == true/);
        }
      } else {
        assert.match(preview,/workflows: \["ci"\]\n    types: \[completed\]/);
      }
    }
  }
});

test("privileged actions use reviewed sources, isolated state and a named PR workflow", () => {
  for (const bot of bots) {
    const config = {DRY_RUN:"true",PROJECT_OWNER:"org",PROJECT_NUMBER:"2",CI_WORKFLOW_NAME:"Build and test"};
    const file = setup.generate(bot,"actions",{config});
    assert.match(file,/working-directory: .github\/repo-triage/);
    assert.match(file,/persist-credentials: false/);
    assert.doesNotMatch(file,/pull_request\.head|workflow_run\.head|download-artifact|actions\/cache@|: write\b|^\s+pull_request:/m);
    for (const step of file.matchAll(/- uses: ([^\n]+)/g)) assert.match(step[1],/@[a-f0-9]{40} # v/);
    if (bot.gh_events.includes("workflow_run")) {
      assert.match(file,/workflows: \["Build and test"\]/);
      assert.match(file,/CI_WORKFLOW_NAME: "Build and test"/);
      assert.match(file,/workflow_run.event == 'pull_request'/);
    }
  }
  const ci = bots.find(bot=>bot.name==="ci-failure-commenter");
  assert.throws(()=>setup.generate(ci,"actions",{config:{CI_WORKFLOW_NAME:ci.name}}));
  assert.throws(()=>setup.generate(ci,"actions",{config:{CI_WORKFLOW_NAME:"*"}}));
  const stale = bots.find(bot=>bot.name==="stale-bot");
  const yaml = setup.generate(stale,"actions");
  assert.match(yaml,/CLOSE_AFTER_DAYS: "0"/);
  assert.match(yaml,/EXEMPT_PRS: "true"/);
  assert.match(yaml,/MAX_ITEMS_PER_RUN: "10"/);
});

test("archives separate new workflows and inactive examples and include just the selected bot",async () => {
  const kit = require("../docs/kit.js");
  const make = name => ({"LICENSE":"permission","go.mod":"module demo","bots/other/main.go":"other",
    ["bots/"+name+"/main.go"]:"package main","shared/ghbot/ghbot.go":"package ghbot","secrets.txt":"outside"});
  for (const example of [false,true]) {
    const zip = kit.build(make("bot"),"bot","actions","name: demo\n",example);
    const bytes = Buffer.from(await zip.arrayBuffer());
    assert.equal(bytes.readUInt32LE(0),0x04034b50);
    assert.equal(bytes.readUInt32LE(bytes.length-22),0x06054b50);
    assert.ok(bytes.includes(".github/repo-triage/bots/bot/main.go"));
    assert.equal(bytes.includes(".github/workflows/bot.yml"),!example);
    assert.equal(bytes.includes(".github/repo-triage/examples/bot.yml"),example);
    assert.ok(!bytes.includes("secrets.txt")&&!bytes.includes("bots/other"));
  }
  assert.throws(()=>kit.build(make("bot"),"../bot","actions","name: test"));
});

test("changing a threshold recalculates scope separately from the per-run cap",async () => {
  const report=await check.scan("demo/team",mock([issue(1,{created_at:daysAgo(2)}),issue(2,{created_at:daysAgo(8)}),
    issue(3,{title:"[P2] Work",labels:[{name:"stale"}]}),issue(4,{title:"[P0] Urgent",labels:[{name:"Stale"}]})],[]),now);
  assert.deepEqual(report.findings[0].items.map(i=>i.number),[4,3]);
  const estimate = hours => check.impact(report,"issue-triage-reminder",{MAX_ITEMS_PER_RUN:"1",GRACE_HOURS:String(hours)});
  assert.match(estimate(24),/2 of 2 .*1 item per run/);
  assert.match(estimate(72),/1 of 2/);
  assert.match(estimate(200),/0 of 2/);
  assert.match(check.impact({...report,release:{tag:"v1",ahead:10}},"release-reminder",{THRESHOLD_COMMITS:"20"}),/No new reminder/);
  assert.match(check.impact({...report,release:{tag:"v1",ahead:10}},"release-reminder",{THRESHOLD_COMMITS:"10"}),/at or above/);
});

test("trials are manual, default to read-only and bind both jobs to one selection", () => {
  const supported = ["stale-bot","issue-triage-reminder","review-reminder","pr-aging-bot"];
  for (const bot of bots) {
    const trial = () => setup.trial(bot,"team/app",[17,9],90);
    if (!supported.includes(bot.name)) {
      assert.throws(trial);
      continue;
    }
    const yaml = trial();
    assert.match(yaml,/^on:\n  workflow_dispatch:\n    inputs:\n      apply:[\s\S]*?type: boolean\n        default: false/m);
    assert.doesNotMatch(yaml,/schedule:|actions\/cache|pull_request_target/);
    assert.match(yaml,/^permissions: \{\}$/m);
    const [preview,apply] = yaml.split("\n  apply:\n");
    assert.doesNotMatch(preview,/: write/);
    assert.match(preview,/DRY_RUN: "true"/);
    assert.match(preview,/github\.event\.repository\.default_branch/);
    assert.match(preview,/ref: \${{ github.sha }}/);
    assert.match(preview,/TRIAL_ITEMS: "team\/app#17,9"/);
    assert.match(preview,/MAX_ITEMS_PER_RUN: "2"/);
    assert.ok(preview.includes("working-directory: .github/repo-triage/trials/" + bot.name));
    assert.match(preview,/steps: &trial/);
    assert.match(apply,/needs: preview\n    if: inputs.apply/);
    assert.match(apply,/DRY_RUN: "false"/);
    assert.match(apply,/steps: \*trial/);
    assert.equal((apply.match(/: write/g)||[]).length,1);
    assert.ok(apply.includes((["stale-bot","issue-triage-reminder"].includes(bot.name) ? "issues" : "pull-requests") + ": write"));
    if (bot.name === "stale-bot") {
      assert.match(yaml,/CLOSE_AFTER_DAYS: "0"/);
      assert.match(yaml,/EXEMPT_PRS: "true"/);
    }
    const field = setup.trialFields[bot.name];
    if (field) assert.ok(yaml.includes(field+': "90"'));
  }
});

test("empty or ambiguous scope, bad timing and untrusted workflow values cannot produce a trial",()=>{
  const bot = bots.find(b=>b.name==="stale-bot");
  for (const values of [[],[3,3],[0],[-1],[0.5],["5"],[Number.MAX_SAFE_INTEGER+1],Array.from({length:11},(_,i)=>i+1)]) {
    assert.throws(()=>setup.trial(bot,"demo/repo",values,30));
  }
  for (const repo of ["demo/..","demo/repo#2","test/repo\nOTHER","demo/${{ github.token }}","-x/y"]) {
    assert.throws(()=>setup.trial(bot,repo,[1],30));
  }
  for (const delay of [0,366,-1,"1\nDRY_RUN=false"]) assert.throws(()=>setup.trial(bot,"demo/app",[1],delay));
  assert.throws(()=>require("../docs/kit.js").build({"bots/stale-bot/main.go":"package main"},"stale-bot","trial","on: push"));
});

test("preview changes with the delay and exports only eligible, selected items",async ()=>{
  const report = await check.scan("demo/team",mock([
    issue(3,{created_at:daysAgo(102),updated_at:daysAgo(100),title:"Link [x](file:demo) @someone"}),
    issue(4,{created_at:daysAgo(91),updated_at:daysAgo(45)}),
    issue(5,{created_at:daysAgo(366),updated_at:daysAgo(365)}),
    issue(6,{created_at:daysAgo(11)}),issue(7,{created_at:daysAgo(1)}),
  ],[]),now);
  const eligible = (key,delay)=>check.trialPreview(report,key,delay).rows.filter(r=>!r.skip).map(r=>r.item.number);
  assert.deepEqual(eligible("idle",30),[5,3,4]);
  assert.deepEqual(eligible("idle",90),[5,3]);
  assert.deepEqual(eligible("triage",48),[6]);
  assert.throws(()=>check.trialPreview(report,"idle",366));
  assert.throws(()=>check.trialPreview(report,"release",10));
  const preview = check.trialPreview(report,"idle",90);
  const plan = check.trialMarkdown({...report,private:true},"idle",preview,new Set([3,4,6]));
  assert.match(plan,/Private repository/);
  assert.match(plan,/\/issues\/3\)/);
  assert.match(plan,/over 90 days.*stay open/);
  assert.doesNotMatch(plan,/\/issues\/[456]\)|@someone|\[x\]\(file:demo\)/);
  assert.equal((plan.match(/- \[ \]/g)||[]).length,1);
});

test("review trials hold each failed or blocked PR once and link back to its build",()=>{
  const review = (number,hours)=>({kind:"pull",number,hours,title:"Review",detail:"Request"});
  const build = (number,pull)=>({kind:"actions/runs",number,pull,ciName:"CI",title:"Build",detail:"Result"});
  const report={repo:"demo/team",checked:daysAgo(1),findings:[
    {key:"reviews",items:[review(3,132),review(4,240),review(5,36),review(6,96)]},
    {key:"pullFailed",items:[build(77,3),build(78,3)]},
    {key:"blocked",items:[build(79,4),build(80,20)]},
  ]};
  const preview=check.trialPreview(report,"reviews",48);
  assert.deepEqual(preview.held.map(r=>r.build.number),[77,79]);
  assert.equal(check.url(report,preview.held[0].build),"https://github.com/demo/team/actions/runs/77");
  assert.deepEqual(preview.rows.map(r=>r.skip),["Check build first","Check build first","Too recent",""]);
  const plan=check.trialMarkdown(report,"reviews",preview,new Set([3,4,5,6]));
  assert.match(plan,/\/pull\/6\)/);
  assert.doesNotMatch(plan,/\/pull\/[345]\)/);
});

test("age label previews handle 7, 14 and 30 day boundaries and old saved reports",()=>{
  const findings=check.inspect([7,14,30].map(n=>pr(n,{created_at:daysAgo(n)})),[],now);
  const expected=["aging/ancient","aging/stale","aging/week"];
  assert.deepEqual(check.trialPreview({findings},"aging").rows.map(r=>r.action),expected);
  for (const item of findings.find(g=>g.key==="aging").items) delete item.hours;
  assert.deepEqual(check.trialPreview({findings},"aging").rows.map(r=>r.action),expected);
  const missing={findings:[{key:"reviews",items:[{number:1,detail:"Older record"}]}]};
  assert.equal(check.trialPreview(missing,"reviews",72).rows[0].skip,"Age unknown");
});

test("trial ZIPs carry the scope-aware code without replacing the scheduled workflow or state",async()=>{
  const kit=require("../docs/kit.js");
  const source=JSON.parse(readFileSync(require.resolve("../docs/source.js"),"utf8").split("const TRIAGE_SOURCE = ")[1].trim().slice(0,-1));
  for (const name of Object.keys(setup.trialFields)) {
    const bot=bots.find(b=>b.name===name);
    const yaml=setup.trial(bot,"owner/repo",[3],30);
    const zip=kit.build(source,name,"trial",yaml);
    const bytes=Buffer.from(await zip.arrayBuffer());
    const root=".github/repo-triage/trials/"+name+"/";
    assert.ok(bytes.includes(".github/workflows/trial-"+name+".yml"));
    assert.ok(bytes.includes(root+"bots/"+name+"/main.go"));
    assert.ok(bytes.includes(root+"shared/ghbot/trial.go"));
    assert.ok(bytes.includes(root+"go.mod"));
    assert.ok(!bytes.includes(".github/workflows/"+name+".yml"));
    assert.ok(!bytes.includes(".github/repo-triage/bots/"));
    assert.ok(bytes.includes('TRIAL_ITEMS: "owner/repo#3"'));
  }
});

test("the catalog, detail pages and sitemap cover exactly the same bots",()=>{
  const sitemap=readFileSync(require.resolve("../docs/sitemap.xml"),"utf8");
  const urls=[...sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)].map(match=>match[1]);
  const root="https://sanketpatel32.github.io/repo-triage/";
  assert.deepEqual(urls,[root,...bots.map(bot=>root+"bots/"+bot.name+".html")]);
  assert.equal(new Set(urls).size,urls.length);
  for (const bot of bots){
    const page=readFileSync(require.resolve("../docs/bots/"+bot.name+".html"),"utf8");
    assert.ok(page.includes('href="'+root+'bots/'+bot.name+'.html"'));
    assert.ok(page.includes('href="../index.html#setup/'+bot.name+'"'));
  }
});
