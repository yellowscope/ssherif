// Package agent implements the experimental step-wise LLM tool loop used by
// SSHerif's AI overlay.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ssherif/internal/llm"
	"ssherif/internal/session"
)

const (
	ToolListSessions    = "list_sessions"
	ToolRunCommand      = "run_command"
	ToolProposeNextStep = "propose_next_step"

	DefaultMaxSteps       = 8
	DefaultCommandTimeout = 60 * time.Second
	DefaultRequestTimeout = 60 * time.Second
	DefaultMaxOutputBytes = 32 * 1024
)

var (
	ErrStepLimit       = errors.New("AI step limit reached")
	ErrApprovalPending = errors.New("AI is waiting for command approval")
	ErrOfferPending    = errors.New("AI is waiting for a continue/stop response")
	ErrNoApproval      = errors.New("no command is waiting for approval")
	ErrNoOffer         = errors.New("no AI offer is waiting")
)

// Client is the chat-completions contract used by the engine.
type Client interface {
	Chat(ctx context.Context, messages []llm.Message, tools []llm.Tool) (llm.Message, error)
}

// Executor is the remote command contract used by the engine.
type Executor interface {
	ListSessions() ([]session.Info, error)
	RunCommand(ctx context.Context, command string) (string, error)
}

// Options configures an Engine.
type Options struct {
	Client              Client
	Executor            Executor
	SystemPrompt        string
	MaxSteps            int
	CommandTimeout      time.Duration
	RequestTimeout      time.Duration
	MaxOutputBytes      int
	AutoApproveReadOnly bool
}

// Request describes a tool call that needs user approval before execution.
type Request struct {
	CallID      string
	Tool        string
	Command     string
	ReadOnly    bool
	Destructive bool
	Reason      string
	Finding     string
}

// Offer is a Continue/Stop checkpoint returned by the model or the step cap.
type Offer struct {
	CallID    string
	Finding   string
	NextStep  string
	Why       string
	StepLimit bool
}

// EventKind is the kind of result returned by Next/Approve/Deny/RespondOffer.
type EventKind int

const (
	EventFinal EventKind = iota
	EventApproval
	EventOffer
)

// Event is a final assistant message, pending approval, or continue/stop offer.
type Event struct {
	Kind    EventKind
	Text    string
	Request *Request
	Offer   *Offer
}

// Engine runs one user turn at a time through a model/tool loop.
type Engine struct {
	client              Client
	executor            Executor
	systemPrompt        string
	maxSteps            int
	commandTimeout      time.Duration
	requestTimeout      time.Duration
	maxOutputBytes      int
	autoApproveReadOnly bool

	messages []llm.Message
	tools    []llm.Tool

	pending          []llm.ToolCall
	pendingFinding   string
	awaiting         bool
	awaitingOffer    bool
	stepLimitPending bool
	steps            int
	turnOpen         bool
}

// DefaultSystemPrompt builds the assistant's instructions with server context.
func DefaultSystemPrompt(label, target string) string {
	if strings.TrimSpace(label) == "" {
		label = "the selected server"
	}
	targetText := ""
	if strings.TrimSpace(target) != "" {
		targetText = " (" + strings.TrimSpace(target) + ")"
	}
	return fmt.Sprintf(`You are SSHerif's experimental server assistant, helping with %s%s.
Use list_sessions to inspect live tmux sessions for this server, and run_command to run one single-line shell command at a time on the server.
Work iteratively when a request needs investigation: use run_command for the next concrete diagnostic step, inspect its output, and continue until you can answer or need a user decision.
Before a run_command call, include one short plain-language sentence saying what you found or why the command is useful.
Use propose_next_step when you need the user to confirm continuing an investigation or choose between approaches; for a concrete next command, call run_command instead.
Prefer read-only diagnostic commands. Explain risky or mutating changes briefly before proposing them; the user must approve commands in the TUI unless they explicitly enabled auto-approval for read-only commands.
Final replies must be easy to scan: start with a 1-2 sentence plain-language summary, then at most 3 short bullets with the key findings or actions. Omit filler and raw log dumps; avoid markdown fences unless essential.
Never ask for or print passwords, private keys, or other secrets. Keep answers concise and grounded in command output.`, label, targetText)
}

// New builds an engine from opts. Nil clients/executors fail cleanly on use.
func New(opts Options) *Engine {
	maxSteps := opts.MaxSteps
	if maxSteps <= 0 {
		maxSteps = DefaultMaxSteps
	}
	cmdTimeout := opts.CommandTimeout
	if cmdTimeout <= 0 {
		cmdTimeout = DefaultCommandTimeout
	}
	reqTimeout := opts.RequestTimeout
	if reqTimeout <= 0 {
		reqTimeout = DefaultRequestTimeout
	}
	maxOutput := opts.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = DefaultMaxOutputBytes
	}
	e := &Engine{
		client:              opts.Client,
		executor:            opts.Executor,
		systemPrompt:        strings.TrimSpace(opts.SystemPrompt),
		maxSteps:            maxSteps,
		commandTimeout:      cmdTimeout,
		requestTimeout:      reqTimeout,
		maxOutputBytes:      maxOutput,
		autoApproveReadOnly: opts.AutoApproveReadOnly,
	}
	e.tools = e.toolDefinitions()
	return e
}

func (e *Engine) toolDefinitions() []llm.Tool {
	return []llm.Tool{
		{
			Type: "function",
			Function: llm.ToolDefinition{
				Name:        ToolListSessions,
				Description: "List live SSHerif tmux sessions for the selected server.",
				Parameters: map[string]any{
					"type":                 "object",
					"properties":           map[string]any{},
					"additionalProperties": false,
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolDefinition{
				Name:        ToolRunCommand,
				Description: "Run one single-line shell command on the selected server and return its output.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"command": map[string]any{
							"type":        "string",
							"description": "Single-line shell command to execute remotely.",
						},
					},
					"required": []string{"command"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolDefinition{
				Name:        ToolProposeNextStep,
				Description: "Pause and ask the user to confirm continuing an investigation or choose a next step. Do not use for a concrete command; use run_command for that.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"finding": map[string]any{
							"type":        "string",
							"description": "One short sentence summarizing what was found so far.",
						},
						"next_step": map[string]any{
							"type":        "string",
							"description": "Short description of the proposed next step.",
						},
						"why": map[string]any{
							"type":        "string",
							"description": "One short sentence explaining why this next step helps.",
						},
					},
					"required": []string{"finding", "next_step", "why"},
				},
			},
		},
	}
}

// Progress reports the current step count and per-batch maximum.
func (e *Engine) Progress() (int, int) {
	if e == nil {
		return 0, 0
	}
	return e.steps, e.maxSteps
}

// SetAutoApproveReadOnly toggles automatic execution of allowlisted read-only
// commands. Destructive and non-read-only commands still ask for approval.
func (e *Engine) SetAutoApproveReadOnly(v bool) {
	e.autoApproveReadOnly = v
}

// AutoApproveReadOnly reports the current read-only auto-approval setting.
func (e *Engine) AutoApproveReadOnly() bool {
	return e.autoApproveReadOnly
}

// Messages returns a copy of the conversation history for inspection/tests.
func (e *Engine) Messages() []llm.Message {
	out := make([]llm.Message, len(e.messages))
	copy(out, e.messages)
	return out
}

// Begin adds a new user prompt to the conversation and starts a fresh turn.
func (e *Engine) Begin(prompt string) error {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return errors.New("prompt is empty")
	}
	if e.awaiting {
		return ErrApprovalPending
	}
	if e.awaitingOffer {
		return ErrOfferPending
	}
	if len(e.pending) > 0 {
		return errors.New("AI is still processing a previous turn")
	}
	e.messages = append(e.messages, llm.Message{Role: "user", Content: prompt})
	e.steps = 0
	e.turnOpen = true
	e.pendingFinding = ""
	return nil
}

// Next advances the turn until the model returns a final answer or asks for
// approval to run a command.
func (e *Engine) Next(ctx context.Context) (Event, error) {
	if e.client == nil {
		return Event{}, errors.New("AI client is not configured")
	}
	if e.awaiting {
		return Event{}, ErrApprovalPending
	}
	if e.awaitingOffer {
		return Event{}, ErrOfferPending
	}
	if !e.turnOpen {
		return Event{}, errors.New("no active AI prompt")
	}
	for {
		if len(e.pending) > 0 {
			call := e.pending[0]
			tool := strings.TrimSpace(call.Function.Name)
			switch tool {
			case ToolListSessions:
				e.pending = e.pending[1:]
				result, err := e.listSessions()
				if err != nil {
					result = "error: " + err.Error()
				}
				e.appendToolResult(call, result)
				continue
			case ToolRunCommand:
				command, err := parseCommandArgs(call.Function.Arguments)
				if err != nil {
					e.pending = e.pending[1:]
					e.appendToolResult(call, "error: "+err.Error())
					continue
				}
				info := ClassifyCommand(command)
				needsApproval := info.Destructive || !info.ReadOnly || !e.autoApproveReadOnly
				if needsApproval {
					e.awaiting = true
					return Event{
						Kind: EventApproval,
						Request: &Request{
							CallID:      call.ID,
							Tool:        tool,
							Command:     command,
							ReadOnly:    info.ReadOnly,
							Destructive: info.Destructive,
							Reason:      info.Reason,
							Finding:     e.pendingFinding,
						},
					}, nil
				}
				result, err := e.runCommand(ctx, command)
				if err != nil {
					if errors.Is(err, session.ErrLoginRequired) {
						return Event{}, session.ErrLoginRequired
					}
					return Event{}, err
				}
				if err := ctx.Err(); err != nil {
					return Event{}, err
				}
				e.pending = e.pending[1:]
				if len(e.pending) == 0 {
					e.pendingFinding = ""
				}
				e.appendToolResult(call, result)
				continue
			case ToolProposeNextStep:
				offer, err := parseOfferArgs(call.Function.Arguments)
				if err != nil {
					e.pending = e.pending[1:]
					e.appendToolResult(call, "error: "+err.Error())
					continue
				}
				if strings.TrimSpace(offer.Finding) == "" {
					offer.Finding = e.pendingFinding
				}
				offer.CallID = call.ID
				e.awaitingOffer = true
				return Event{Kind: EventOffer, Offer: offer}, nil
			default:
				e.pending = e.pending[1:]
				e.appendToolResult(call, "error: unknown tool "+tool)
				continue
			}
		}

		e.pendingFinding = ""
		if e.steps >= e.maxSteps {
			e.awaitingOffer = true
			e.stepLimitPending = true
			return Event{
				Kind: EventOffer,
				Offer: &Offer{
					Finding:   "Reached the step limit for this batch.",
					NextStep:  "Continue investigating with another batch of steps",
					Why:       "You can stop here or let the assistant keep working on this request.",
					StepLimit: true,
				},
			}, nil
		}
		e.steps++
		messages := make([]llm.Message, 0, len(e.messages)+1)
		if e.systemPrompt != "" {
			messages = append(messages, llm.Message{Role: "system", Content: e.systemPrompt})
		}
		messages = append(messages, e.messages...)

		reqCtx := ctx
		var cancel context.CancelFunc
		if e.requestTimeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, e.requestTimeout)
		}
		resp, err := e.client.Chat(reqCtx, messages, e.tools)
		if cancel != nil {
			cancel()
		}
		if err != nil {
			return Event{}, err
		}
		resp.Role = "assistant"
		for i := range resp.ToolCalls {
			if resp.ToolCalls[i].Type == "" {
				resp.ToolCalls[i].Type = "function"
			}
			if resp.ToolCalls[i].ID == "" {
				resp.ToolCalls[i].ID = fmt.Sprintf("call_%d_%d", e.steps, i)
			}
		}
		e.messages = append(e.messages, resp)
		if len(resp.ToolCalls) == 0 {
			e.turnOpen = false
			return Event{Kind: EventFinal, Text: strings.TrimSpace(resp.Content)}, nil
		}
		e.pendingFinding = strings.TrimSpace(resp.Content)
		e.pending = append(e.pending, resp.ToolCalls...)
	}
}

// Approve executes the command currently waiting for approval. edited may be
// non-empty when the user changed the command in the approval dialog.
func (e *Engine) Approve(ctx context.Context, edited string) (Event, error) {
	if !e.awaiting || len(e.pending) == 0 {
		return Event{}, ErrNoApproval
	}
	call := e.pending[0]
	command, err := parseCommandArgs(call.Function.Arguments)
	if err != nil {
		return Event{}, err
	}
	if strings.TrimSpace(edited) != "" {
		command = strings.TrimSpace(edited)
	}
	if command == "" {
		return Event{}, errors.New("command is empty")
	}
	if strings.ContainsAny(command, "\n\r\x00") {
		return Event{}, errors.New("command must be a single line")
	}
	result, err := e.runCommand(ctx, command)
	if err != nil {
		return Event{}, err
	}
	if err := ctx.Err(); err != nil {
		return Event{}, err
	}
	e.pending = e.pending[1:]
	if len(e.pending) == 0 {
		e.pendingFinding = ""
	}
	e.awaiting = false
	e.appendToolResult(call, result)
	return e.Next(ctx)
}

// RespondOffer answers a propose_next_step offer or a step-cap checkpoint.
func (e *Engine) RespondOffer(ctx context.Context, accept bool) (Event, error) {
	if !e.awaitingOffer {
		return Event{}, ErrNoOffer
	}
	if e.stepLimitPending {
		e.awaitingOffer = false
		e.stepLimitPending = false
		if accept {
			e.steps = 0
			return e.Next(ctx)
		}
		summary, err := e.ask(ctx, "The user stopped the investigation at the step limit. Reply with a brief final summary of findings so far, in plain language with at most 3 short bullets, and do not call tools.")
		e.turnOpen = false
		if err != nil {
			return Event{}, err
		}
		return Event{Kind: EventFinal, Text: summary}, nil
	}
	if len(e.pending) == 0 {
		e.awaitingOffer = false
		return Event{}, ErrNoOffer
	}
	call := e.pending[0]
	e.pending = e.pending[1:]
	if len(e.pending) == 0 {
		e.pendingFinding = ""
	}
	e.awaitingOffer = false
	if accept {
		e.appendToolResult(call, "User accepted the proposed next step. Continue the investigation.")
		return e.Next(ctx)
	}
	e.appendToolResult(call, "User chose to stop here. Do not run more tools; give a brief final summary of findings so far.")
	summary, err := e.ask(ctx, "The user chose to stop. Reply with a brief final summary of findings so far in plain language with at most 3 short bullets, and do not call tools.")
	e.turnOpen = false
	if err != nil {
		return Event{}, err
	}
	return Event{Kind: EventFinal, Text: summary}, nil
}

// Deny records a denied tool call and continues the model turn.
func (e *Engine) Deny(ctx context.Context, reason string) (Event, error) {
	if !e.awaiting || len(e.pending) == 0 {
		return Event{}, ErrNoApproval
	}
	call := e.pending[0]
	e.pending = e.pending[1:]
	e.awaiting = false
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "user denied the command"
	}
	e.appendToolResult(call, "Approval denied: "+reason)
	return e.Next(ctx)
}

func parseOfferArgs(raw string) (*Offer, error) {
	var args struct {
		Finding  string `json:"finding"`
		NextStep string `json:"next_step"`
		Why      string `json:"why"`
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, fmt.Errorf("invalid propose_next_step arguments: %w", err)
	}
	next := strings.TrimSpace(args.NextStep)
	if next == "" {
		return nil, errors.New("propose_next_step requires next_step")
	}
	return &Offer{
		Finding:  strings.TrimSpace(args.Finding),
		NextStep: next,
		Why:      strings.TrimSpace(args.Why),
	}, nil
}

// ExplainCommand asks the model to explain a pending command without running
// it or mutating the conversation. technical selects a detailed breakdown.
const explainSafetyContext = `This is a defensive safety review inside an authorized SSH server administration application.
The user owns or administers the target server and explicitly requested this work. The pending command has NOT been executed and requires the user's approval. Explain what the command does and its risks so the human operator can make an informed decision. Do not execute commands, provide exploit instructions, or help bypass security controls.`

const answerSafetyContext = `This is a defensive post-task technical review inside an authorized SSH server administration application.
The user owns or administers the target server. Summarize the work technically for the operator. Do not provide exploit instructions or help bypass security controls.`

// ExplainCommand asks the model to explain a pending command without running
// it or mutating the conversation. technical selects a detailed breakdown.
func (e *Engine) ExplainCommand(ctx context.Context, req *Request, technical bool) (string, error) {
	if req == nil || strings.TrimSpace(req.Command) == "" {
		return "", errors.New("no pending command to explain")
	}
	risk := "read-only"
	if req.Destructive {
		risk = "destructive"
	} else if !req.ReadOnly {
		risk = "may change the server"
	}
	var b strings.Builder
	b.WriteString("Pending command requiring operator approval:\n")
	b.WriteString(req.Command)
	b.WriteString("\nRisk classification: ")
	b.WriteString(risk)
	if strings.TrimSpace(req.Reason) != "" {
		b.WriteString("\nRisk reason: ")
		b.WriteString(req.Reason)
	}
	if userRequest := truncateForPrompt(e.lastUserRequest(), 1200); userRequest != "" {
		b.WriteString("\nOriginal user request: ")
		b.WriteString(userRequest)
	}
	if strings.TrimSpace(req.Finding) != "" {
		b.WriteString("\nAssistant finding: ")
		b.WriteString(truncateForPrompt(req.Finding, 600))
	}
	if technical {
		b.WriteString(`

Reply with plain-text lines only, no markdown or code fences, at most 120 words:
Operation: ...
Targets: ...
Side effects: ...
Reversible: ...
Assumptions/risks: ...`)
	} else {
		b.WriteString(`

Reply with exactly three plain-text lines and nothing else. Each line must be at most 12 words. Use simple plain language, no jargon, no markdown, no bullets, and no code fences:
What it does: <exact action>
Why: <how it helps with the user's request>
Risk: <read-only or main risk/impact>`)
	}
	return e.askMinimal(ctx, explainSafetyContext, b.String())
}

// ExplainAnswerTechnical asks for a technical breakdown of the latest final
// assistant answer without changing the conversation.
func (e *Engine) ExplainAnswerTechnical(ctx context.Context) (string, error) {
	answer := truncateForPrompt(e.lastFinalAnswer(), 4000)
	if strings.TrimSpace(answer) == "" {
		return "", errors.New("no previous AI answer to explain")
	}
	var b strings.Builder
	if userRequest := truncateForPrompt(e.lastUserRequest(), 1200); userRequest != "" {
		b.WriteString("Original user request:\n")
		b.WriteString(userRequest)
		b.WriteString("\n\n")
	}
	b.WriteString("Previous final answer to break down:\n")
	b.WriteString(answer)
	b.WriteString(`

Reply with plain-text lines only, no markdown or code fences, at most 150 words:
Actions: ...
Evidence: ...
Details: ...
Caveats: ...`)
	return e.askMinimal(ctx, answerSafetyContext, b.String())
}

func (e *Engine) systemForAsk(extra string) string {
	system := strings.TrimSpace(e.systemPrompt)
	if system == "" {
		system = "You are a helpful assistant."
	}
	if strings.TrimSpace(extra) != "" {
		system += "\n" + strings.TrimSpace(extra)
	}
	return system + "\nRespond with plain text only; do not call tools."
}

func (e *Engine) askMinimal(ctx context.Context, extraSystem, userPrompt string) (string, error) {
	messages := []llm.Message{
		{Role: "system", Content: e.systemForAsk(extraSystem)},
		{Role: "user", Content: userPrompt},
	}
	return e.completeChat(ctx, messages)
}

// ask uses compact text-only history for summary-style requests such as
// stopping an investigation. Tool outputs and tool-call messages are omitted
// to avoid provider content filtering and malformed tool histories.
func (e *Engine) ask(ctx context.Context, instruction string) (string, error) {
	messages := []llm.Message{
		{Role: "system", Content: e.systemForAsk("")},
	}
	messages = append(messages, e.compactHistory()...)
	messages = append(messages, llm.Message{Role: "user", Content: instruction})
	return e.completeChat(ctx, messages)
}

func (e *Engine) completeChat(ctx context.Context, messages []llm.Message) (string, error) {
	if e.client == nil {
		return "", errors.New("AI client is not configured")
	}
	reqCtx := ctx
	var cancel context.CancelFunc
	if e.requestTimeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, e.requestTimeout)
	}
	resp, err := e.client.Chat(reqCtx, messages, nil)
	if cancel != nil {
		cancel()
	}
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(resp.Content)
	if text == "" {
		return "", errors.New("AI returned an empty explanation")
	}
	return text, nil
}

func (e *Engine) compactHistory() []llm.Message {
	var out []llm.Message
	for _, msg := range e.messages {
		if msg.Role != "user" && msg.Role != "assistant" {
			continue
		}
		content := strings.TrimSpace(msg.Content)
		if content == "" || len(msg.ToolCalls) > 0 {
			continue
		}
		out = append(out, llm.Message{
			Role:    msg.Role,
			Content: truncateForPrompt(content, 1500),
		})
	}
	if len(out) > 8 {
		out = out[len(out)-8:]
	}
	return out
}

func (e *Engine) lastUserRequest() string {
	for i := len(e.messages) - 1; i >= 0; i-- {
		msg := e.messages[i]
		if msg.Role == "user" && strings.TrimSpace(msg.Content) != "" {
			return strings.TrimSpace(msg.Content)
		}
	}
	return ""
}

func (e *Engine) lastFinalAnswer() string {
	for i := len(e.messages) - 1; i >= 0; i-- {
		msg := e.messages[i]
		if msg.Role == "assistant" && len(msg.ToolCalls) == 0 && strings.TrimSpace(msg.Content) != "" {
			return strings.TrimSpace(msg.Content)
		}
	}
	return ""
}

func truncateForPrompt(s string, maxBytes int) string {
	s = strings.TrimSpace(s)
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "…"
}

func parseCommandArgs(raw string) (string, error) {
	var args struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return "", fmt.Errorf("invalid run_command arguments: %w", err)
	}
	command := strings.TrimSpace(args.Command)
	if command == "" {
		return "", errors.New("run_command requires a non-empty command")
	}
	if strings.ContainsAny(command, "\n\r\x00") {
		return "", errors.New("run_command accepts one single-line command")
	}
	return command, nil
}

func (e *Engine) runCommand(ctx context.Context, command string) (string, error) {
	if e.executor == nil {
		return "error: AI executor is not configured", nil
	}
	cmdCtx := ctx
	var cancel context.CancelFunc
	if e.commandTimeout > 0 {
		cmdCtx, cancel = context.WithTimeout(ctx, e.commandTimeout)
	}
	output, err := e.executor.RunCommand(cmdCtx, command)
	if cancel != nil {
		cancel()
	}
	if errors.Is(err, session.ErrLoginRequired) {
		return "", session.ErrLoginRequired
	}
	var result string
	switch {
	case err != nil && strings.TrimSpace(output) != "":
		result = strings.TrimRight(output, "\n") + "\nerror: " + err.Error()
	case err != nil:
		result = "error: " + err.Error()
	case strings.TrimSpace(output) == "":
		result = "(no output)"
	default:
		result = strings.TrimRight(output, "\n")
	}
	return e.truncateOutput(result), nil
}

func (e *Engine) listSessions() (string, error) {
	if e.executor == nil {
		return "", errors.New("AI executor is not configured")
	}
	infos, err := e.executor.ListSessions()
	if err != nil {
		return "", err
	}
	if len(infos) == 0 {
		return "No live sessions for this server.", nil
	}
	var b strings.Builder
	for _, info := range infos {
		kind := info.Kind
		if kind == "" {
			kind = session.KindUser
		}
		fmt.Fprintf(&b, "- name=%s kind=%s label=%q target=%q attached=%v\n",
			info.Name, kind, info.DisplayName(), info.Target, info.Attached)
	}
	return e.truncateOutput(strings.TrimRight(b.String(), "\n")), nil
}

func (e *Engine) appendToolResult(call llm.ToolCall, content string) {
	e.messages = append(e.messages, llm.Message{
		Role:       "tool",
		ToolCallID: call.ID,
		Content:    content,
	})
}

func (e *Engine) truncateOutput(s string) string {
	if e.maxOutputBytes <= 0 || len(s) <= e.maxOutputBytes {
		return s
	}
	total := len(s)
	cut := e.maxOutputBytes
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n… output truncated (%d bytes total)", total)
}
