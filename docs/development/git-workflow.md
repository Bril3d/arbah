# Git and GitHub Workflow

This document defines the mandatory Git, branching, commit, pull request, and versioning workflow for Arbah.

## 1. Branch Strategy

| Branch | Purpose | Rules |
| --- | --- | --- |
| `main` | Stable, tested code only | Protected mindset: never commit broken/untested code; merge completed milestones via Pull Request. |
| `feat/<description>` | New functionality | One branch per independently testable milestone (e.g., `feat/api-health`, `feat/tenant-isolation`). |
| `fix/<description>` | Bug fixes | Include a regression test proving the fix (e.g., `fix/checkout-rounding`). |
| `chore/<description>` | Tooling, deps, config, maintenance | Keep scoped to maintenance work (e.g., `chore/docker-compose-dev`). |
| `docs/<description>` | Documentation changes | Architecture, ADRs, README, runbooks (e.g., `docs/api-auth-adr`). |

### Branching Rules

- Create a dedicated branch from an up-to-date `main` for every independently testable development milestone.
- Keep branch names lowercase and kebab-cased (e.g., `feat/store-domain-verification`).
- Do not mix unrelated features or refactors into a single branch.

## 2. Commit Conventions

All commits must follow [Conventional Commits](https://www.conventionalcommits.org/):

```text
<type>(<scope>): <short imperative description>
```

### Allowed Types

- `feat`: New user-facing or system functionality
- `fix`: Bug fix
- `test`: Adding or updating tests
- `refactor`: Code restructuring without changing external behavior
- `chore`: Build tooling, dependencies, repo config, CI/CD, maintenance
- `docs`: Documentation only

### Examples

- `chore(repo): establish monorepo foundation and git workflow`
- `feat(api): add health check endpoint`
- `test(tenants): add tenant isolation tests`
- `fix(auth): prevent unauthorized tenant access`
- `docs(adr): record initial technology stack decision`

### Commit Discipline

1. **Coherent, testable chunks:** Each commit should represent a clean, logical step with its relevant tests included in the milestone.
2. **No failing tests:** Never commit code with failing relevant tests.
3. **No giant mixed commits:** Split unrelated changes into separate commits or branches.
4. **Inspect before staging and committing:**
   - Never run `git add .` blindly without inspecting untracked and modified files first.
   - Run `git status` and `git diff --staged` before every commit.
5. **Never commit sensitive or generated files:**
   - No `.env` files, API keys, certificates, credentials, or secrets.
   - No build artifacts (`dist/`, `bin/`, `*.exe`), `node_modules/`, coverage outputs, or IDE state.
6. **Protect history:**
   - Never rewrite shared history (`git rebase` on pushed shared branches, `git commit --amend` on pushed commits) or force-push (`git push --force`).
   - Never run destructive Git commands (`git reset --hard`, `git clean -fd`, branch force-deletes) without explicit approval.

## 3. GitHub Workflow

### Private Repository Policy

- This is a commercial codebase. **Never publish the repository publicly.**
- Never overwrite an existing remote. Always verify `git remote -v` before adding or changing remotes.

### Connecting a New Private GitHub Repository

1. Verify GitHub CLI authentication:
   ```sh
   gh auth status
   ```
2. Check that no `origin` remote already exists:
   ```sh
   git remote -v
   ```
3. Create the **private** repository on GitHub (only after explicit confirmation):
   ```sh
   gh repo create <owner>/arbah --private --source=. --remote=origin
   ```
   Or create a private empty repository in the GitHub web UI and connect it manually:
   ```sh
   git remote add origin https://github.com/<owner>/arbah.git
   git push -u origin main
   ```

### Pull Requests & Merging

1. Push your feature/fix/chore branch when ready for review:
   ```sh
   git push -u origin feat/<description>
   ```
2. Open a Pull Request targeting `main` describing:
   - Scope and milestone summary
   - Data-model, API, UI, security, and migration impact
   - Checks and tests run with actual results
3. **Preserve milestone commit history:**
   - Merge PRs using a standard merge commit (`--merge`) or rebase-and-merge when commits are already clean.
   - **Avoid squash-merging** when it would erase coherent, independently testable milestone commits.
4. Delete merged feature branches after verification.

## 4. Versioning & Release Tags

Arbah follows [Semantic Versioning](https://semver.org/):

- **`v0.x.y`:** Initial pre-production development (`MINOR` for milestone capability additions, `PATCH` for fixes).
- **`v1.0.0`:** First production-ready release with verified security, isolation, backups, and core commerce flows.

### Tagging Policy

- Create annotated Git tags **only for meaningful milestones or releases** (e.g., `git tag -a v0.1.0 -m "Milestone 1: Core API and tenant model"`), never for every commit.
- Never move or overwrite published tags.
