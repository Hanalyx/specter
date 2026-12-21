# Assess before writing

For assessment only, read files. Skip installs, builds, test runs, project
scripts and edits. Do not run a binary from the checkout to identify it.
Use a trusted CLI on the system path. Report the resolved path, version and
help for the commands you need. This guide targets Specter 0.17.0. Check
each flag and target form in local help on other versions. If an option is
absent, report the limit and offer a supported alternative or an upgrade.

```sh
command -v specter
specter --version
specter sync --help
```

1. Start at the requested directory. Check parents and child projects for
   specter.yaml, specs, test roots and CI working directories. A Git root
   may contain several workspaces. Give a separate finding for each. Resolve
   ambiguity before editing or running code.
2. Read AGENTS.md, CLAUDE.md and relevant tool rules. Note existing Specter
   fences. Inspect the manifest's settings.specs_dir, settings.tests_glob,
   excludes, domains, coverage policy and result streams. Compare them with
   actual spec IDs, test paths and result files. Look for nested roots.
3. Identify languages and runner commands from go.mod, package.json scripts,
   lockfiles, pytest settings, build files and CI. Check how CI collects JSON
   or XML. A framework dependency alone cannot prove which runner executes.
4. Report a root, path or command source for each finding. Distinguish absent
   files from facts you could not inspect. Mark each root ready to verify,
   partially set up, new or blocked. Give the smallest next step, such as
   configuring a JUnit reporter. An unsupported runner remains unverified
   even if source links exist.
