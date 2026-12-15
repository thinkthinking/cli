#!/usr/bin/env node
// Prepare a release commit's file changes:
//   - compute the next version from the latest v* tag and npm/package/package.json
//   - bump npm/package/package.json (and its optionalDependencies)
//   - prepend a CHANGELOG.md section generated from commits since the last tag
//
// Environment:
//   BUMP     patch | minor | major | auto (default: patch), used when package.json
//            still matches the latest tag. auto derives the bump from Conventional
//            Commits since the last tag: breaking -> major, feat -> minor, else patch,
//            and skips the release when there are no user-facing changelog entries.
//   VERSION  Optional explicit version without "v". Must be greater than the
//            latest tag.
//   DRY_RUN  Set to 1 to print the planned changes without writing files.
//
// A manually raised version in npm/package/package.json (higher than the latest
// tag) is respected as-is, which keeps large version jumps explicit.
// When GITHUB_OUTPUT is set, writes version, tag, previous_tag and released outputs.

import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const PKG_PATH = path.join(ROOT, "npm", "package", "package.json");
const CHANGELOG_PATH = path.join(ROOT, "CHANGELOG.md");
const DRY_RUN = process.env.DRY_RUN === "1" || process.argv.includes("--dry-run");

const SEMVER_RE = /^(\d+)\.(\d+)\.(\d+)$/;
const BUMP_TYPES = new Set(["patch", "minor", "major"]);
// Commit types that do not belong in user-facing changelog entries.
const SKIP_TYPES = new Set(["chore", "docs", "test", "tests", "ci", "build", "style"]);

function fail(message) {
  console.error(`[prepare-release] ${message}`);
  process.exit(1);
}

function git(args) {
  return execFileSync("git", args, { cwd: ROOT, encoding: "utf8" }).trim();
}

function parseSemver(value) {
  const match = SEMVER_RE.exec(String(value).replace(/^v/, "").trim());
  if (!match) return null;
  return { major: Number(match[1]), minor: Number(match[2]), patch: Number(match[3]) };
}

function formatSemver(v) {
  return `${v.major}.${v.minor}.${v.patch}`;
}

function compareSemver(a, b) {
  return a.major - b.major || a.minor - b.minor || a.patch - b.patch;
}

function bumpVersion(v, type) {
  if (type === "major") return { major: v.major + 1, minor: 0, patch: 0 };
  if (type === "minor") return { major: v.major, minor: v.minor + 1, patch: 0 };
  return { major: v.major, minor: v.minor, patch: v.patch + 1 };
}

function latestTag() {
  // Only tags reachable from HEAD count: a concurrent release run may create a
  // newer tag after this commit was checked out, and that tag is not our base.
  const tags = git(["tag", "--list", "v*", "--merged", "HEAD"])
    .split("\n")
    .map((t) => t.trim())
    .filter(Boolean)
    .map((tag) => ({ tag, version: parseSemver(tag) }))
    .filter((item) => item.version);
  if (tags.length === 0) return null;
  tags.sort((a, b) => compareSemver(b.version, a.version));
  return tags[0];
}

function capitalize(text) {
  return text ? text[0].toUpperCase() + text.slice(1) : text;
}

function collectChangelogEntries(previousTag) {
  const range = previousTag ? `${previousTag}..HEAD` : "HEAD";
  const raw = execFileSync(
    "git",
    ["log", range, "--no-merges", "--reverse", "--format=%H%x1f%s%x1f%b%x1e"],
    { cwd: ROOT, encoding: "utf8" }
  );

  const entries = [];
  const seen = new Set();
  const add = (line) => {
    if (!seen.has(line)) {
      seen.add(line);
      entries.push(line);
    }
  };

  for (const record of raw.split("\x1e")) {
    const trimmed = record.replace(/^\n+/, "");
    if (!trimmed.trim()) continue;
    const [hash, subject, body = ""] = trimmed.split("\x1f");
    if (!subject) continue;
    void hash;

    const conventional = /^([a-zA-Z]+)(?:\(([^)]+)\))?(!)?:\s*(.+)$/.exec(subject.trim());
    let type = "";
    let scope = "";
    let breaking = false;
    let text = subject.trim();

    if (conventional) {
      type = conventional[1].toLowerCase();
      scope = conventional[2] || "";
      breaking = Boolean(conventional[3]);
      text = conventional[4].trim();
      if (SKIP_TYPES.has(type)) continue;
    }

    const breakingBody = /BREAKING[ -]CHANGE:\s*([\s\S]*)/i.exec(body)?.[1]?.trim();
    if (breakingBody) breaking = true;

    const scopePrefix = scope ? `**${scope}:** ` : "";
    add(`- ${scopePrefix}${capitalize(text)}`);

    if (breaking) {
      const note = breakingBody || text;
      add(`- **Breaking:** ${capitalize(note.split("\n")[0].trim())}`);
    }
  }

  return entries;
}

function detectBump(previousTag) {
  const range = previousTag ? `${previousTag}..HEAD` : "HEAD";
  const raw = execFileSync("git", ["log", range, "--no-merges", "--format=%s%x1f%b%x1e"], {
    cwd: ROOT,
    encoding: "utf8",
  });
  let detected = "patch";
  for (const record of raw.split("\x1e")) {
    const trimmed = record.replace(/^\n+/, "");
    if (!trimmed.trim()) continue;
    const [subject, body = ""] = trimmed.split("\x1f");
    if (!subject) continue;
    const conventional = /^([a-zA-Z]+)(?:\(([^)]+)\))?(!)?:\s*(.+)$/.exec(subject.trim());
    if ((conventional && conventional[3]) || /BREAKING[ -]CHANGE:/i.test(body)) return "major";
    if (conventional && conventional[1].toLowerCase() === "feat") detected = "minor";
  }
  return detected;
}

function updateChangelog(version, entries) {
  const date = new Date().toISOString().slice(0, 10);
  const bullets = entries.length > 0 ? entries : ["- No user-facing changes."];
  const section = `## ${version} · ${date}\n\n${bullets.join("\n")}\n`;

  let changelog = fs.existsSync(CHANGELOG_PATH)
    ? fs.readFileSync(CHANGELOG_PATH, "utf8")
    : "# Changelog\n";

  if (new RegExp(`^## ${version.replace(/\./g, "\\.")} ·`, "m").test(changelog)) {
    fail(`CHANGELOG.md already contains a section for ${version}`);
  }

  if (/^# Changelog\s*$/m.test(changelog)) {
    changelog = changelog.replace(/^# Changelog[ \t]*\n+/, `# Changelog\n\n${section}\n`);
  } else {
    changelog = `# Changelog\n\n${section}\n${changelog}`;
  }
  if (!changelog.endsWith("\n")) changelog += "\n";
  return changelog;
}

function main() {
  const pkg = JSON.parse(fs.readFileSync(PKG_PATH, "utf8"));
  const pkgVersion = parseSemver(pkg.version);
  if (!pkgVersion) fail(`npm/package/package.json has invalid version: ${pkg.version}`);

  const latest = latestTag();
  const previousTag = latest?.tag || "";
  const baseVersion = latest?.version || null;
  const bump = (process.env.BUMP || "patch").trim().toLowerCase();
  if (!BUMP_TYPES.has(bump) && bump !== "auto") {
    fail(`invalid BUMP="${bump}" (use patch, minor, major or auto)`);
  }

  const explicit = (process.env.VERSION || "").trim().replace(/^v/, "");
  const entries = collectChangelogEntries(previousTag);
  // Automatic releases on pushes to master skip docs/CI-only changes; manual
  // releases and manually raised package versions still release as requested.
  if (
    bump === "auto" &&
    !explicit &&
    baseVersion &&
    compareSemver(pkgVersion, baseVersion) === 0 &&
    entries.length === 0
  ) {
    console.log(`[prepare-release] no user-facing changes since ${previousTag}; skipping release`);
    if (process.env.GITHUB_OUTPUT) {
      fs.appendFileSync(
        process.env.GITHUB_OUTPUT,
        `released=false\nprevious_tag=${previousTag}\n`,
        "utf8"
      );
    }
    return;
  }

  let next;

  if (explicit) {
    next = parseSemver(explicit);
    if (!next) fail(`invalid VERSION="${process.env.VERSION}" (expected X.Y.Z)`);
  } else if (!baseVersion) {
    // First release: use the version already in package.json.
    next = pkgVersion;
  } else {
    const cmp = compareSemver(pkgVersion, baseVersion);
    if (cmp < 0) {
      fail(
        `package.json version ${formatSemver(pkgVersion)} is behind the latest tag ${previousTag}; ` +
          "keep them in sync before releasing"
      );
    }
    if (cmp > 0) {
      // The version was advanced manually (for example a major bump).
      next = pkgVersion;
    } else {
      const bumpType = bump === "auto" ? detectBump(previousTag) : bump;
      if (bumpType !== bump) console.log(`[prepare-release] auto bump: ${bumpType}`);
      next = bumpVersion(baseVersion, bumpType);
    }
  }

  const nextText = formatSemver(next);
  const tag = `v${nextText}`;

  if (baseVersion && compareSemver(next, baseVersion) <= 0) {
    fail(`next version ${nextText} must be greater than latest tag ${previousTag}`);
  }
  if (git(["tag", "--list", tag])) {
    // A dry run on an older commit may see a tag created by a concurrent release
    // run on a later commit; only tags reachable from HEAD block a dry run.
    const reachable = git(["tag", "--list", tag, "--merged", "HEAD"]);
    if (!DRY_RUN || reachable) fail(`tag ${tag} already exists`);
  }

  const changelog = updateChangelog(nextText, entries);

  pkg.version = nextText;
  if (pkg.optionalDependencies) {
    for (const name of Object.keys(pkg.optionalDependencies)) {
      pkg.optionalDependencies[name] = nextText;
    }
  }

  if (DRY_RUN) {
    console.log(`[prepare-release] dry run: ${previousTag || "(none)"} -> ${tag}`);
    console.log(`[prepare-release] would update npm/package/package.json to ${nextText}`);
    console.log("\n" + changelog.split("\n").slice(0, 40).join("\n"));
  } else {
    fs.writeFileSync(PKG_PATH, JSON.stringify(pkg, null, 2) + "\n", "utf8");
    fs.writeFileSync(CHANGELOG_PATH, changelog, "utf8");
  }

  if (process.env.GITHUB_OUTPUT) {
    fs.appendFileSync(
      process.env.GITHUB_OUTPUT,
      `version=${nextText}\ntag=${tag}\nprevious_tag=${previousTag}\nreleased=true\n`,
      "utf8"
    );
  }
  console.log(`[prepare-release] prepared ${tag} (previous: ${previousTag || "none"})`);
}

main();