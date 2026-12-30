package agentic

import (
	"context"
	"errors"
	"strings"
	"testing"

	"charm.land/fantasy"
	sharedv1 "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
)

func TestRunLLMStreamErrorTerminatesCurrentStreamOnly(t *testing.T) {
	streamErr := errors.New("provider unavailable")
	agent := failingStreamAgent{err: streamErr}
	channel := &recordingStreamingChannel{}
	errorHandlerCalled := false

	engine, err := NewEngine(
		WithAgent(agent),
		WithRouter(NewRouter()),
		WithStreamMode(),
		WithErrorHandler(func(context.Context, *IncomingUpdate, error) error {
			errorHandlerCalled = true
			return nil
		}),
	)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	ctx := WithChannel(context.Background(), channel)
	update := &IncomingUpdate{
		Channel:        channel,
		UserID:         42,
		ConversationID: 1001,
		Text:           "hello",
	}

	if err := engine.RunLLM(ctx, update); err != nil {
		t.Fatalf("RunLLM() error = %v", err)
	}

	if channel.startCalls != 1 {
		t.Fatalf("StartStream calls = %d, want 1", channel.startCalls)
	}
	if channel.writer.errorCalls != 1 {
		t.Fatalf("StreamWriter.Error calls = %d, want 1", channel.writer.errorCalls)
	}
	if channel.writer.errorMessage == "" || strings.Contains(channel.writer.errorMessage, streamErr.Error()) {
		t.Fatal("expected a generic error without provider details")
	}
	if errorHandlerCalled {
		t.Fatal("error handler was called after stream error was already written")
	}
	if channel.sendCalls != 0 {
		t.Fatalf("SendMessage calls = %d, want 0", channel.sendCalls)
	}
}

type failingStreamAgent struct {
	err error
}

func (a failingStreamAgent) Generate(context.Context, fantasy.AgentCall) (*fantasy.AgentResult, error) {
	return nil, a.err
}

func (a failingStreamAgent) Stream(context.Context, fantasy.AgentStreamCall) (*fantasy.AgentResult, error) {
	return nil, a.err
}

type recordingStreamingChannel struct {
	startErr   error
	startCalls int
	sendCalls  int
	writer     recordingStreamWriter
}

func (c *recordingStreamingChannel) SendMessage(context.Context, *SendMessageRequest) (*SendMessageResult, error) {
	c.sendCalls++
	return &SendMessageResult{MessageID: int64(c.sendCalls)}, nil
}

func (c *recordingStreamingChannel) EditMessage(context.Context, int64, int64, *sharedv1.MessageBody) error {
	return nil
}

func (c *recordingStreamingChannel) RecallMessage(context.Context, int64, int64) error {
	return nil
}

func (c *recordingStreamingChannel) AnswerCardAction(context.Context, int64, int64, string, string, bool) error {
	return nil
}

func (c *recordingStreamingChannel) StartStream(context.Context, int64) (StreamWriter, error) {
	c.startCalls++
	if c.startErr != nil {
		return nil, c.startErr
	}
	return &c.writer, nil
}

type recordingStreamWriter struct {
	pushCalls    int
	endCalls     int
	errorCalls   int
	errorMessage string
}

func (w *recordingStreamWriter) Push(context.Context, string) error {
	w.pushCalls++
	return nil
}

func (w *recordingStreamWriter) End(context.Context, string) error {
	w.endCalls++
	return nil
}

func (w *recordingStreamWriter) Error(_ context.Context, msg string) error {
	w.errorCalls++
	w.errorMessage = msg
	return nil
}

type deltaAgent struct {
	failingStreamAgent
	text string
}

func (a deltaAgent) Stream(_ context.Context, call fantasy.AgentStreamCall) (*fantasy.AgentResult, error) {
	if err := call.OnTextDelta("id", a.text); err != nil {
		return nil, err
	}
	return &fantasy.AgentResult{}, nil
}

func TestStreamDelivery(t *testing.T) {
	for _, tt := range []struct {
		name, text                  string
		startErr                    error
		starts, pushes, ends, sends int
	}{
		{"tool only", "", nil, 0, 0, 0, 0},
		{"stream", "result", nil, 1, 1, 1, 0},
		{"fallback", "result", errors.New("unavailable"), 1, 0, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			channel := &recordingStreamingChannel{startErr: tt.startErr}
			engine, err := NewEngine(WithAgent(deltaAgent{text: tt.text}), WithRouter(NewRouter()), WithStreamMode())
			if err != nil {
				t.Fatal(err)
			}
			ctx := WithChannel(context.Background(), channel)
			if err = engine.RunLLM(ctx, &IncomingUpdate{Channel: channel, UserID: 42, ConversationID: 1001, Text: "hello"}); err != nil {
				t.Fatal(err)
			}
			if channel.startCalls != tt.starts || channel.writer.pushCalls != tt.pushes || channel.writer.endCalls != tt.ends || channel.sendCalls != tt.sends {
				t.Fatal("unexpected delivery path")
			}
		})
	}
}

func TestSystemMessageRole(t *testing.T) {
	e := &Engine{}
	history := []fantasy.Message{fantasy.NewUserMessage("request")}
	cfg := &llmConfig{}
	call := e.buildAgentCall("instructions", history, cfg)
	stream := e.buildAgentStreamCall("instructions", history, cfg, nil)
	if call.Prompt != "" || stream.Prompt != "" {
		t.Fatal("system instructions would be appended as a user message")
	}
	for _, messages := range [][]fantasy.Message{call.Messages, stream.Messages} {
		if len(messages) != 2 || messages[0].Role != fantasy.MessageRoleSystem || messages[1].Role != fantasy.MessageRoleUser {
			t.Fatal("unexpected message roles")
		}
	}
	if history[0].Role != fantasy.MessageRoleUser || len(modelMessages("", history)) != 1 {
		t.Fatal("conversation history changed")
	}
}
