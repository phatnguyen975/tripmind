# TripMind — API Contracts

The OpenAPI description defines the HTTP interface that TripMind exposes to consumers.

## Setup

Use Node.js 24.16.0 or newer in the 24.x line, or Node.js 26 or newer. If you use `nvm`, run `nvm install` from `docs/contracts/` to select the version pinned in `.nvmrc`.

From the repository root, enter the contracts workspace and install its tools from the lockfile.

```sh
cd docs/contracts
npm ci
```

Run the remaining commands from `docs/contracts/`. You can validate, lint, preview, and mock the contract without starting the backend. For contract tests and Postman scenarios, follow [Run Against the Backend](#run-against-the-backend).

## Contract Commands

| Command                           | Purpose                                                             |
| --------------------------------- | ------------------------------------------------------------------- |
| `npm run format:check`            | Check formatting of the contract sources, tests, and documentation. |
| `npm run format`                  | Apply formatting to editable files.                                 |
| `npm run openapi:validate`        | Validate the entry document and its references with Scalar.         |
| `npm run openapi:lint`            | Apply Scalar lint rules to the contract.                            |
| `npm run openapi:serve`           | Preview the API reference locally.                                  |
| `npm run openapi:mock`            | Start a local mock for consumer development.                        |
| `npm run --silent openapi:bundle` | Write the bundled description to standard output.                   |
| `npm run contract:test`           | Compare live HTTP responses with OpenAPI.                           |

## Directory Layout

```text
docs/contracts/
├── openapi.yaml                         # API metadata and references to path items
├── paths/
│   └── <capability>/
│       └── <resource>.yaml              # Operations on one HTTP path
├── components/                          # Reusable contract components, as needed
│   ├── schemas/                         # Request and response data models
│   ├── parameters/                      # Shared path, query and header parameters
│   ├── request-bodies/                  # Reused request body definitions
│   ├── responses/                       # Reused responses, including Problem Details
│   ├── headers/                         # Reused response headers
│   ├── examples/                        # Reused, synthetic request and response examples
│   └── security-schemes/                # Authentication scheme definitions
└── tests/
    ├── contract/
    │   └── <capability>/
    │       └── <operation>.test.mjs     # Live OpenAPI conformance checks
    └── api/
        └── <capability>/
            └── <scenario>.postman_collection.json
```

- Group files by the capability that owns the behavior. Use the same capability name across `paths/`, `tests/contract/`, and `tests/api/`. For example, account operations go under `accounts/` and itinerary operations under `planning/`.
- Use `system/` for process-level operations. Health belongs there because it reports whether the HTTP process responds and is independent of product capabilities.
- Define each HTTP path once in `openapi.yaml` and use a relative `$ref` to its path item. Keep all methods for that path in the same fragment.
- In `tests/contract/`, use OpenAPI to check the live status, headers, media type, and body where applicable. In `tests/api/`, use Postman to verify scenario outcomes, such as an access decision or a state change across requests. Use isolated inputs for both suites.
- Review compatibility before changing a published operation. Follow the [HTTP Interface Conventions](../blueprint/conventions/interfaces.convention.md) for request, response, and access rules.

### Reusable Components

- Put each reusable definition in its own YAML file under the appropriate component type. Group files within a type by capability when several capabilities have their own reusable definitions. Keep definitions used by just one operation in its path fragment when they are easier to read there.
- Use relative `$ref` paths from the file containing the reference. Register named security schemes under `components.securitySchemes` in `openapi.yaml`, then use those names in operation security requirements.
- Create component directories when a definition needs them. The health operation has no response body or authentication scheme, so its path fragment is sufficient.

## Find a Contract

Start at the [OpenAPI entry point](openapi.yaml) and use tags to find operations by capability. Each path references its owning file under `paths/<capability>/`.

For feature-specific context, look up the feature in the [feature catalog](../features/catalog.agenix.json). When a feature has an `api-contract.md`, its notes link the relevant operations to acceptance criteria and document any cross-operation flows or external interfaces that need additional context.

## Run Against the Backend

Start the server using the [backend guide](../../apps/backend/README.md). The tests and collection default to the local server at `http://127.0.0.1:8080`. Set `API_BASE_URL` for contract tests or pass Postman's `baseUrl` to select another isolated server.

```sh
npm run contract:test
```

To run a Postman scenario, replace `<capability>` and `<scenario>` with the names from the collection path.

```sh
npm exec --no -- postman collection run "tests/api/<capability>/<scenario>.postman_collection.json" --env-var baseUrl=http://127.0.0.1:8080
```

The account-registration contract scenario needs the isolated backend harness, disposable PostgreSQL, and its test-owned SMTP/OTP capture. Run the live-contract command below for that scenario; it fails if the controlled fixture is missing. Do not point registration tests at a shared or production service.

For the same isolated run used by application CI, install the contracts workspace dependencies and start Docker with Linux containers. From this directory, run:

```sh
go -C ../../apps/backend test -tags integration,livecontract -count=1 -v ./tests/integration/... -run '^TestLiveContracts$'
```

The harness starts disposable PostgreSQL 18, applies migrations, prepares synthetic fixtures, runs the backend on loopback and removes the test resources afterward. Run Postman scenarios locally against isolated inputs. Use the Scalar mock for consumer development.

To run the password session Postman scenario with the same fixtures, append
`-args -postman` to the isolated Go command above.
