# Brain on wikai — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `<brain>` runs on wikai with no regression against its Python and sh scripts, in the Mac sessions and in the sbx VM; the scripts are deleted after the validation and one real scheduled run.

**Architecture:** One fix in wikai (`--pages` keeps commas), released as v0.2.2. In `<brain>`: a `wikai.yaml` built from the acceptance config, skeletons in the option A markers, hooks and procedures that call wikai, wikai installed in the VM. In the `brain` plugin of `<marketplace>`: the ingest skill calls `wikai check`. Parity scripts compare the old and the new tool on the same inputs before any agent run. The scripts stay in `<brain>` until the real run passes; a last PR deletes them.

**Tech Stack:** Go (wikai), YAML, sh, Claude Code hooks, Docker Sandboxes (`sbx`).

**Spec:** `docs/superpowers/specs/2026-11-25-wikai-core-design.md` (project 3, "Known differences"). Human goal, 2026-11-29: "migration de brain sur wikai complète, aucune régression vs ancien système, cleanup des anciens scripts une fois validation complète et test réel ok". Human decision: skeletons use option A (`{{date}}`, `{{title}}`, `{{summary}}`, `{{slug}}`).

## Global Constraints

- The wikai repository is public: no real home path, person, client or employer name in a tracked file of wikai. Write `<brain>`, `<marketplace>`.
- `<brain>` writes French; wikai CLI messages stay English.
- `<brain>` rule 11: `CLAUDE.md`, `AGENTS.md`, `.claude/`, `sbxenv.yaml`, `.gitattributes`, `.gitignore` belong to the human. Every change to them goes through a PR that the human merges.
- No merge, tag or push to a shared branch without the human's go. Work on branches: `fix/manifest-pages-commas` (wikai), `chore/wikai` then `chore/remove-python-scripts` (`<brain>`), `brain/wikai-check` (`<marketplace>`).
- Agent runs during the tests use throwaway clones whose `origin` cannot push to GitHub.
- Parity scripts and logs live in the git-ignored workspace `.superpowers/sdd/2026-11-29-brain-wikai/`, never in `<brain>`.
- wikai version in `<brain>`: v0.2.2, pinned in `sbxenv.yaml`.

## Review Focus

1. A `--summary` that holds `"` or `:` lands in `summary: "{{summary}}"`: the page must stay valid YAML, or `wikai check` must report it (Task 5 test).
2. `AGENTS.md` is a symlink to `CLAUDE.md`: an Edit on either name is refused by the hook (Task 4 table).
3. A path with spaces, accents (NFC and NFD) or `×` in `10-raw/`: the hook and `guard commit` treat it as `protect_raw.py` and `guard.sh` do (Tasks 4 and 6 tables).
4. wikai missing in the VM: the pre-commit hook must refuse the commit, not let it through (Task 8).
5. A `--pages` value with a comma, and a page name with an apostrophe: one manifest item each (Task 1 test).
6. The ingest commit: an inbox file already committed, then its frontmatter edited and the file moved to `10-raw/` in one commit. git may see a rename; `wikai` diffs with `--no-renames` (`internal/gitx/gitx.go:85`), so it must read delete + add and allow it (Tasks 5, 6, 10).

---

### Task 1: wikai — `--pages` keeps commas (v0.2.2)

**Files:**
- Modify: `internal/cli/manifest.go:125`
- Test: `internal/cli/manifest_test.go`
- Modify: `docs/superpowers/specs/2026-11-25-wikai-core-design.md` (`wikai manifest` heading: `[--pages P]...`), `README.md` (`wikai manifest` line if it names the syntax)

**Interfaces:**
- Produces: `wikai manifest append <note> --status S [--pages P]... [--note T]`; each `--pages` value is one item, commas included.

- [ ] **Step 1: Write the failing test** `TestManifestAppendKeepsCommasInPageNames`: append with `--pages "Résumé - A, B" --pages "L'outil"`; assert the record holds `"pages":["Résumé - A, B","L'outil"]`.
- [ ] **Step 2: Run** `go test ./internal/cli -run TestManifestAppendKeepsCommasInPageNames`. Expected: FAIL, pages `["Résumé - A"," B","L'outil"]`.
- [ ] **Step 3: Implement** `StringArrayVar` in place of `StringSliceVar`; help text `page written from the note, repeat the flag for each page`. Update the existing tests that pass `--pages A,B` to two flags.
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `fix: manifest --pages keeps a comma inside a page name`. Open the PR; `/code-review`; the human merges and tags v0.2.2; check the release assets and `brew upgrade --cask wikai` → `wikai --version` = `v0.2.2`.

### Task 2: `<brain>` — `wikai.yaml`

**Files:**
- Create: `<brain>/wikai.yaml` from `~/.config/wikai-acceptance/brain.yaml` (gives `OK: 140 pages` on main 2ebe98d), with these changes:
  - `protected`: `CLAUDE.md`, `AGENTS.md`, `10-raw/AGENTS.md`, `.claude`, `.mcp.json`, `sbxenv.yaml`, `.gitattributes`, `.gitignore`, `_meta`, `90-templates`, `95-bases` (see Decision D1), `10-raw/zotero`, `wikai.yaml`.
  - `types.wiki.kinds` adds `comparison: { folder: 20-wiki/concepts, skeleton: wiki-comparaison, name: "{title}", set: { kind: comparison } }` and `answer: { folder: 20-wiki/reponses, skeleton: wiki-reponse, name: "{title}", set: { kind: answer } }`.
  - `types.veille.kinds`: `veille: { folder: 40-veille, skeleton: veille, name: "{title}" }`.
  - `index.groups` adds `20-wiki/entites: "Entités (`20-wiki/entites/`)"` and `20-wiki/reponses: "Réponses classées (`20-wiki/reponses/`)"`, the headings of `index.md` today.

**Interfaces:**
- Produces: the config every later task reads. Kinds: `concept`, `comparison`, `summary`, `entity`, `answer`, `veille`.

- [ ] **Step 1:** In a throwaway clone of `<brain>`, write the file. Run `wikai check`. Expected: `OK: 140 pages` (or the page count of `health_check.py` at that commit), exit 0.
- [ ] **Step 2:** `wikai new page concept "Zz test" --summary "x"` in the clone. Expected: `20-wiki/concepts/Zz test.md` created, its index line placed in the "Concepts et comparaisons" group at the place the existing order gives. If the order differs, set `index.sort` to match and repeat.
- [ ] **Step 3:** Same for `entity`, `answer`, `summary`, `comparison`, `veille`. Expected: each file in its folder; `veille` adds no index line.
- [ ] **Step 4 — log and index format:** regenerate the last `ingest` entry of `log.md` (2026-11-26) with `wikai new log ingest …` in the clone and diff it with the original, blank lines included; diff one `new page` index line with an existing line. Expected: identical. The diff also fixes whether `--created` takes a page name or a path: Task 7 writes that form. An annotation such as `(lien vers [[X]])` cannot pass through `--modified`: the procedure sends it to `--note`.

### Task 3: `<brain>` — skeletons in option A

**Files:**
- Modify: `<brain>/_meta/skeletons/*.md`

Mapping, nothing else changes:
- `{{AAAA-MM-JJ}}` → `{{date}}` (14 places).
- `"{{une phrase, 200 caractères au plus}}"` and `"{{la question, reformulée en une phrase}}"` → `"{{summary}}"`.
- `{{titre}}` in `source.md` → `{{title}}`.
- Every other `{{…}}` stays: it is a fill instruction for the agent, and `template_markers` reports it while it is left.

- [ ] **Step 1:** Apply the mapping. Run `grep -c "{{AAAA-MM-JJ}}" _meta/skeletons/*.md`. Expected: 0 everywhere.
- [ ] **Step 2:** In the clone, `wikai new page summary "Talk" --summary "Une phrase"`. Expected: `created` and `updated` hold today, `summary: "Une phrase"`, `wikai check` lists only the agent-fill markers of that page under `templates`.
- [ ] **Step 3:** `wikai new page concept "Q" --summary 'Il dit "oui" : non'`. Expected: the page is valid YAML, or `wikai check` reports it under `frontmatter`; never a silent bad value. A finding here is a wikai bug: open it, do not work around it in `<brain>`.

### Task 4: hook parity — `protect_raw.py` against `wikai guard hook`

**Files:**
- Create: `.superpowers/sdd/2026-11-29-brain-wikai/hook-parity.sh`
- Modify: `<brain>/.claude/settings.json`, `<brain>/_meta/examples/claude-settings.example.json`: hook command `command -v wikai >/dev/null 2>&1 || { echo "wikai introuvable : écriture refusée" >&2; exit 2; }; exec wikai guard hook` (fails closed, as `protect_raw.py` did with `python3` always present; see Decision D3)

- [ ] **Step 1:** Write the script: for each event in a table, run both hooks with the same stdin and `CLAUDE_PROJECT_DIR`, print `path tool old-exit new-exit`. Table: Edit and Write on `CLAUDE.md`, `AGENTS.md`, `.claude/settings.json`, `.mcp.json`, `sbxenv.yaml`, `.gitignore`, `.gitattributes`, `.git/config`, `wikai.yaml`, an existing and a new file in `10-raw/web/` (name with spaces, accents NFC and NFD, `×`), `10-raw/zotero/@x.md` new and existing, `10-raw/AGENTS.md`, `_meta/schema.md`, `_meta/skeletons/x.md`, a new and an existing `_meta/lint/Run *.md`, `_meta/manifest.jsonl` (Write that appends, Write that rewrites, Edit), `20-wiki/concepts/A.md`, `90-templates/x.md`, `95-bases/x.base`, `index.md`, `log.md`, a file outside the vault; NotebookEdit on one notebook path.
- [ ] **Step 2: Run** it. Expected: same exit for every row, except the rows that D1 and D2 change on purpose (`90-templates`, `95-bases`, `wikai.yaml`: wikai refuses). Write the table into the ledger.
- [ ] **Step 3:** Change both settings files. Commit on `chore/wikai`: `chore: le hook PreToolUse passe par wikai guard hook`.

### Task 5: check parity — `health_check.py` against `wikai check`

**Files:**
- Create: `.superpowers/sdd/2026-11-29-brain-wikai/check-parity.sh`

- [ ] **Step 1:** Write the script: from a clean throwaway clone, apply one seeded fault, run both tools, record each exit and finding count, reset the clone. Faults: broken wikilink; missing `^block` anchor; `{{` in a wiki page body; `{{` inside a code span (both ignore); `<%` in a page; `{{` in the body of a `10-raw` file (both ignore) and in its frontmatter (both report); missing `created`; `status: foo` on a veille; `kind: foo`; entity without `entity_kind`; wiki page with `sources: []`; unknown `type`; no frontmatter in `30-notes/`; orphan in `20-wiki/`; page linked only from `index.md`, `log.md` or a mission note (orphan in both); duplicate alias; inbox file without frontmatter (both ignore); raw file modified uncommitted, deleted, renamed; `10-raw/zotero/` file modified (both ignore); the ingest move of Review Focus 6, committed (both pass).
- [ ] **Step 2: Run** it. Expected: for each fault, both tools fail or both pass. Known difference: a raw file modified in a commit not on `origin/main` fails in wikai only (stricter). Any other difference is a finding: fix `wikai.yaml`, or stop and report it if wikai cannot express the rule.

### Task 6: commit guard parity — `guard.sh` against `wikai guard commit`

**Files:**
- Create: `.superpowers/sdd/2026-11-29-brain-wikai/commit-parity.sh`
- Modify: `<brain>/_meta/examples/pre-commit`, `<brain>/_meta/examples/pre-commit-sandbox`

- [ ] **Step 1:** Write the script: in a throwaway clone, stage each change, run `guard.sh --staged`, `guard.sh --staged --agent`, `wikai guard commit --staged`, `wikai guard commit --staged --agent`, record the exits, reset. Changes: add, modify, delete, rename a `10-raw/web/` file; modify `10-raw/zotero/x.md`, `10-raw/AGENTS.md`; append to and rewrite `_meta/manifest.jsonl`; add and modify a `_meta/lint/` report; modify `CLAUDE.md`, `.claude/settings.json`, `sbxenv.yaml`, `_meta/schema.md`, `90-templates/x.md`, `95-bases/x.base`; modify a wiki page; the ingest move of Review Focus 6 (both pass).
- [ ] **Step 2: Run** it. Expected: same verdicts, except D2 (a modified lint report is refused without `--agent` too), and `10-raw/AGENTS.md` and `10-raw/zotero/x.md` under `--agent` (wikai refuses: protected; `guard.sh` exempts them).
- [ ] **Step 3:** Write both hooks:
  ```sh
  #!/bin/sh
  command -v wikai >/dev/null 2>&1 || { echo "pre-commit : wikai introuvable, commit refusé (brew install --cask PillowPillow/tap/wikai)" >&2; exit 1; }
  exec wikai guard commit --staged          # pre-commit-sandbox : --staged --agent
  ```
  Commit: `chore: les hooks git passent par wikai guard commit`.

### Task 7: `<brain>` — rules and procedures

**Files:**
- Modify: `<brain>/CLAUDE.md` (rule 4, rule 8, rule 12, section 7 item 5, the hooks sentence of section 3), `_meta/schema.md` (line 4 and the manifest section), `_meta/ops/ingest.md` (steps 1, 7, 8.6, 9, 10, scheduled mode), `_meta/ops/lint.md`, `_meta/ops/mission.md`, `_meta/ops/run-programme.md`.

Replacements:
- `python3 _meta/scripts/health_check.py .` → `wikai check`.
- `python3 _meta/scripts/manifest.py status|append … --pages "A" "B"` → `wikai manifest status|append … --pages "A" --pages "B"`.
- New pages of the kinds of Task 2: `wikai new page <kind> "<titre>" --summary "<une phrase>"` (it writes the file and the index line); mission pages, mission notes, source and transcript notes keep the manual copy of the skeleton.
- Log entries: `wikai new log <opération> "<titre>" --created … --modified … --note …`.
- Rule 12, Obsidian closed: `wikai move "<ancien>" "<nouveau>"` rewrites the links and writes the `move` entry.
- `guard.sh --staged` → `wikai guard commit --staged`; `protect_raw.py` → `wikai guard hook`.
- `_meta/schema.md` line 4: the `SCHEMA` dictionary of `health_check.py` → `wikai.yaml`.

- [ ] **Step 1:** Apply. Grep the whole vault minus `log.md`, `_meta/lint/`, `10-raw/` and `_meta/scripts/` for `python3`, `health_check`, `manifest.py`, `protect_raw`, `guard.sh` (`20-wiki/AGENTS.md` and `95-bases/` included). Expected: no line. Also grep `95-bases/`, `_meta/ops/` and the plugin for a text match on manifest lines (wikai writes compact JSON, `manifest.py` wrote `", "`): expected none, else adapt the reader.
- [ ] **Step 2:** `wikai check`. Expected: exit 0. Commit: `chore: les règles et procédures appellent wikai`.

### Task 8: `<brain>` — wikai in the sbx VM

**Files:**
- Modify: `<brain>/sbxenv.yaml` (`lifecycle.postCreate`)

- [ ] **Step 1:** Add, after the Claude install: `- command: /opt/homebrew/bin/sbx exec brain bash -c "curl -fsSL https://raw.githubusercontent.com/PillowPillow/wikai/v0.2.2/install.sh | WIKAI_VERSION=v0.2.2 WIKAI_INSTALL_DIR=<dir on the PATH of sbx env exec> sh"`. Find the directory with `sbx env exec <clone> -- sh -c 'echo $PATH'`; if no writable one, use `sudo` into `/usr/local/bin` as the den step does.
- [ ] **Step 2:** In a throwaway clone on `chore/wikai` (origin set to a URL that cannot push), `sbx env create --force`, then `sbx env exec … -- sh -c 'wikai --version && wikai check'`. Expected: `v0.2.2`, `OK: <n> pages`. Also check: `command -v wikai` inside the same `sh -c` that launches `claude` in `brain-ingest`; the download works under the sandbox network policy (`raw.githubusercontent.com` and the GitHub release asset host); a failing `postCreate` command makes `sbx env create` exit non-zero. With wikai absent, an Edit through the hook is refused (D3). Then copy `pre-commit-sandbox` as `brain-ingest` does, stage a change to a raw file, commit. Expected: refused. Remove wikai from the PATH for one commit. Expected: refused with the "wikai introuvable" message. `sbx env rm --force`.
- [ ] **Step 3:** Commit `chore: la sandbox installe wikai v0.2.2`. Push `chore/wikai`, open the `<brain>` PR, `/code-review`.

### Task 9: `<marketplace>` — the brain plugin

**Files:**
- Modify: `plugins/brain/skills/ingest/SKILL.md` (step 7, section 4), `plugins/brain/.claude-plugin/plugin.json` (version 0.4.1), the marketplace manifest entry if it repeats the version.

- [ ] **Step 1:** Step 7 → `wikai check` run in `${user_config.vault_dir}` (`cd` in the same command); section 4 names `wikai check`. `grep -rn "python3\|health_check" plugins/brain --exclude-dir=results`. Expected: no line.
- [ ] **Step 2:** Run the plugin evals with `plugins/brain/evals/run.sh` if they cover ingest. Expected: no new failure. Commit `brain 0.4.1 : ingest vérifie le vault avec wikai check`, open the PR.

### Task 10: agent runs before merge

- [ ] **Step 1 — Mac session:** throwaway clone on `chore/wikai`, `.git/hooks/pre-commit` from `_meta/examples/pre-commit`, one real capture copied into `00-inbox/` and committed (as the pre-step does). The agent commits through the hook. `claude -p` with the ingest procedure, model of the scheduled run. Expected: the source moved to `10-raw/`, pages created with `wikai new page`, `wikai manifest append` record with the right pages, `wikai new log` entry, `wikai check` exit 0, no `python3` call in the transcript, no write through Bash to a protected path.
- [ ] **Step 2 — VM run:** same capture, throwaway clone, the sandbox part of `brain-ingest` (copy of `pre-commit-sandbox`, `claude -p "$(cat _meta/ops/run-programme.md)"`), origin that cannot push. Read the commits through the sandbox remote before `sbx env rm`. Expected: one `ingest:` commit, the lint report in `_meta/lint/`, `wikai check` exit 0 in the report, the push fails on the fake origin and nothing reaches GitHub.
- [ ] **Step 3:** Write `.superpowers/sdd/2026-11-29-brain-wikai/report.md`: parity tables of Tasks 4–6, both runs, cost. The human merges the `<brain>` PR first, then the `<marketplace>` PR: step 7 of the skill fails on a vault without `wikai.yaml`.

### Task 11: real run, then cleanup

- [ ] **Step 1 (human present):** after the merges, recopy `.git/hooks/pre-commit` on the Mac from `_meta/examples/pre-commit`; `/plugin marketplace update pillow`; one real `/brain:ingest` with a real capture. Expected: the run succeeds, its report shows `wikai check` OK, the commits are on `origin/main`.
- [ ] **Step 2:** Branch `chore/remove-python-scripts`: delete `_meta/scripts/health_check.py`, `manifest.py`, `protect_raw.py`, `guard.sh`; remove the empty folder; grep the vault outside `log.md` and `_meta/lint/` (history) for the four names. Expected: no line. `wikai check` exit 0. PR; the human merges.

## Decisions for the human

Out of scope, goes stale: `obsidian-second-brain/docs/09-automatisation.md` (not a git repository) names `guard.sh`, `health_check.py` and the pre-commit hooks.


- **D1 — `95-bases/` and `90-templates/`.** Today the Mac hook lets the agent edit them (`95-bases`: "agent sur demande"); only the sandbox pre-commit refuses them. wikai has one `protected` list for the hook and `guard commit --agent`. Option A (recommended): protect both; the sandbox keeps its guard, and an edit of a `.base` on request becomes a human edit. Option B: leave both out; the Mac stays as today, and the unattended run may commit a change to them.
- **D3 — hook without wikai.** Option A (recommended): the hook command refuses every Edit and Write when `wikai` is not on the PATH, as `protect_raw.py` never failed open. Option B: plain `wikai guard hook`; without wikai, Claude Code shows "A hook gave no usable answer" and the write goes through.
- **D2 — `_meta/lint/` reports.** `guard.sh` refuses a changed report from the agent only. wikai freezes `_meta/lint` for every commit: the human also cannot edit an old report without `--no-verify`. Recommended: accept (reports are a record).
