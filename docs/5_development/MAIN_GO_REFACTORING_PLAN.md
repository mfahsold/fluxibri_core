# main.go Refactoring Plan

# # Current State

`cmd/fluxibri/main.go` is approximately **6,000 lines** and contains: -
CLI command definitions (Cobra) - Status HUD and progress display -
Docker Compose helpers - Process management - gRPC client setup - Redis
management - Port conflict resolution - Binary build utilities -
Environment variable handling - Chat log management - Web research
utilities - Dev-up state management

This violates DRY and KISS principles and makes maintenance difficult.

# # Refactoring Strategy

# ## Phase 1: Core Infrastructure (High Impact)

Extract the most frequently used and complex utilities first. These are
self-contained and will provide immediate benefits.

# ### 1.1 status_hud.go (\~540 lines)

**Purpose**: Job status visualization and progress display

**Contents**: - Types: `statusEvent`, `statusHUD`, `workerProgress` -
Functions: `decodeStatusPayload`, `newStatusHUD`, `startStatusPrinter` -
Field parsers: `stringField`, `intField`, `floatField`,
`durationField` - Formatters: `formatElapsed`, `stripANSI`,
`formatStatusEvent`, `formatStatusHash`

**Dependencies**: Only `redis`, `config`, `term` - minimal coupling

**Impact**: Removes 9% of main.go lines, isolates complex Redis pub/sub
logic

# ### 1.2 compose_helpers.go (\~200 lines)

**Purpose**: Docker Compose service detection and management

**Contents**: - Type: `composePSRow` - Functions: `composePSListing`,
`invalidateComposePSCache`, `detectComposePort` - Detection:
`detectRetrieverPortFromCompose`, `detectOrchestratorPortFromCompose` -
Service management: `composeHasService`, `composeExposeRetriever` -
Error handling: `isComposeUnavailable`, `composeMissingHint`

**Dependencies**: Only `exec`, minimal coupling

**Impact**: Removes 3% of main.go lines, centralizes Docker
introspection

# ### 1.3 process.go (\~600 lines)

**Purpose**: Process lifecycle management and binary building

**Contents**: - Type: `proc` - Core: `startProcess`,
`startProcessLogged`, `stopProcess`, `processAlive` - PID management:
`pidDir`, `pidFilePath`, `writePIDFile`, `removePIDFile` - Go processes:
`startGoProcess`, `buildOrRunBinary`, `startPrebuiltBinary` - Shutdown:
`shutdownGraceDuration`, `shutdownForceDuration`,
`stopProcessWithTimeout`

**Dependencies**: Only `exec`, `buildtags` - well isolated

**Impact**: Removes 10% of main.go lines, centralizes critical process
logic

**Phase 1 Total**: \~1,340 lines removed (22% reduction)

------------------------------------------------------------------------

# ## Phase 2: Supporting Utilities (Medium Impact)

# ### 2.1 build_helpers.go (\~310 lines)

**Purpose**: Binary build intelligence and freshness checking

**Contents**: - Types: `binaryMetadata`, `goListPackage` - Freshness:
`binaryFreshEnough`, `latestSourceModTime`, `extraDependencyModTime` -
Metadata: `saveBinaryMetadata`, `loadBinaryMetadata`,
`captureBinaryEnv` - Analysis: `shouldInspectPackage`,
`packageFileList`, `containsTag`, `llamaStaticLibs`

**Dependencies**: `os`, `exec`, `buildtags`, `runtime`

**Impact**: Removes 5% of main.go lines

# ### 2.2 grpc_helpers.go (\~180 lines)

**Purpose**: gRPC client connection management

**Contents**: - Functions: `grpcDialOptions`,
`grpcDialOptionsWithKeepalive`, `dialOrchestrator` - Address resolution:
`resolveOrchestratorAddr`, `orchestratorAddrFromDevUpState` -
Interactive: `resolveRetrieverAddrInteractive`

**Dependencies**: `grpc`, `config`, `grpcutil`

**Impact**: Removes 3% of main.go lines

# ### 2.3 redis_helpers.go (\~140 lines)

**Purpose**: Redis setup and configuration

**Contents**: - Functions: `buildRedisArgs`, `ensureLocalRedisConf`,
`buildDockerRedisArgs` - Container: `startRedisContainer` - Health:
`waitForRedis`

**Dependencies**: `redis`, `config`, `exec`

**Impact**: Removes 2% of main.go lines

# ### 2.4 chat.go (\~110 lines)

**Purpose**: Chat history persistence

**Contents**: - Types: `chatLogEntry`, `chatLogDoc` - Functions:
`appendChatLog`, `printChatHistory`, `chatLogPath` - Utilities:
`sanitizeSession`, `mapDocs`

**Dependencies**: Only `pb` (protobuf), minimal coupling

**Impact**: Removes 2% of main.go lines

**Phase 2 Total**: \~740 lines removed (12% additional reduction)

------------------------------------------------------------------------

# ## Phase 3: Specialized Utilities (Lower Impact)

# ### 3.1 port_helpers.go (\~120 lines)

**Purpose**: Port conflict detection and resolution

**Contents**: - Functions: `killWithNetstat`, `freePort`, `waitForPort`

**Dependencies**: `gopsutil`, `exec`

**Impact**: Removes 2% of main.go lines

# ### 3.2 env_helpers.go (\~150 lines)

**Purpose**: Environment variable handling

**Contents**: - Parsing: `envBool`, `getIntEnv`, `getFloatEnv` - Export:
`envExportSnapshot`, `formatEnvExports` - Utilities: `firstNonEmpty`,
`resolvePath`, `shellQuote`, `maybeRedact`

**Dependencies**: Only stdlib

**Impact**: Removes 3% of main.go lines

# ### 3.3 devup_state.go (\~200 lines)

**Purpose**: Dev environment state tracking

**Contents**: - Type: `devUpState` - State: `statePath`,
`writeDevUpState`, `readDevUpState`, `removeDevUpState` - PID:
`pidAlive`, `killPIDGracefully`, `pidFileEntries`, `mergePIDFiles` -
Docker: `dockerContainerStatus`, `removeDockerContainer` - Operations:
`activeStateEntries`, `stopDevUpState`

**Dependencies**: `exec`, `os`

**Impact**: Removes 3% of main.go lines

# ### 3.4 stream_helpers.go (\~180 lines)

**Purpose**: Token streaming for interactive queries

**Contents**: - Types: `hudAnnounce`, `streamOutcome` - Functions:
`startAskHUD`, `startTokenStream`

**Dependencies**: `redis`, `config`, `context`

**Impact**: Removes 3% of main.go lines

# ### 3.5 stack_helpers.go (\~150 lines)

**Purpose**: Docker image management for the stack

**Contents**: - Functions: `ensureStackImages`, `activeRegistry`,
`stackImagePresent` - Management: `missingStackImages`,
`downloadGoModules`, `fileExists` - Output: `mustCmdOutput`

**Dependencies**: `exec`, `config`

**Impact**: Removes 3% of main.go lines

# ### 3.6 web_research.go (\~140 lines)

**Purpose**: Web research test utilities

**Contents**: - Functions: `testWebResearchCapability`,
`discoverSearxSpace`

**Dependencies**: `http`, `json`

**Impact**: Removes 2% of main.go lines

**Phase 3 Total**: \~940 lines removed (16% additional reduction)

------------------------------------------------------------------------

# # Final State

After all phases: - **Removed**: \~3,020 lines (50% reduction) -
**Remaining in main.go**: \~2,980 lines - `main()` function - `RunE()`
orchestration - Cobra command definitions - High-level workflows
(`runDevUp`, `runQuickUp`, `runInstall`, etc.)

# # Implementation Guidelines

# ## Naming Conventions

-   Use descriptive file names: `status_hud.go`, not `status.go`
-   Keep related functions together
-   Maintain alphabetical ordering in imports

# ## Dependency Management

-   Avoid circular dependencies
-   Keep helper files independent when possible
-   Import from `pkg/` packages, not between CLI helpers

# ## Testing Strategy

After each extraction: 1. Run `make fluxibri` to ensure compilation 2.
Run `make test-quick` for fast validation 3. Run `./fluxibri up --quick`
to test end-to-end 4. Commit the extraction as a standalone change

# ## Shared Variables

Some variables (e.g., `ansiRegexp`, `composePSMu`) are used across
files: - Move these to the file where they're most heavily used - If
shared equally, create a `shared.go` or keep in `main.go` - Document
cross-file dependencies clearly

# # Benefits

# ## Maintainability

-   **Focused files**: Each file has a single, clear purpose
-   **Easier navigation**: Developers can find code by category
-   **Reduced cognitive load**: No need to mentally filter 6,000 lines

# ## Testability

-   **Unit testing**: Helper functions can be tested in isolation
-   **Mocking**: Easier to mock dependencies for testing
-   **Coverage**: Better test coverage metrics per module

# ## Collaboration

-   **Reduced conflicts**: Multiple developers can work on different
    helpers
-   **Code review**: Smaller, focused PRs are easier to review
-   **Onboarding**: New contributors can understand one module at a time

# ## Performance

-   **Build times**: Go compiler can parallelize better with smaller
    files
-   **IDE performance**: Editors handle smaller files more efficiently

# # Migration Path

# ## Immediate (This Week)

-   ✅ Fix missing success message in `up --quick` (completed)
-   Phase 1.1: Extract `status_hud.go`
-   Phase 1.2: Extract `compose_helpers.go`
-   Phase 1.3: Extract `process.go`
-   Test Phase 1

# ## Short-term (Next 2 Weeks)

-   Complete Phase 2 extractions
-   Update documentation to reference new structure
-   Add comments explaining cross-file relationships

# ## Long-term (Next Month)

-   Complete Phase 3 extractions
-   Add unit tests for extracted modules
-   Update CONTRIBUTING.md with new structure guidelines

# # Risks and Mitigations

# ## Risk: Breaking Changes

**Mitigation**: - Test after each extraction - Use git to track changes
incrementally - Keep commits atomic and revertible

# ## Risk: Circular Dependencies

**Mitigation**: - Plan extraction order carefully (Phase 1-3 order
avoids this) - Use interfaces to break tight coupling - Move shared code
to `pkg/` if needed

# ## Risk: Lost Context

**Mitigation**: - Add file-level comments explaining purpose -
Cross-reference related files in documentation - Maintain this
refactoring plan as living document

# # Success Criteria

✅ Phase 1 complete when: - main.go is under 4,600 lines - All tests
pass - `./fluxibri up --quick` works end-to-end - No new compiler
warnings

✅ Full refactoring complete when: - main.go is under 3,000 lines - Each
helper file is under 600 lines - Test coverage is maintained or
improved - Documentation reflects new structure - Team can navigate
codebase more easily

# # Notes

This plan aligns with the DRY and KISS principles from the original
analysis: - **DRY**: Eliminates duplicate code by centralizing
utilities - **KISS**: Simplifies navigation and understanding by logical
grouping - **Robustness**: Makes testing and debugging easier with
focused modules

The refactoring improves the "Unify startup pathways" recommendation by
making the code easier to modify and maintain as we consolidate the
quickstart and TUI flows.
