# ai-go

[![Go](https://github.com/SiliconLabsSoftware/ai-go/actions/workflows/go.yml/badge.svg)](https://github.com/SiliconLabsSoftware/ai-go/actions/workflows/go.yml)
[![Security Scan](https://github.com/SiliconLabsSoftware/ai-go/actions/workflows/trufflehog.yml/badge.svg)](https://github.com/SiliconLabsSoftware/ai-go/actions/workflows/trufflehog.yml)

Go module **`github.com/SiliconLabsSoftware/ai-go`** for calling OpenAI-compatible LLM gateways from tools and services. It wraps chat completions and embeddings, keeps a caller-supplied server registry, and ships small helpers for parsing responses and building file-edit prompts.

## Packages

| Package    | Role |
|------------|------|
| **`ai_llm`** | Server registry, `LlmContext` abstraction, vLLM/OpenAI-style client (completions, embeddings, raw JSON calls), embedding structs, and vector distance helpers. |
| **`ai_util`**  | CLI-oriented helpers: print prompts/responses/embeddings, extract message content from completion JSON, and multi-file “apply this instruction” prompt builders. |
| **`ai_agent`** | Agent backends (Cursor, Copilot, Claude, Codex, OpenCode, unthinking test agent, and related helpers). |
| **`ai_elicit`** | MCP elicitation request helpers. |
| **`ai_marketplace`** | `ai-package.json` load/sync, Agent Plugin tree copy, and marketplace catalog rewrite for Cursor and other agents. |

## Requirements

- Go version as specified in [`go.mod`](go.mod) (currently **1.27.0**).
- Runtime dependency: [`github.com/tidwall/gjson`](https://github.com/tidwall/gjson) for parsing API responses.

## Configuration and API keys

The registry starts empty. Call `InitServers` with a JSON array of servers before `CreateServerContext` or `DefaultServer`. Each server names the environment variable that holds its API key (`LlmServer.ApiKeyVariable`).

`CreateServerContext` resolves a server by **name** or **alias** and returns a context that reads the key from that variable. If you pass empty strings for models, the server’s defaults (language + embedding) are used.

To list all registered servers, URLs, defaults, and expected env vars at runtime, call `ai_llm.PrintServers()`.

## Core API (`ai_llm`)

- **`InitServers(fallback)`** — installs the registry. `SILABS_SERVERS_JSON` and a `silabs-servers.json` file in the working directory override `fallback`. An empty registry is valid.
- **`DefaultServer()`** — first registered server, or nil when the registry is empty.
- **`CreateServerContext(server, languageModel, embeddingModel)`** — returns an `LlmContext` for supported `ServerType` values (currently **`vllm`** / OpenAI-compatible).
- **`LlmContext`**:
  - **`Completion(request)`** — single user message, non-streaming chat completion; returns `*gjson.Result`.
  - **`Embeddings(content)`** — text embedding vector as `[]float64`.
  - **`RawApi(method, uri, inputJson)`** — authenticated request to a path under the server base URL (same error handling as the high-level calls).
  - **`ServerUrl(uri)`**, **`LanguageModel()`**, **`EmbeddingModel()`**, **`ApiKey()`** — wiring and introspection.

HTTP calls use a package-level timeout (default **600** seconds); adjust with `SetHttpTimeoutSeconds` / read with `HttpTimeoutSeconds`.

Embedding extraction from JSON uses **`ExtractEmbeddings`** on a `gjson.Result` shaped like OpenAI’s embeddings response.

Types **`GaspEmb`** / **`GaspAllEmbs`** hold cached embedding metadata (path, hash, server, model, timestamp, vector). **`EuclideanDistance`** compares embedding vectors (and **`GaspEmb.EuclideanDistance`** compares a stored vector to another).

## Helpers (`ai_util`)

- **`ExtractResponses`** / **`ExtractFullResponse`** — pull `choices[].message.content` from completion responses.
- **`PrintResponse`**, **`PrintPrompt`**, **`PrintEmbeddingData`**, **`PrintEmbeddings`** — formatted logging for experiments and CLIs.
- **`ModifySingleFile`** / **`ModifyMultipleFiles`** — read local files, wrap them in an instruction prompt, and call `LlmContext.Completion` (useful for batch or interactive “edit this file” flows).

## Usage sketch

```go
import (
    "fmt"

    "github.com/SiliconLabsSoftware/ai-go/ai_llm"
    "github.com/SiliconLabsSoftware/ai-go/ai_util"
)

func main() {
    servers := []byte(`[{"name":"example","server_url":"http://127.0.0.1:9","server_type":"vllm","default_language_model":"local","default_embedding_model":"local","api_key_variable":"EXAMPLE_API_KEY"}]`)
    if err := ai_llm.InitServers(servers); err != nil {
        panic(err)
    }
    ctx, err := ai_llm.CreateServerContext("example", "", "")
    if err != nil {
        panic(err)
    }

    resp, err := ctx.Completion("Say hello in one short sentence.")
    if err != nil {
        panic(err)
    }
    ai_util.PrintResponse(ctx, resp, true)

    vec, err := ctx.Embeddings("example text")
    if err != nil {
        panic(err)
    }
    fmt.Printf("embedding dimensions: %d\n", len(vec))
}
```

Set the API key environment variable for the chosen server before running.

## Development

```bash
go build -v ./...
go test ./...
```

CI runs the same targets on pushes and pull requests to `main`.

## Releases

Releases are created by the [`release`](.github/workflows/release.yml) workflow when you push a **semantic-version tag** `vX.Y.Z` (digits only, e.g. `v1.2.3`).

1. **Set the version** in the root [`VERSION`](VERSION) file to `X.Y.Z` (no `v` prefix). The workflow runs `go run ./src-dev version check` (via `w_dev.MatchesVersion`); if the tag and `VERSION` differ, the job fails and no GitHub release is created.
2. **Commit** the `VERSION` update (with any other release changes) on the branch you intend to tag.
3. **Create and push the tag** from that commit, for example:
   ```bash
   git tag v1.2.3
   git push origin v1.2.3
   ```
4. **Release notes** are filled in automatically: commit subjects from the previous highest `vX.Y.Z` tag up to the new tag (chronological order), or the full history to the tag if there is no prior semver tag.

The current version recorded in `VERSION` is the source of truth for what tag you must push next.

## Contributing

See [CONTRIBUTING.md](.github/CONTRIBUTING.md). Community behaviour is governed by the [Code of Conduct](./CODE_OF_CONDUCT.md). Contributors must sign the [CLA](./CLA.md).

## License

Licensed under the [Zlib License](./LICENSE.md). Source file headers carry `SPDX-License-Identifier: Zlib` and Silicon Labs copyright notices.
