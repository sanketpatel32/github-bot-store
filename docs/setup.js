// Copyright (c) 2026 Sanket Patel. MIT license.

// Configuration lives in one place for the live preview, clipboard and downloads.
const Setup = (() => {
  const schedules = {
    "17 * * * *": "Hourly at :17", "17 */6 * * *": "Every 6 hours", "17 3,15 * * *": "Every 12 hours",
    "17 3 * * *": "Daily at 03:17", "17 3 * * 1": "Mondays at 03:17",
  };
  const fields = {
    "default-branch-ci-watchdog": { CI_WORKFLOW: ["Workflow filename or ID", "ci.yml"] },
    "project-board-sync": { PROJECT_OWNER: ["Project owner", ""], PROJECT_NUMBER: ["Project number", "", 2147483647] },
    "stale-bot": { STALE_DAYS: ["Inactive days", "30", 365], CLOSE_AFTER_DAYS: ["Days to close (0 keeps open)", "0", 90],
      EXEMPT_PRS: ["Apply to", "true", ["true","false"]],
      EXEMPT_LABELS: ["Exempt labels, comma-separated", "pinned,critical,urgent,P0,P1,P2"],
      EXEMPT_TITLE_PREFIXES: ["Exempt title prefixes", "[P0],[P1],[P2]"] },
    "issue-triage-reminder": { GRACE_HOURS: ["Hours before triage", "24", 8760] },
    "review-reminder": { REMIND_AFTER_HOURS: ["Hours before reminder", "24", 8760] },
    "discussion-triage-bot": { GRACE_DAYS: ["Days without a reply", "3", 365] },
    "release-reminder": { THRESHOLD_COMMITS: ["Unreleased commits", "20", 1000000] },
    "docs-link-checker": { BRANCH: ["Documentation branch", "main"] },
    "flaky-test-tracker": { FLAKE_THRESHOLD: ["Failures followed by a pass", "3", 10000] },
    "pr-template-checker": { REQUIRED_SECTIONS: ["Required headings, comma-separated", "summary,testing"] },
    "changelog-checker": { CHANGELOG_FILE: ["Changelog path", "CHANGELOG.md"], SKIP_LABEL: ["Skip label", "skip-changelog"] },
    "license-header-checker": { HEADER_TEXT: ["Required header text", "copyright"] },
    "auto-merger": { MERGE_METHOD: ["Merge method", "squash", ["squash", "merge", "rebase"]] },
    "pr-size-labeler": { SIZE_TIER_MAX: ["Line counts where S, M, L and XL begin", "20,100,300,800"] },
  };
  for (const name of ["flaky-test-tracker","auto-merger","ci-failure-commenter"]) {
    fields[name] = {CI_WORKFLOW_NAME: ["Exact PR workflow name", "ci"], ...fields[name]};
  }
  for (const name of ["stale-bot","pr-aging-bot","review-reminder","issue-triage-reminder"]) {
    fields[name] = {...fields[name], MAX_ITEMS_PER_RUN:["Max items per run","10",1000]};
  }
  function validate(key, value, constraint) {
    if (key === "CLOSE_AFTER_DAYS") return /^(?:0|[1-9]\d?)$/.test(value) && Number(value) <= 90 ? "" : "Use 0 for warnings only, or enter up to 90 days.";
    if (Array.isArray(constraint)) return constraint.includes(value) ? "" : "Choose a listed value.";
    if (constraint) return /^[1-9]\d*$/.test(value) && Number(value) <= constraint ? "" : `Enter a whole number between 1 and ${constraint}.`;
    if (key === "CI_WORKFLOW_NAME") return /^[a-z0-9_][a-z0-9_ ./:-]{0,99}$/i.test(value) ?
      "" : "Use the exact workflow name, without wildcards, quotes or expressions.";
    if (key === "CI_WORKFLOW") return /^(?:[\w.-]+\.ya?ml|[1-9]\d*)$/.test(value) ? "" : "Enter a filename like ci.yml or a numeric ID.";
    if (key === "PROJECT_OWNER") return /^[a-z\d](?:[a-z\d-]{0,37}[a-z\d])?$/i.test(value) ? "" : "Enter the project owner’s GitHub login.";
    if (key === "SIZE_TIER_MAX") {
      const bounds = value.split(",").map(Number);
      return /^\d+,\d+,\d+,\d+$/.test(value) && bounds.every((n,i) => Number.isSafeInteger(n) && n > (bounds[i-1] || 0))
        ? "" : "Use four increasing positive numbers, such as 20,100,300,800.";
    }
    // Values are rendered in a shell command, Compose and Actions. In particular
    // GitHub expands expressions even inside quoted YAML strings.
    if (key === "EXEMPT_TITLE_PREFIXES" && value === "") return "";
    if (!/^[a-zA-Z0-9_./ ,:+\[\]-]{1,160}$/.test(value) || !value.trim()) return "Use letters, numbers, spaces, commas or . / _ : + -";
    if (key === "BRANCH" && /[ ,:]|\.\./.test(value)) return "Enter a branch name such as main or release/2.x.";
    return "";
  }

  // The finding shows just the affected trigger. Keep it identical to the full setup.
  function trigger(bot, event, config = {}, schedule = bot.schedule) {
    if (event === "schedule") return `  schedule:\n    - cron: "${schedule}"\n  workflow_dispatch: {}`;
    if (event === "workflow_run") {
      const name = config.CI_WORKFLOW_NAME ?? fields[bot.name].CI_WORKFLOW_NAME[1];
      return `  workflow_run:\n    workflows: [${JSON.stringify(name)}]\n    types: [completed]`;
    }
    const types = bot.event_types?.[event];
    const key = event === "pull_request" ? "pull_request_target" : event;
    return types ? `  ${key}:\n    types: [${types.join(", ")}]` : `  ${key}: {}`;
  }

  function workflow(bot, config, schedule) {
    const events = bot.gh_events.map(event => trigger(bot,event,config,schedule));
    const dry = config.DRY_RUN === "true";
    const permissions = Object.entries(bot.actions_perms).map(([key, level]) => `  ${key}: ${dry ? "read" : level}`);
    const state = {"stale-bot":"stale-state.json","flaky-test-tracker":"flaky-state.json"}[bot.name];
    const lines = [`name: ${bot.name}`, "on:", ...events, "", "permissions:", ...permissions, ""];
    if (state || bot.schedule) lines.push("concurrency:", '  group: "${{ github.workflow }}"', "");
    lines.push("jobs:", "  run:");
    if (bot.name === "flaky-test-tracker" && !dry) lines.push("    cache-mode: write");
    if (bot.gh_events.includes("workflow_run")) lines.push("    if: github.event_name != 'workflow_run' || github.event.workflow_run.event == 'pull_request'");
    if (bot.event_types?.pull_request?.length === 1 && bot.event_types.pull_request[0] === "closed") {
      lines.push("    if: github.event.pull_request.merged == true");
    }
    lines.push("    runs-on: ubuntu-latest", "    timeout-minutes: 15", "    steps:", ...steps(bot,config,state));
    return lines.join("\n") + "\n";
  }

  function steps(bot, config, state) {
    const token = bot.name === "project-board-sync" ? "secrets.GH_PAT" : "github.token";
    const dry = config.DRY_RUN === "true";
    const trial = !!config.TRIAL_ITEMS;
    const root = trial ? `.github/repo-triage/trials/${bot.name}` : ".github/repo-triage";
    const lines = [
      "      # Run only the reviewed bot source from your default branch.",
      "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1",
      "        with:", trial ? "          ref: ${{ github.sha }}" : "          ref: ${{ github.event.repository.default_branch }}",
      "          persist-credentials: false", "          sparse-checkout: " + root,
      "      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0", "        with:", '          go-version: "1.26"', "          cache: false"];
    if (state) lines.push(`      - uses: actions/cache${dry ? "/restore" : ""}@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0`,
      "        with:", `          path: .github/repo-triage/${state}`,
      `          key: ${bot.name}-\${{ github.run_id }}-\${{ github.run_attempt }}`, `          restore-keys: ${bot.name}-`);
    const run = "go run ./bots/" + bot.name;
    if (trial) lines.push("      - run: |", '          : "${TRIAL_ITEMS:?Select at least one item}"', "          " + run);
    else lines.push("      - run: " + run);
    lines.push("        working-directory: " + root,
      "        env:", '          GOWORK: "off"', `          GITHUB_TOKEN: \${{ ${token} }}`);
    if (bot.type === "cron") lines.push("          REPO: ${{ github.repository }}");
    for (const [key,value] of Object.entries(config)) lines.push(`          ${key}: ${JSON.stringify(value)}`);
    return lines;
  }

  // The trial archive has its own source, no schedule and no access to stale
  // timers. Both jobs run the same commit with different token permissions.
  const trialFields = {
    "stale-bot":"STALE_DAYS", "issue-triage-reminder":"GRACE_HOURS",
    "review-reminder":"REMIND_AFTER_HOURS", "pr-aging-bot":null,
  };
  function trial(bot, repo, numbers, delay) {
    if (!Object.hasOwn(trialFields,bot.name) || typeof repo !== "string" ||
        !/^[a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?\/[a-z0-9_.-]{1,100}$/i.test(repo) || /\/\.{1,2}$/.test(repo) ||
        !Array.isArray(numbers) || !numbers.length || numbers.length > 10 || new Set(numbers).size !== numbers.length ||
        !numbers.every(n => Number.isSafeInteger(n) && n > 0)) throw new Error("Invalid trial selection");
    const config = {TRIAL_ITEMS:repo + "#" + numbers.join(","), MAX_ITEMS_PER_RUN:String(numbers.length)};
    const key = trialFields[bot.name];
    if (key) {
      if (validate(key,String(delay),fields[bot.name][key][2])) throw new Error("Invalid trial delay");
      config[key] = String(delay);
    }
    if (bot.name === "stale-bot") Object.assign(config,{
      EXEMPT_PRS:"true", EXEMPT_ASSIGNED:"true", EXEMPT_MILESTONE:"true", EXEMPT_BOTS:"true",
      EXEMPT_LABELS:fields[bot.name].EXEMPT_LABELS[1], EXEMPT_TITLE_PREFIXES:fields[bot.name].EXEMPT_TITLE_PREFIXES[1],
      CLOSE_AFTER_DAYS:"0",
    });
    const permission = bot.name === "stale-bot" || bot.name === "issue-triage-reminder" ? "issues" : "pull-requests";
    const job = dry => [
      "    runs-on: ubuntu-latest", "    timeout-minutes: 15", "    permissions:", "      contents: read",
      `      ${permission}: ${dry ? "read" : "write"}`, "    env:", `      DRY_RUN: "${dry}"`,
    ];
    return [
      "name: trial-" + bot.name, "on:", "  workflow_dispatch:", "    inputs:", "      apply:",
      '        description: "Apply changes to the selected items after preview"', "        type: boolean", "        default: false",
      "", "permissions: {}", "concurrency:", '  group: "${{ github.workflow }}"', "",
      "jobs:", "  preview:", "    if: github.ref == format('refs/heads/{0}', github.event.repository.default_branch)",
      ...job(true), "    steps: &trial", ...steps(bot,config),
      "", "  apply:", "    needs: preview", "    if: inputs.apply", ...job(false), "    steps: *trial", "",
    ].join("\n");
  }

  function generate(bot, mode, {config = {}, schedule = bot.schedule, repo = "owner/repo"} = {}) {
    const schema = fields[bot.name] || {};
    const values = {};
    for (const [key,[,def,range]] of Object.entries(schema)) {
      const value = config[key] ?? def;
      if (validate(key,value,range) || key === "CI_WORKFLOW_NAME" && value.toLowerCase() === bot.name) throw new Error("Invalid " + key);
      values[key] = value;
    }
    if (bot.schedule && !Object.hasOwn(schedules,schedule)) throw new Error("Unknown schedule");
    if (config.DRY_RUN === "true") values.DRY_RUN = "true";
    if (bot.name === "stale-bot") Object.assign(values, {EXEMPT_ASSIGNED:"true", EXEMPT_MILESTONE:"true", EXEMPT_BOTS:"true"});
    if (mode === "actions" || mode === "agent") {
      const yaml = workflow(bot,values,schedule);
      if (mode === "actions") return yaml;
      return [
        `Check the current repository for ${bot.name}. Review .github/workflows/ before adding or replacing a job.`,
        "Use the reviewed .github/repo-triage sources from the setup ZIP. Keep existing schedules and exemptions when updating a job.",
        "Do not check out PR code in a privileged workflow. Use secret references only. Show the diff and validation results without pushing or running a workflow.","",yaml,
      ].join("\n");
    }

    if (!/^[a-z0-9-]+\/[a-z0-9_.-]+$/i.test(repo) || /\/\.{1,2}$/.test(repo)) throw new Error("Invalid repository");
    const cron = bot.type === "cron";
    const target = { [cron ? "REPO" : "ALLOWED_REPOS"]: repo, ...values };
    if (mode === "docker") {
      return [
        "services:", `  ${bot.name}:`, "    build:", "      context: .", "      dockerfile: deploy/Dockerfile",
        `      args: { BOT: ${bot.name} }`, "    environment:", "      GITHUB_TOKEN: ${GITHUB_TOKEN:?Set GITHUB_TOKEN}",
        ...(!cron ? ["      WEBHOOK_SECRET: ${WEBHOOK_SECRET:?Set WEBHOOK_SECRET}"] : []),
        ...Object.entries(target).map(([key,value]) => `      ${key}: ${JSON.stringify(value)}`),
        `      PORT: "${bot.port}"`, "      SPOOL_DIR: /data/spool", "    working_dir: /data",
        "    volumes:", "      - bot-data:/data", "    ports:", `      - "127.0.0.1:${bot.port}:${bot.port}"`,
        "    restart: unless-stopped", "volumes:", "  bot-data:", "",
      ].join("\n");
    }
    return ["#!/bin/sh", "set -eu",'cd "$(dirname "$0")"', "export GOWORK=off",
      `go build -o ${bot.name} ./bots/${bot.name}`, "", "export GITHUB_TOKEN_FILE=/run/secrets/github_token",
      'export BIND_ADDR="127.0.0.1"',
      ...(!cron ? ["export WEBHOOK_SECRET_FILE=/run/secrets/webhook_secret", "export SPOOL_DIR=./spool"] : []),
      ...Object.entries(target).map(([key, value]) => `export ${key}='${value}'`),
      `exec ./${bot.name}`, ""].join("\n");
  }
  return { schedules, fields, generate, trigger, validate, trial, trialFields };
})();

if (typeof module !== "undefined") module.exports = Setup;
