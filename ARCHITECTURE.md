<!-- markdownlint-disable -->
# Tunnel Fox Broker - Architecture Plan

## Current State
All code is in a single `tunnel-fox-broker.go` file (~220 lines) containing:
- Configuration loading
- Data structures (Tunnel, Agent, Config)
- In-memory storage with mutexes
- HTTP handlers (CRUD operations)
- Middleware (authentication)
- Router setup and server initialization

## Proposed Architecture

### File Structure
```
broker/
├── main.go                 # Entry point, server setup
├── config/
│   └── config.go          # Config struct and loading logic
├── models/
│   ├── tunnel.go          # Tunnel struct and validation
│   └── agent.go           # Agent struct
├── storage/
│   └── memory.go          # In-memory storage with mutex protection
├── handlers/
│   ├── tunnel.go          # Tunnel CRUD handlers
│   ├── agent.go           # Agent handlers
│   └── health.go          # Health check handler
├── middleware/
│   └── auth.go            # Authentication middleware
└── router/
    └── router.go          # Chi router setup and route definitions
```

## Component Responsibilities

### 1. `main.go`
- Load configuration
- Initialize storage
- Setup router
- Start HTTPS server
- **Size:** ~30 lines

### 2. `config/config.go`
```go
type Config struct { ... }
func Load(filename string) (*Config, error)
```
- Configuration structure
- File reading and JSON parsing
- **Size:** ~40 lines

### 3. `models/tunnel.go` & `models/agent.go`
```go
type Tunnel struct { ... }
type Agent struct { ... }
func (t *Tunnel) Validate() error
```
- Data structures
- Validation logic (optional)
- Business logic for models
- **Size:** ~30 lines each

### 4. `storage/memory.go`
```go
type TunnelStore interface {
    Create(tunnel *Tunnel) error
    Get(id string) (*Tunnel, error)
    List() []*Tunnel
    Delete(id string) error
}

type MemoryStore struct {
    tunnels map[string]*Tunnel
    mutex   sync.RWMutex
}

func NewMemoryStore() *MemoryStore
```
- Interface for storage operations
- In-memory implementation with mutex protection
- Thread-safe CRUD operations
- Easy to swap with database implementation later
- **Size:** ~80 lines

### 5. `handlers/tunnel.go`
```go
type TunnelHandler struct {
    store storage.TunnelStore
}

func NewTunnelHandler(store) *TunnelHandler
func (h *TunnelHandler) Create(w, r)
func (h *TunnelHandler) List(w, r)
func (h *TunnelHandler) Get(w, r)
func (h *TunnelHandler) Delete(w, r)
```
- HTTP handlers for tunnel operations
- Extract params, validate input
- Call storage methods
- Write responses
- **Size:** ~100 lines

### 6. `handlers/agent.go`
```go
type AgentHandler struct {
    agents []*Agent
    mutex  sync.RWMutex
}

func NewAgentHandler(agents) *AgentHandler
func (h *AgentHandler) List(w, r)
```
- HTTP handlers for agent operations
- **Size:** ~30 lines

### 7. `handlers/health.go`
```go
type HealthHandler struct {
    agents []*Agent
    mutex  *sync.RWMutex
}

func NewHealthHandler(agents, mutex) *HealthHandler
func (h *HealthHandler) Check(w, r)
```
- Health check logic
- **Size:** ~30 lines

### 8. `middleware/auth.go`
```go
func Auth(apiToken string) func(next http.Handler) http.Handler
```
- Authentication middleware
- Token validation
- **Size:** ~20 lines

### 9. `router/router.go`
```go
func Setup(tunnelHandler, agentHandler, healthHandler, authMiddleware) *chi.Mux
```
- Chi router initialization
- Route definitions
- Middleware registration
- **Size:** ~40 lines

## Benefits of This Architecture

### Separation of Concerns
- Each file has a single, clear responsibility
- Easy to locate and modify specific functionality
- Reduced cognitive load when reading code

### Testability
- Each component can be unit tested independently
- Handlers can be tested with mock storage
- Storage can be tested without HTTP layer

### Maintainability
- Changes to routing don't affect handlers
- Changes to storage don't affect routing
- Clear interfaces between components

### Scalability
- Easy to add new endpoints (add handler method + route)
- Easy to swap storage (implement interface)
- Easy to add middleware (add to router setup)

### Team Collaboration
- Multiple developers can work on different components
- Less merge conflicts
- Clear ownership boundaries

## Migration Path

### Phase 1: Extract Storage
1. Create `storage/memory.go` with interface
2. Update handlers to use storage interface
3. Test thoroughly

### Phase 2: Extract Handlers
1. Create handler structs in `handlers/`
2. Move handler functions to methods
3. Update router to use handler instances

### Phase 3: Extract Supporting Components
1. Move config to `config/config.go`
2. Move models to `models/`
3. Move middleware to `middleware/auth.go`
4. Move router setup to `router/router.go`

### Phase 4: Clean Up Main
1. Simplify `main.go` to orchestration only
2. Wire up all components
3. Final testing

## Future Enhancements

### Easy Additions with This Architecture
- **Database storage:** Implement `storage.TunnelStore` interface
- **Caching:** Add caching layer in storage
- **Metrics:** Add middleware for request metrics
- **Logging:** Add structured logging to handlers
- **Rate limiting:** Add middleware
- **WebSocket support:** Add new handler type
- **API versioning:** Add version prefix in router
- **OpenAPI docs:** Generate from route definitions

## Testing Strategy

### Unit Tests
- `storage/memory_test.go` - Test CRUD operations, concurrency
- `handlers/tunnel_test.go` - Test with mock storage
- `middleware/auth_test.go` - Test auth logic
- `config/config_test.go` - Test config parsing

### Integration Tests
- `integration_test.go` - Test full request/response cycle

### Benchmark Tests
- `storage/memory_bench_test.go` - Test concurrent access performance

## Estimated Effort
- **Total refactor time:** 2-3 hours
- **Testing time:** 1-2 hours
- **Documentation:** 30 minutes
- **Total:** Half day of focused work

## Risk Assessment
- **Low risk:** Pure refactoring, no logic changes
- **Mitigation:** Keep existing test suite, run after each phase
- **Rollback:** Git allows easy revert if issues arise
