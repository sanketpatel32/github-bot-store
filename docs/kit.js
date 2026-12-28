// Copyright (c) 2026 Sanket Patel. MIT license.

// Small uncompressed ZIPs keep all setup files readable and reproducible.
// Source comes from the local generator's allowlist. No repository filenames,
// settings, event text or downloaded code are ever used as entry paths.
const Kit = (() => {
  const encoder = new TextEncoder();
  function crc32(bytes) {
    let crc = -1;
    for (const byte of bytes) {
      crc ^= byte;
      for (let i=0; i<8; i++) crc = (crc >>> 1) ^ (crc & 1 ? 0xedb88320 : 0);
    }
    return (~crc) >>> 0;
  }

  function zip(files) {
    const local = [], index = [];
    let offset = 0, size = 0;
    for (const [path, text] of Object.entries(files)) {
      const name = encoder.encode(path), data = encoder.encode(text);
      const header = new Uint8Array(30);
      const h = new DataView(header.buffer);
      h.setUint32(0,0x04034b50,true);
      h.setUint16(4,20,true);
      h.setUint16(6,0x0800,true);
      h.setUint16(12,33,true); // 1 Jan 1980, the earliest ZIP date
      h.setUint32(14,crc32(data),true);
      h.setUint32(18,data.length,true);
      h.setUint32(22,data.length,true);
      h.setUint16(26,name.length,true);
      local.push(header,name,data);
      const record = new Uint8Array(46);
      const entry = new DataView(record.buffer);
      entry.setUint32(0,0x02014b50,true);
      entry.setUint16(4,20,true);
      record.set(header.subarray(4),6);
      entry.setUint32(42,offset,true);
      index.push(record,name);
      offset += header.length + name.length + data.length;
      size += record.length + name.length;
    }
    const end = new DataView(new ArrayBuffer(22));
    const count = Object.keys(files).length;
    end.setUint32(0,0x06054b50,true);
    end.setUint16(8,count,true);
    end.setUint16(10,count,true);
    end.setUint32(12,size,true);
    end.setUint32(16,offset,true);
    return new Blob([...local,...index,end],{type:"application/zip"});
  }

  function build(source, bot, mode, output, updating = false) {
    if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(bot) || !source["bots/"+bot+"/main.go"]) throw new Error("Missing bot source.");
    // Extracting an update must not enable a second workflow.
    const folder = updating ? ".github/repo-triage/examples/" : ".github/workflows/";
    if (mode === "trial" && (!source["shared/ghbot/trial.go"] || !source["bots/"+bot+"/main.go"].includes(".SweepItems("))) {
      throw new Error("Trial source unavailable.");
    }
    const target = {actions:folder + bot + ".yml", trial:".github/workflows/trial-" + bot + ".yml",
      agent:bot + ".txt", binary:bot + ".sh", docker:"compose.yml"}[mode];
    if (!target || !output) throw new Error("Missing setup.");
    const dir = mode === "trial" ? ".github/repo-triage/trials/" + bot + "/" :
      mode === "actions" || mode === "agent" ? ".github/repo-triage/" : "";
    const files = {[target]:output};
    for (const [name,contents] of Object.entries(source)) {
      if (name === "LICENSE" || name === "go.mod" || name === "deploy/Dockerfile" && mode === "docker" ||
          /^(?:shared\/ghbot|bots\/[a-z0-9-]+)\/[a-z]+\.go$/.test(name) &&
          (name.startsWith("shared/") || name.startsWith("bots/"+bot+"/"))) files[dir+name] = contents;
    }
    return zip(files);
  }
  return {build};
})();
if (typeof module !== "undefined") module.exports = Kit;
