// Read-only entry point. The standalone download in docs/ includes the same
// rules. Authentication stays with the user's local GitHub CLI.
import { execFile } from "node:child_process";
import { readFile, writeFile, stat } from "node:fs/promises";
import { parseArgs, promisify } from "node:util";
import triage from "../docs/check.js";

const run = promisify(execFile);
const usage = `Usage: node check-repo.mjs [owner/repo] [--gh] [--full] [--workflows]
                          [--save report.json] [--compare previous.json]

Omit the repo to read the GitHub origin of the current checkout.
  --gh          Use your signed-in GitHub CLI for private repos or higher limits
  --full        Read up to 10,000 open threads, 1,000 pushes and 100 review timelines
  --workflows   Check up to 12 workflow files on the default branch (100 with --full)
  --save        Save a JSON report without overwriting an existing file
  --compare     Show changes against a previous report for the same repo

Writes Markdown to stdout. Exit 0 on success, 1 on error and 2 on incomplete reads.
No GitHub writes. The report includes titles. Review it before sharing.`;

async function origin() {
  try {
    const {stdout} = await run("git", ["remote","get-url","origin"], {timeout:5000,windowsHide:true});
    const name = stdout.trim().replace(/^(?:git@github\.com:|ssh:\/\/git@github\.com\/)/i,"").replace(/^https:\/\/github\.com\//i,"");
    return triage.repository(name);
  } catch {
    throw new Error("No GitHub origin found. Pass owner/repo explicitly.");
  }
}

async function authenticatedRead(path) {
  try {
    const {stdout} = await run("gh", ["api","--hostname","github.com","--method","GET",path],
      {maxBuffer:32 * 1024 * 1024,timeout:30000,windowsHide:true});
    return JSON.parse(stdout);
  } catch (err) {
    if (err.code === "ENOENT") throw new Error("Install the GitHub CLI to use --gh.");
    const status = Number(/HTTP (\d{3})/.exec(err.stderr || "")?.[1]);
    const limited = status === 429 || /rate limit/i.test(err.stderr || "");
    throw Object.assign(new Error(limited ? "GitHub CLI request limit reached. Retry later." :
      "GitHub CLI could not read this resource" + (status ? " (HTTP " + status + ")" : "") +
      ". Check gh auth status and repository access."), {status,limited});
  }
}

async function main() {
  const {positionals,values} = parseArgs({
    allowPositionals:true, options:{
      gh:{type:"boolean"}, full:{type:"boolean"}, workflows:{type:"boolean"},
      save:{type:"string"}, compare:{type:"string"}, help:{type:"boolean",short:"h"},
    }
  });
  if (values.help || positionals.length > 1) {
    console.log(usage);
    if (!values.help) process.exitCode = 1;
    return;
  }
  const repo = positionals[0] ? triage.repository(positionals[0]) : await origin();
  let previous;
  if (values.compare) {
    if ((await stat(values.compare)).size > 32 * 1024 * 1024) throw new Error("Previous report exceeds 32 MB.");
    try { previous = triage.validate(JSON.parse(await readFile(values.compare,"utf8"))); }
    catch { throw new Error("Choose a valid JSON report for --compare."); }
    if (repo.toLowerCase() !== previous.repo.toLowerCase()) throw new Error("Choose a previous report for the same repository.");
  }
  if (values.save) {
    try { await stat(values.save); throw Object.assign(new Error(),{code:"EEXIST"}); }
    catch (err) { if (err.code !== "ENOENT") throw err; }
  }
  const read = values.gh ? authenticatedRead : path => triage.publicRead(path,AbortSignal.timeout(30000));
  if (process.stderr.isTTY && values.full) values.onProgress = status => console.error(status);
  const report = await triage.scan(repo,read,Date.now(),values);
  if (values.save) await writeFile(values.save,JSON.stringify(report,null,2)+"\n",{flag:"wx",mode:0o600});
  process.stdout.write(triage.markdown(report,previous));
  if (report.coverage.partial) process.exitCode = 2;
}

try { await main(); }
catch (err) {
  console.error(err.code === "EEXIST" ? "Report already exists. Choose another filename." : err.message);
  process.exitCode = 1;
}
