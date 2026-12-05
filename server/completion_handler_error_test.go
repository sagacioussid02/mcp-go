package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// markedCompletionError is a JSONRPCErrorProvider carrying an explicitly
// selected code, public message and structured data, as in the issue.
type markedCompletionError struct{}

func (markedCompletionError) Error() string { return "validation failed" }

func (markedCompletionError) JSONRPCError() mcp.JSONRPCError {
	return mcp.JSONRPCError{Error: mcp.NewJSONRPCErrorDetails(
		mcp.INVALID_PARAMS, "invalid customer ID", map[string]any{"field": "customer_id"},
	)}
}

type stubPromptCompletionProvider struct{ err error }

func (p stubPromptCompletionProvider) CompletePromptArgument(context.Context, string, mcp.CompleteArgument, mcp.CompleteContext) (*mcp.Completion, error) {
	return nil, p.err
}

type stubResourceCompletionProvider struct{ err error }

func (p stubResourceCompletionProvider) CompleteResourceArgument(context.Context, string, mcp.CompleteArgument, mcp.CompleteContext) (*mcp.Completion, error) {
	return nil, p.err
}

const (
	completePromptRequest   = `{"jsonrpc":"2.0","id":7,"method":"completion/complete","params":{"ref":{"type":"ref/prompt","name":"customers"},"argument":{"name":"customer_id","value":"?"}}}`
	completeResourceRequest = `{"jsonrpc":"2.0","id":7,"method":"completion/complete","params":{"ref":{"type":"ref/resource","uri":"file:///customers/{customer_id}"},"argument":{"name":"customer_id","value":"?"}}}`
)

// TestHandleComplete_ProviderHandlerErrorIsPreserved checks that a
// completion provider returning server.NewHandlerError keeps the error's
// explicitly selected JSON-RPC code, public message and structured data,
// for both provider types, directly and wrapped with %w — the same
// treatment tool, prompt and resource handlers already get.
func TestHandleComplete_ProviderHandlerErrorIsPreserved(t *testing.T) {
	tests := []struct {
		name    string
		options []ServerOption
		message string
	}{
		{
			name: "prompt provider, marked error",
			options: []ServerOption{
				WithPromptCompletionProvider(stubPromptCompletionProvider{err: NewHandlerError(markedCompletionError{})}),
			},
			message: completePromptRequest,
		},
		{
			name: "prompt provider, wrapped marked error",
			options: []ServerOption{
				WithPromptCompletionProvider(stubPromptCompletionProvider{err: fmt.Errorf("complete prompt: %w", NewHandlerError(markedCompletionError{}))}),
			},
			message: completePromptRequest,
		},
		{
			name: "resource provider, marked error",
			options: []ServerOption{
				WithResourceCompletionProvider(stubResourceCompletionProvider{err: NewHandlerError(markedCompletionError{})}),
			},
			message: completeResourceRequest,
		},
		{
			name: "resource provider, wrapped marked error",
			options: []ServerOption{
				WithResourceCompletionProvider(stubResourceCompletionProvider{err: fmt.Errorf("complete resource: %w", NewHandlerError(markedCompletionError{}))}),
			},
			message: completeResourceRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewMCPServer("test", "1.0.0", append([]ServerOption{WithCompletions()}, tt.options...)...)
			resp := s.HandleMessage(context.Background(), json.RawMessage(tt.message))
			errResp, ok := resp.(mcp.JSONRPCError)
			require.True(t, ok, "expected a JSONRPCError response, got %T", resp)
			assert.Equal(t, mcp.INVALID_PARAMS, errResp.Error.Code)
			assert.Equal(t, "invalid customer ID", errResp.Error.Message)
			assert.Equal(t, map[string]any{"field": "customer_id"}, errResp.Error.Data)
		})
	}
}

// TestHandleComplete_ProviderOrdinaryErrorStaysInternal pins the fallback:
// an unmarked provider error is still an internal error carrying the Go
// error string, with no data.
func TestHandleComplete_ProviderOrdinaryErrorStaysInternal(t *testing.T) {
	s := NewMCPServer("test", "1.0.0",
		WithCompletions(),
		WithPromptCompletionProvider(stubPromptCompletionProvider{err: errors.New("database unreachable")}),
	)
	resp := s.HandleMessage(context.Background(), json.RawMessage(completePromptRequest))
	errResp, ok := resp.(mcp.JSONRPCError)
	require.True(t, ok, "expected a JSONRPCError response, got %T", resp)
	assert.Equal(t, mcp.INTERNAL_ERROR, errResp.Error.Code)
	assert.Equal(t, "database unreachable", errResp.Error.Message)
	assert.Nil(t, errResp.Error.Data)
}
