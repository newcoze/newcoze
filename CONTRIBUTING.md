# How to Contribute

## Your First Pull Request
We use GitHub for our codebase. You can start by reading [How To Pull Request](https://docs.github.com/en/github/collaborating-with-issues-and-pull-requests/about-pull-requests).

## Branch Organization
We use feature branches targeting `main` via Pull Requests.

## Bugs
### 1. How to Find Known Issues
We use [GitHub Issues](https://github.com/newcoze/newcoze/issues) for tracking public bugs and feature requests. Before filing a new issue, please search existing issues to avoid duplicates.

### 2. Reporting New Issues
Providing a minimal reproducible example (or Go / TypeScript unit test) is strongly recommended.

### 3. Security Bugs
Please do not report security vulnerabilities in public issues. Use GitHub Private Vulnerability Reporting on the repository or contact us at [security@newcoze.com](mailto:security@newcoze.com).

## License & Copyright Headers (Apache License 2.0)
Newcoze is a modified fork of Apache-2.0 Coze Studio. Please follow these rules (enforced automatically by `scripts/hooks/add-license-header.sh`):
- **Newly created source files**: Include the Apache-2.0 header with `Copyright 2026 newcoze Authors`.
- **Modified upstream files**: Keep the original `Copyright 2025 coze-dev Authors` notice verbatim (Apache-2.0 §4(c)). Routine edits do not require modifying the file header — fork-wide changes are tracked in `NOTICE` and Git history (use `ADD_MOD_NOTICE=1` when substantially rewriting an upstream file to append the `newcoze Modifications` notice per Apache-2.0 §4(b)).

## Submit a Pull Request
Before you submit your Pull Request (PR), consider the following guidelines:
1. Search [GitHub Pull Requests](https://github.com/newcoze/newcoze/pulls) for an open or closed PR that relates to your submission.
2. Open an issue first for substantial features or architectural changes so maintainers can align on design.
3. [Fork](https://docs.github.com/en/github/getting-started-with-github/fork-a-repo) the `newcoze/newcoze` repository.
4. Create a new git branch from `main`:
    ```
    git checkout -b my-fix-branch main
    ```
5. Create your patch, including appropriate unit/integration tests.
6. Follow our [Code Style Guides](#code-style-guides) and verify `go test ./...` / `rush lint`.
7. Commit your changes using Conventional Commits (e.g. `feat:`, `fix:`, `refactor:`, `chore:`, `docs:`).
8. Push your branch to GitHub:
    ```
    git push origin my-fix-branch
    ```
9. Open a Pull Request against `newcoze/newcoze:main`.

## Contribution Prerequisites
- Go 1.27+ for backend development (`backend/`).
- Node.js 24+ and Rush (`@microsoft/rush@5.182.2`) for frontend development (`frontend/`).
- PostgreSQL 18 (with `pgvector` and `pg_trgm`) and Redis 7.4+ for local runtime/integration testing.

## Code Style Guides
- [Effective Go](https://go.dev/doc/effective_go)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
