// Package handler provides the Handler interface, Registry, and Dispatcher.
package handler

import (
	"context"
	"fmt"
	"sync"

	"centrifugo-proxy/internal/model"
)

// Handler is the core unit of work that handles one proxy request.
// Handlers do not depend on gRPC proto types directly — they work with
// the internal ProxyRequest / ProxyResponse model.
type Handler interface {
	// Handle processes a proxy request and returns a response.
	// Errors returned directly indicate infrastructure failures;
	// business-level errors should be encoded in ProxyResponse.Error.
	Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error)
}

// HandlerFunc is an adapter to let a function satisfy Handler.
type HandlerFunc func(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error)

// Handle implements Handler by calling f.
func (f HandlerFunc) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	return f(ctx, req)
}

// Registry stores handlers by name.
type Registry interface {
	// Register adds a handler with the given name.
	// Returns ErrHandlerAlreadyExists if a handler with that name is registered.
	Register(name string, handler Handler) error

	// Get returns the handler registered under name.
	// The second return value indicates whether it was found.
	Get(name string) (Handler, bool)

	// List returns the names of all registered handlers in sorted order.
	List() []string
}

// ErrHandlerAlreadyExists is returned when registering a duplicate name.
var ErrHandlerAlreadyExists = fmt.Errorf("handler already exists")

// memoryRegistry is the default Registry implementation backed by a map.
type memoryRegistry struct {
	mu       sync.RWMutex
	handlers map[string]Handler
}

// NewRegistry creates a new in-memory Registry.
func NewRegistry() Registry {
	return &memoryRegistry{
		handlers: make(map[string]Handler),
	}
}

func (r *memoryRegistry) Register(name string, handler Handler) error {
	if name == "" {
		return fmt.Errorf("handler name must not be empty")
	}
	if handler == nil {
		return fmt.Errorf("handler must not be nil")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.handlers[name]; exists {
		return fmt.Errorf("%w: %s", ErrHandlerAlreadyExists, name)
	}
	r.handlers[name] = handler
	return nil
}

func (r *memoryRegistry) Get(name string) (Handler, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.handlers[name]
	return h, ok
}

func (r *memoryRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		names = append(names, name)
	}
	// Sort for deterministic output.
	sortStrings(names)
	return names
}

// sortStrings sorts a slice of strings in place. Implemented here to avoid
// an import of "sort" that would otherwise only be used for this one call.
func sortStrings(s []string) {
	// Simple insertion sort — registry sizes are expected to be small (<50).
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// Dispatcher routes proxy requests to handlers based on configuration.
type Dispatcher interface {
	// Dispatch looks up the handler for the given proxy type and invokes it.
	Dispatch(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error)
}
