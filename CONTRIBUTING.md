# Contributing to Video Converter

Thank you for your interest in contributing to the Video Converter project! This guide will help you set up your development environment and understand our development workflow.

## 📋 Table of Contents

- [Development Prerequisites](#development-prerequisites)
- [Local Development Setup](#local-development-setup)
- [Project Structure](#project-structure)
- [Development Workflow](#development-workflow)
- [Testing](#testing)
- [Building Docker Images](#building-docker-images)
- [Code Style and Linting](#code-style-and-linting)
- [Commit Conventions](#commit-conventions)
- [CI/CD Pipeline](#cicd-pipeline)
- [Submitting Pull Requests](#submitting-pull-requests)

## Development Prerequisites

To develop this project locally, you'll need:

- **[Go](https://golang.org/dl/)** v1.25 or newer (see `backend/go.mod`)
- **[Node.js](https://nodejs.org/)** (CI uses v24) and **[pnpm](https://pnpm.io/installation)** for frontend development
- **[FFmpeg](https://ffmpeg.org/download.html)** - Must be installed and accessible in your system's `PATH`
  - `ffprobe` (usually included with FFmpeg) is also required
- **[ExifTool](https://exiftool.org/install.html)** - Required for metadata preservation
- **[Docker](https://docs.docker.com/get-docker/)** and **[Docker Compose](https://docs.docker.com/compose/install/)** (optional, for container testing)
- **Git** for version control

## Local Development Setup

### 1. Clone the Repository

```bash
git clone https://github.com/gatanasi/video-converter.git
cd video-converter
```

### 2. Set Up Environment Variables

```bash
# Copy the example environment file
cp .env.example .env

# Edit .env and set your development values
vim .env
```

Example `.env` for development:
```dotenv
GOOGLE_DRIVE_API_KEY=your_dev_api_key_here
ALLOWED_ORIGINS=http://localhost:3000,http://127.0.0.1:3000
PORT=3000
WORKER_COUNT=2
MAX_FILE_SIZE_MB=500
```

### 3. Backend Setup

```bash
# Navigate to backend directory
cd backend

# Install Go dependencies
go mod download

# Option 1: Load environment variables and run
set -a; source ../.env; set +a
go run ./cmd/server/main.go

# Option 2: Set variables manually (for testing)
export GOOGLE_DRIVE_API_KEY="YOUR_DEV_API_KEY"
export ALLOWED_ORIGINS="http://localhost:3000"
export PORT="3000"
go run ./cmd/server/main.go
```

The backend server will start at `http://localhost:3000`.

### 4. Install JavaScript Dependencies

```bash
# From the repository root
pnpm install
```

> ℹ️ The workspace uses a single root-level `pnpm-lock.yaml`. Always install dependencies from the repository root so that the shared lockfile stays authoritative. Avoid running `pnpm install` inside `frontend/` or `tests/`.

### 5. Frontend Setup

Open a new terminal:

```bash
# Build the production bundle from the workspace root
pnpm --filter ./frontend run build
```

Open your browser to `http://localhost:3000`. The backend serves the built files through the link `backend/static`. The page only talks to the server that it came from, so a separate static server does not work.

### 6. Frontend Development Mode

For active development with automatic rebuilds:

```bash
# Watch CSS and TypeScript from the workspace root
pnpm --filter ./frontend run dev
```

## Project Structure

```
video-converter/
├── backend/               # Go backend
│   ├── cmd/
│   │   └── server/        # Main application entry point
│   ├── internal/
│   │   ├── api/           # HTTP handlers and routes
│   │   ├── config/        # Configuration management
│   │   ├── constants/     # Application constants
│   │   ├── conversion/    # Video conversion logic
│   │   ├── drive/         # Google Drive integration
│   │   ├── filestore/     # File storage management
│   │   ├── middleware/    # HTTP middleware (CORS, etc.)
│   │   ├── models/        # Data models
│   │   └── utils/         # Utility functions
│   └── go.mod             # Go dependencies
├── frontend/              # TypeScript frontend (vanilla TS + Tailwind CSS v4)
│   ├── src/
│   │   ├── api/           # API client
│   │   ├── components/    # UI components (with colocated *.test.ts)
│   │   ├── config/        # Frontend configuration
│   │   ├── styles/        # Tailwind stylesheet & design tokens
│   │   ├── utils/         # Utility functions
│   │   ├── app.ts         # Main application
│   │   ├── theme.ts       # Dark/light theme controller (dark is default)
│   │   └── types.ts       # TypeScript types
│   ├── public/            # Static assets
│   ├── vitest.config.ts   # Vitest (jsdom) configuration
│   └── package.json       # Node dependencies
├── docker/                # Docker-related files
├── .github/workflows/     # CI/CD workflows
├── Dockerfile             # Multi-stage Docker build
├── compose.yaml           # Docker Compose configuration
└── .env.example           # Environment variable template
```

## Development Workflow

### Running Backend Tests

```bash
cd backend
go test -v ./...

# With coverage
go test -v -cover ./...

# Specific package
go test -v ./internal/conversion
```

### Running Frontend Tests

The frontend uses [Vitest](https://vitest.dev/) (jsdom environment). The `test`
script also typechecks first.

```bash
# From the workspace root
pnpm --filter ./frontend run test

# Watch mode while developing
pnpm --filter ./frontend run test:watch

# Typecheck only
pnpm --filter ./frontend run typecheck
```

### Linting

#### Backend (Go)

```bash
cd backend

# Check formatting
gofmt -l .

# Apply formatting
gofmt -w .

# Run golangci-lint (if installed)
golangci-lint run
```

#### Frontend (TypeScript)

There is no separate linter; `tsc` in strict mode is the source of truth:

```bash
pnpm --filter ./frontend run typecheck
```

## Building Docker Images

### Local Build and Test

```bash
# Option 1: docker compose (builds from source and tags it as the image
# configured in compose.yaml - see DOCKER.md for details)
docker compose up -d --build

# Option 2: Build manually
docker build -t video-converter:dev .

# Build with specific version
docker build --build-arg VERSION=dev-$(git rev-parse --short HEAD) -t video-converter:dev .

# Run locally built image
docker run -d -p 3000:3000 \
  --stop-timeout 30 \
  -e GOOGLE_DRIVE_API_KEY="your_key" \
  -e ALLOWED_ORIGINS="*" \
  -v $(pwd)/uploads:/app/uploads \
  -v $(pwd)/converted:/app/converted \
  video-converter:dev

# Check logs
docker compose logs -f

# Stop
docker compose down
```

### Test Release Platform Build

```bash
# Setup buildx (one-time)
docker buildx create --name release-platform --use

# Build for the published release platform
docker buildx build \
  --platform linux/amd64 \
  -t video-converter:amd64 \
  --load \
  .
```

## Code Style and Linting

### Go Code Style

- Follow standard Go conventions (use `gofmt`)
- Use meaningful variable and function names
- Add comments for exported functions and types
- Keep functions focused and small
- Use early returns to reduce nesting
- Handle errors explicitly

### TypeScript Code Style

- Use TypeScript strict mode
- Follow consistent naming conventions (camelCase for variables, PascalCase for classes)
- Add JSDoc comments for complex functions
- Keep components modular and reusable
- Use async/await for asynchronous code

## Commit Conventions

This project uses [Conventional Commits](https://www.conventionalcommits.org/) for automated versioning and changelog generation.

### Commit Message Format

```
<type>(<scope>): <subject>

<body>

<footer>
```

### Types

- `feat`: New feature (triggers minor version bump)
- `fix`: Bug fix (triggers patch version bump)
- `docs`: Documentation changes
- `style`: Code style changes (formatting, etc.)
- `refactor`: Code refactoring
- `perf`: Performance improvements
- `test`: Adding or updating tests
- `chore`: Maintenance tasks, dependency updates
- `ci`: CI/CD pipeline changes

### Examples

```bash
feat(conversion): add support for WebM format

fix(drive): handle rate limiting errors correctly

docs(readme): update installation instructions

chore(deps): update Go to v1.25
```

### Breaking Changes

For breaking changes, add `BREAKING CHANGE:` in the footer:

```bash
feat(api): change response format for video list

BREAKING CHANGE: Video list API now returns data in { videos: [] } format
```

## CI/CD Pipeline

### Automated Workflows

1. **CI Workflow** (`.github/workflows/ci.yml`)
   - Runs on every push
   - Lints backend (golangci-lint) and frontend
   - Runs tests for both backend and frontend
   - Builds Docker image (validation only, doesn't push)

2. **Release Workflow** (`.github/workflows/release.yml`)
   - Opens or updates release-please PRs on pushes to `main`
   - Publishes releases after release-please PRs are merged
   - Supports manual `open-pr` and `publish-now` modes
   - Builds `linux/amd64` Docker images
   - Pushes to GitHub Container Registry (GHCR)
   - Creates GitHub Releases with release-please notes

### Creating a Release

Normal releases are created by merging the release-please PR that is maintained
for `main`. Maintainers can also trigger the release workflow manually:

1. Go to **Actions** → **Video Converter - Release** → **Run workflow**
2. Configure options:
   - **Manual release mode**: `open-pr` opens or updates a release PR; `publish-now` merges it, builds Docker images, and publishes the release
   - **Manual version**: Optional version override (for example `1.2.3`, `1.2.3-beta1`)
   - **Branch**: Branch to release from (usually `main`)

The workflow will:
- Use release-please to determine or force the next version
- Run all tests and linting
- Build Docker images for `linux/amd64`
- Push images to `ghcr.io/gatanasi/video-converter` with multiple tags
- Create a GitHub Release with release-please notes

### Local Testing of CI

You can run CI checks locally before pushing:

```bash
# Backend linting and tests
cd backend
golangci-lint run
go test -race -v ./... # Needs a C compiler

# Frontend typecheck + tests (from the workspace root)
pnpm --filter ./frontend run test

# Build Docker image (as CI does)
docker build -t video-converter:ci-test .
```

## Submitting Pull Requests

### Before Submitting

1. **Create a feature branch**
   ```bash
   git checkout -b feat/your-feature-name
   # or
   git checkout -b fix/your-bug-fix
   ```

2. **Make your changes**
   - Follow code style guidelines
   - Add tests for new features
   - Update documentation if needed

3. **Test your changes**
   ```bash
   # Run backend tests
   cd backend && go test -v ./... && cd ..

   # Run frontend typecheck + tests (from the workspace root)
   pnpm --filter ./frontend run test

   # Run smoke tests (requires Docker)
   pnpm test:smoke

   # Build and test Docker image
   docker build -t video-converter:test .
   docker run --rm video-converter:test
   ```

4. **Commit with conventional commit messages**
   ```bash
   git add .
   git commit -m "feat(conversion): add WebM format support"
   ```

5. **Push to your fork**
   ```bash
   git push origin feat/your-feature-name
   ```

### Pull Request Process

1. **Open a PR** against the `main` branch
2. **Fill out the PR template** with:
   - Description of changes
   - Related issues (if any)
   - Testing steps
   - Screenshots (if UI changes)

3. **Wait for CI checks** to pass
4. **Address review feedback** if requested
5. **Squash and merge** once approved

### PR Guidelines

- Keep PRs focused on a single feature or fix
- Write clear PR descriptions
- Include tests for new functionality
- Update documentation as needed
- Respond to review comments promptly
- Rebase on main if conflicts arise

## Getting Help

- **Issues**: [GitHub Issues](https://github.com/gatanasi/video-converter/issues)
- **Discussions**: [GitHub Discussions](https://github.com/gatanasi/video-converter/discussions)
- **Documentation**: Check [README.md](README.md) and [DOCKER.md](DOCKER.md)

## License

By contributing, you agree that your contributions will be licensed under the MIT License.
