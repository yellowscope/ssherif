package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/agent"
	"ssherif/internal/llm"
)

func openAIOverlay(t *testing.T, m Model) Model {
	t.Helper()
	updated, _ := m.Update(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil {
		t.Fatalf("open AI: mode=%v ai=%#v err=%q", m.mode, m.ai, m.errMsg)
	}
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase = %v, want idle (err=%q)", m.ai.phase, m.ai.err)
	}
	return m
}

func submitAIPrompt(t *testing.T, m Model, prompt string) (Model, tea.Msg) {
	t.Helper()
	m.ai.input.SetValue(prompt)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("submit returned nil cmd (phase=%v err=%q)", m.ai.phase, m.ai.err)
	}
	return m, cmd()
}

func advanceAI(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(msg)
	return updated.(Model), cmd
}

func runCmdCall(cmd string) llm.ToolCall {
	return llm.ToolCall{
		ID: "c1", Type: "function",
		Function: llm.ToolCallFunction{Name: agent.ToolRunCommand, Arguments: `{"command":` + `"` + cmd + `"` + `}`},
	}
}

func offerCall(args string) llm.ToolCall {
	return llm.ToolCall{
		ID: "o1", Type: "function",
		Function: llm.ToolCallFunction{Name: agent.ToolProposeNextStep, Arguments: args},
	}
}

func TestAIExplainSummaryTechnicalAndAnswerToggle(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", Content: "Disk is almost full; checking usage.", ToolCalls: []llm.ToolCall{runCmdCall("df -h")}},
		{Role: "assistant", Content: "What it does: Shows disk usage.\nWhy: Checks free space.\nRisk: Read-only."},
		{Role: "assistant", Content: "What it does: Shows disk usage refreshed.\nWhy: Checks free space.\nRisk: Read-only."},
		{Role: "assistant", Content: "Operation: Reads filesystem stats.\nTargets: local mounts.\nSide effects: none.\nReversible: yes.\nAssumptions/risks: none."},
		{Role: "assistant", Content: "Disk looks healthy."},
		{Role: "assistant", Content: "Actions: Ran df -h.\nEvidence: 50% used.\nDetails: /dev/sda1.\nCaveats: none."},
	}}
	exec := &fakeAIExecutor{outputs: map[string]string{"df -h": "Filesystem Use%\n/dev/sda1 50%"}}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, exec))

	m, msg := submitAIPrompt(t, m, "check disk")
	m, autoExplainCmd := advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseApproval {
		t.Fatalf("phase = %v, want approval (err=%q)", m.ai.phase, m.ai.err)
	}
	if autoExplainCmd == nil || !m.ai.explanationLoading {
		t.Fatalf("expected non-blocking auto explain: cmd=%v loading=%v", autoExplainCmd, m.ai.explanationLoading)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{
		"Finding: Disk is almost full; checking usage.",
		"df -h",
		"Generating explanation…",
		"Approve", "Deny", "Edit", "Always", "Explain",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("loading approval missing %q:\n%s", want, plain)
		}
	}
	// Actions remain available while the explanation loads.
	if m.ai.approvalCursor != 0 {
		t.Fatalf("default approval cursor = %d, want Approve", m.ai.approvalCursor)
	}

	m, _ = advanceAI(t, m, autoExplainCmd())
	if m.ai.phase != aiPhaseApproval || m.ai.explanationLoading {
		t.Fatalf("phase after explain = %v loading=%v (err=%q)", m.ai.phase, m.ai.explanationLoading, m.ai.err)
	}
	plain = ansi.Strip(m.render())
	for _, want := range []string{"Explanation", "What it does: Shows disk usage.", "Why: Checks free space.", "Risk: Read-only.", "Approve", "Explain"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("explanation render missing %q:\n%s", want, plain)
		}
	}
	if client.calls != 2 {
		t.Fatalf("llm calls after auto explain = %d, want 2", client.calls)
	}

	// Explain option regenerates the summary without losing the approval.
	for i := 0; i < 4; i++ {
		updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = updated.(Model)
	}
	if m.ai.approvalCursor != 4 {
		t.Fatalf("approval cursor = %d, want Explain", m.ai.approvalCursor)
	}
	updated, explainCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseApproval || !m.ai.explanationLoading || explainCmd == nil {
		t.Fatalf("explain retry: phase=%v loading=%v cmd=%v", m.ai.phase, m.ai.explanationLoading, explainCmd)
	}
	if m.ai.explanation != "" || !strings.Contains(ansi.Strip(m.render()), "Generating explanation…") {
		t.Fatalf("explain retry should clear old summary and show loading: %q\n%s", m.ai.explanation, ansi.Strip(m.render()))
	}
	m, _ = advanceAI(t, m, explainCmd())
	if m.ai.phase != aiPhaseApproval || !strings.Contains(ansi.Strip(m.render()), "Shows disk usage refreshed.") {
		t.Fatalf("explain retry result missing:\n%s", ansi.Strip(m.render()))
	}
	if client.calls != 3 {
		t.Fatalf("llm calls after explain retry = %d, want 3", client.calls)
	}

	// Ctrl+T requests the technical breakdown once and caches it.
	updated, techCmd := m.Update(press("ctrl+t"))
	m = updated.(Model)
	if m.ai.phase != aiPhaseApproval || !m.ai.explanationLoading || techCmd == nil {
		t.Fatalf("technical start: phase=%v loading=%v cmd=%v", m.ai.phase, m.ai.explanationLoading, techCmd)
	}
	plain = ansi.Strip(m.render())
	for _, want := range []string{"Generating technical breakdown…", "Approve", "Explain"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("technical loading render missing %q:\n%s", want, plain)
		}
	}
	m, _ = advanceAI(t, m, techCmd())
	if m.ai.phase != aiPhaseApproval || !m.ai.explanationTechnicalLoaded || !m.ai.explanationTechnicalOpen || m.ai.explanationLoading {
		t.Fatalf("technical state = phase %v loaded=%v open=%v loading=%v", m.ai.phase, m.ai.explanationTechnicalLoaded, m.ai.explanationTechnicalOpen, m.ai.explanationLoading)
	}
	plain = ansi.Strip(m.render())
	for _, want := range []string{"Technical breakdown", "Operation: Reads filesystem stats.", "ctrl+t summary"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("technical render missing %q:\n%s", want, plain)
		}
	}
	if client.calls != 4 {
		t.Fatalf("llm calls after technical = %d, want 4", client.calls)
	}
	updated, toggleCmd := m.Update(press("ctrl+t"))
	m = updated.(Model)
	if toggleCmd != nil || m.ai.explanationTechnicalOpen {
		t.Fatalf("toggle back summary: cmd=%v open=%v", toggleCmd, m.ai.explanationTechnicalOpen)
	}
	if !strings.Contains(ansi.Strip(m.render()), "What it does: Shows disk usage refreshed.") {
		t.Fatalf("summary not restored:\n%s", ansi.Strip(m.render()))
	}
	if client.calls != 4 {
		t.Fatalf("cached summary toggle made extra llm call: %d", client.calls)
	}

	// Approve the command and finish the turn.
	m.ai.approvalCursor = 0
	updated, approveCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	m, _ = advanceAI(t, m, approveCmd())
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase after approve = %v (err=%q)", m.ai.phase, m.ai.err)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Disk looks healthy.") {
		t.Fatalf("final summary missing:\n%s", ansi.Strip(m.render()))
	}

	// Ctrl+T toggles the final answer into its technical breakdown and caches it.
	updated, answerTechCmd := m.Update(press("ctrl+t"))
	m = updated.(Model)
	if m.ai.phase != aiPhaseTechnical || answerTechCmd == nil {
		t.Fatalf("answer technical start: phase=%v cmd=%v", m.ai.phase, answerTechCmd)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Asking AI for technical breakdown") {
		t.Fatalf("missing technical spinner:\n%s", ansi.Strip(m.render()))
	}
	m, _ = advanceAI(t, m, answerTechCmd())
	if m.ai.phase != aiPhaseIdle || !m.ai.answerTechnicalOpen {
		t.Fatalf("answer technical state: phase=%v open=%v err=%q", m.ai.phase, m.ai.answerTechnicalOpen, m.ai.err)
	}
	plain = ansi.Strip(m.render())
	for _, want := range []string{"AI technical:", "Actions: Ran df -h.", "Evidence: 50% used."} {
		if !strings.Contains(plain, want) {
			t.Fatalf("answer technical missing %q:\n%s", want, plain)
		}
	}
	if client.calls != 6 {
		t.Fatalf("llm calls after answer technical = %d, want 6", client.calls)
	}
	updated, toggleCmd = m.Update(press("ctrl+t"))
	m = updated.(Model)
	if toggleCmd != nil || m.ai.answerTechnicalOpen {
		t.Fatalf("answer toggle back: cmd=%v open=%v", toggleCmd, m.ai.answerTechnicalOpen)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Disk looks healthy.") || strings.Contains(ansi.Strip(m.render()), "AI technical:") {
		t.Fatalf("answer summary not restored:\n%s", ansi.Strip(m.render()))
	}
	if client.calls != 6 {
		t.Fatalf("cached answer toggle made extra call: %d", client.calls)
	}
}

func TestAIAutoExplainCancelsOnEarlyActionAndIgnoresStale(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", ToolCalls: []llm.ToolCall{runCmdCall("df -h")}},
		{Role: "assistant", Content: "done immediately"},
		{Role: "assistant", Content: "stale explanation"},
	}}
	exec := &fakeAIExecutor{outputs: map[string]string{"df -h": "ok"}}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, exec))
	m, msg := submitAIPrompt(t, m, "check")
	m, staleExplainCmd := advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseApproval || !m.ai.explanationLoading || staleExplainCmd == nil {
		t.Fatalf("auto explain state: phase=%v loading=%v cmd=%v", m.ai.phase, m.ai.explanationLoading, staleExplainCmd)
	}
	// Approve immediately without waiting for the explanation.
	updated, approveCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || m.ai.explanationLoading || approveCmd == nil {
		t.Fatalf("early approve: phase=%v loading=%v cmd=%v", m.ai.phase, m.ai.explanationLoading, approveCmd)
	}
	m, _ = advanceAI(t, m, approveCmd())
	if m.ai.phase != aiPhaseIdle || !strings.Contains(ansi.Strip(m.render()), "done immediately") {
		t.Fatalf("early approve result: phase=%v err=%q\n%s", m.ai.phase, m.ai.err, ansi.Strip(m.render()))
	}
	// A late explanation result must be ignored and not overwrite the transcript.
	m, _ = advanceAI(t, m, staleExplainCmd())
	if m.ai.phase != aiPhaseIdle || m.ai.explanation != "" || strings.Contains(ansi.Strip(m.render()), "stale explanation") {
		t.Fatalf("stale explain polluted state: phase=%v explanation=%q\n%s", m.ai.phase, m.ai.explanation, ansi.Strip(m.render()))
	}
}

func TestAIAutoExplainFailureAndRetry(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", ToolCalls: []llm.ToolCall{runCmdCall("df -h")}},
		{Role: "assistant", Content: "What it does: Shows disk usage.\nWhy: Checks space.\nRisk: Read-only."},
		{Role: "assistant", Content: "done after retry"},
	}}
	exec := &fakeAIExecutor{outputs: map[string]string{"df -h": "ok"}}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, exec))
	m, msg := submitAIPrompt(t, m, "check")
	m, autoCmd := advanceAI(t, m, msg)
	client.errQueue = []error{errors.New("boom")}
	m, _ = advanceAI(t, m, autoCmd())
	if m.ai.phase != aiPhaseApproval || m.ai.explanationLoading || m.ai.approval == nil {
		t.Fatalf("auto explain failure state: phase=%v loading=%v approval=%#v", m.ai.phase, m.ai.explanationLoading, m.ai.approval)
	}
	if !strings.Contains(m.ai.err, "Could not explain command") || !strings.Contains(ansi.Strip(m.render()), "Approve") {
		t.Fatalf("failure not shown non-blocking: ai.err=%q\n%s", m.ai.err, ansi.Strip(m.render()))
	}
	m.ai.approvalCursor = 4
	updated, retryCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseApproval || !m.ai.explanationLoading || retryCmd == nil {
		t.Fatalf("retry start: phase=%v loading=%v cmd=%v", m.ai.phase, m.ai.explanationLoading, retryCmd)
	}
	m, _ = advanceAI(t, m, retryCmd())
	if m.ai.err != "" || !strings.Contains(ansi.Strip(m.render()), "What it does: Shows disk usage.") {
		t.Fatalf("retry result missing: err=%q\n%s", m.ai.err, ansi.Strip(m.render()))
	}
	m.ai.approvalCursor = 0
	updated, approveCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	m, _ = advanceAI(t, m, approveCmd())
	if m.ai.phase != aiPhaseIdle || !strings.Contains(ansi.Strip(m.render()), "done after retry") {
		t.Fatalf("approve after retry: phase=%v err=%q", m.ai.phase, m.ai.err)
	}
}

func TestAINoAutoExplainForAutoApprovedReadOnly(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", ToolCalls: []llm.ToolCall{runCmdCall("df -h")}},
		{Role: "assistant", Content: "done"},
	}}
	exec := &fakeAIExecutor{outputs: map[string]string{"df -h": "ok"}}
	m := aiOverlayModel(t, "", client, exec)
	m.cfg.Settings.AIAutoApproveReadOnly = true
	m = openAIOverlay(t, m)
	m, msg := submitAIPrompt(t, m, "check")
	m, _ = advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseIdle || !strings.Contains(ansi.Strip(m.render()), "done") {
		t.Fatalf("auto-approved flow: phase=%v err=%q", m.ai.phase, m.ai.err)
	}
	if m.ai.explanation != "" || m.ai.explanationLoading || m.ai.explanationTechnicalLoaded {
		t.Fatalf("auto-approved read-only command should not trigger explain: %#v", m.ai)
	}
	if client.calls != 2 {
		t.Fatalf("llm calls = %d, want 2 (no explain call)", client.calls)
	}
}

func TestAIModalBorderShowsAssistantLabel(t *testing.T) {
	client := &fakeAIClient{}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, &fakeAIExecutor{}))
	m.width, m.height = 80, 24
	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "╭─ SSHerif ") {
		t.Fatalf("main app frame label should remain SSHerif:\n%s", plain)
	}
	if !strings.Contains(plain, "╭─ AI Assistant · Web ") {
		t.Fatalf("AI modal border label missing server name:\n%s", plain)
	}
	if strings.Contains(plain, "AI · Web") || strings.Contains(plain, "step 1/8") {
		t.Fatalf("old inner AI header should be gone:\n%s", plain)
	}
	if strings.Contains(plain, "╭─ SSHerif · AI Assistant") {
		t.Fatalf("main app frame should not carry the AI label:\n%s", plain)
	}
	if title := m.View().WindowTitle; title != "SSHerif · AI Assistant" {
		t.Fatalf("AI window title = %q", title)
	}

	// Unframed small terminal keeps the masthead as SSHerif and the page title
	// carries the AI identity.
	m.width, m.height = 40, 15
	plain = ansi.Strip(m.render())
	if !strings.Contains(plain, "▌ SSHerif") || strings.Contains(plain, "▌ SSHerif · AI Assistant") {
		t.Fatalf("masthead should stay SSHerif:\n%s", plain)
	}
	if !strings.Contains(plain, "AI Assistant · Web") {
		t.Fatalf("small AI page title missing server name:\n%s", plain)
	}
}

func TestAIFormattedExplanationLabels(t *testing.T) {
	m := testModel(t)
	width := 44
	rawLines := m.aiFormattedExplanationLines(
		"**What it does:** Shows disk usage.\n"+
			"- Why: Checks whether disk usage is high enough to cause problems.\n"+
			"Risk: Destructive; deletes temp files.\n"+
			"plain extra line without a label",
		width, 12,
	)
	if len(rawLines) == 0 {
		t.Fatal("expected formatted lines")
	}
	if !strings.Contains(strings.Join(rawLines, "\n"), "\x1b[") {
		t.Fatalf("labels should be styled with ANSI accents: %#v", rawLines)
	}
	if !strings.Contains(strings.Join(rawLines, "\n"), m.styles.Error.Render("Risk:")) {
		t.Fatalf("destructive Risk label should use error style: %#v", rawLines)
	}
	plain := strings.Split(ansi.Strip(strings.Join(rawLines, "\n")), "\n")
	if plain[0] != "What it does: Shows disk usage." {
		t.Fatalf("first line = %q", plain[0])
	}
	// Continuation of Why aligns under the value column.
	whyIdx := -1
	for i, line := range plain {
		if strings.HasPrefix(line, "Why:") {
			whyIdx = i
			break
		}
	}
	if whyIdx < 0 || whyIdx+1 >= len(plain) {
		t.Fatalf("expected wrapped Why line: %#v", plain)
	}
	if !strings.HasPrefix(plain[whyIdx+1], strings.Repeat(" ", len("Why:")+1)) {
		t.Fatalf("continuation line lacks hanging indent: %q", plain[whyIdx+1])
	}
	if !strings.Contains(strings.Join(plain, "\n"), "plain extra line without a label") {
		t.Fatalf("plain fallback line missing: %#v", plain)
	}
	capped := m.aiFormattedExplanationLines("What it does: a\nWhy: b\nRisk: c\nDetails: d", width, 2)
	if len(capped) != 2 || !strings.HasSuffix(ansi.Strip(capped[1]), "…") {
		t.Fatalf("maxLines cap = %#v", capped)
	}
}

func TestAIInvestigationLoopFindingOfferAndContinue(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", Content: "Disk is 92% full; checking usage.", ToolCalls: []llm.ToolCall{runCmdCall("df -h")}},
		{
			Role:    "assistant",
			Content: "Found high usage; let me confirm the next inspection step.",
			ToolCalls: []llm.ToolCall{offerCall(
				`{"finding":"Root filesystem is 92% full.","next_step":"Check what is using space in /var.","why":"Find large files before suggesting cleanup."}`,
			)},
		},
		{Role: "assistant", Content: "Found large temp files; I can clean them.", ToolCalls: []llm.ToolCall{runCmdCall("rm -rf /var/tmp/*")}},
	}}
	exec := &fakeAIExecutor{outputs: map[string]string{"df -h": "92% used"}}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, exec))

	m, msg := submitAIPrompt(t, m, "check my hard drive space")
	m, _ = advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseApproval || m.ai.approval == nil || !strings.Contains(ansi.Strip(m.render()), "Finding: Disk is 92% full") {
		t.Fatalf("first approval missing finding: phase=%v approval=%#v\n%s", m.ai.phase, m.ai.approval, ansi.Strip(m.render()))
	}
	updated, approveCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	m, _ = advanceAI(t, m, approveCmd())
	if m.ai.phase != aiPhaseOffer || m.ai.offer == nil {
		t.Fatalf("phase after command = %v, want offer (err=%q)", m.ai.phase, m.ai.err)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{
		"Finding: Root filesystem is 92% full.",
		"Proposed next step: Check what is using space in /var.",
		"Why: Find large files before suggesting cleanup.",
		"Continue", "Stop",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("offer missing %q:\n%s", want, plain)
		}
	}

	// Continue resumes the same turn and leads to the next approval.
	updated, continueCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || continueCmd == nil {
		t.Fatalf("continue: phase=%v cmd=%v", m.ai.phase, continueCmd)
	}
	m, _ = advanceAI(t, m, continueCmd())
	if m.ai.phase != aiPhaseApproval || m.ai.approval == nil {
		t.Fatalf("phase after continue = %v (err=%q)", m.ai.phase, m.ai.err)
	}
	if m.ai.approval.Command != "rm -rf /var/tmp/*" || !m.ai.approval.Destructive {
		t.Fatalf("cleanup approval = %#v", m.ai.approval)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Finding: Found large temp files; I can clean them.") {
		t.Fatalf("cleanup approval missing finding:\n%s", ansi.Strip(m.render()))
	}
	if !strings.Contains(ansi.Strip(m.render()), "Requesting approval") && !strings.Contains(ansi.Strip(m.render()), "destructive command") {
		t.Fatalf("cleanup approval missing destructive warning:\n%s", ansi.Strip(m.render()))
	}
	if len(exec.cmds) != 1 || exec.cmds[0] != "df -h" {
		t.Fatalf("commands should not execute without approval: %#v", exec.cmds)
	}
	if client.calls != 3 {
		t.Fatalf("llm calls = %d, want 3", client.calls)
	}
}

func TestAIOfferStopSummarizes(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", ToolCalls: []llm.ToolCall{offerCall(`{"finding":"Disk full.","next_step":"Inspect /var.","why":"Find large files."}`)}},
		{Role: "assistant", Content: "Stopped summary.\n• Disk is full."},
	}}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, &fakeAIExecutor{}))
	m, msg := submitAIPrompt(t, m, "check disk")
	m, _ = advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseOffer {
		t.Fatalf("phase = %v", m.ai.phase)
	}
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	if m.ai.offerCursor != 1 {
		t.Fatalf("offer cursor = %d, want Stop", m.ai.offerCursor)
	}
	updated, stopCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if stopCmd == nil || m.ai.phase != aiPhaseWaiting {
		t.Fatalf("stop state phase=%v cmd=%v", m.ai.phase, stopCmd)
	}
	m, _ = advanceAI(t, m, stopCmd())
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase after stop = %v (err=%q)", m.ai.phase, m.ai.err)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Stopped summary.") {
		t.Fatalf("stop summary missing:\n%s", ansi.Strip(m.render()))
	}
}

func TestAIStepLimitOfferContinue(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{Role: "assistant", ToolCalls: []llm.ToolCall{{
			ID: "l1", Type: "function",
			Function: llm.ToolCallFunction{Name: agent.ToolListSessions, Arguments: "{}"},
		}}},
		{Role: "assistant", Content: "Continued summary."},
	}}
	exec := &fakeAIExecutor{}
	m := openAIOverlay(t, aiOverlayModel(t, "", client, exec))
	m.ai.engine = agent.New(agent.Options{Client: client, Executor: exec, MaxSteps: 1})

	m, msg := submitAIPrompt(t, m, "find space")
	m, _ = advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseOffer || m.ai.offer == nil || !m.ai.offer.StepLimit {
		t.Fatalf("phase=%v offer=%#v err=%q", m.ai.phase, m.ai.offer, m.ai.err)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Step limit reached", "Continue", "Stop"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("step-limit offer missing %q:\n%s", want, plain)
		}
	}
	updated, continueCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if continueCmd == nil {
		t.Fatal("expected continue command")
	}
	m, _ = advanceAI(t, m, continueCmd())
	if m.ai.phase != aiPhaseIdle || !strings.Contains(ansi.Strip(m.render()), "Continued summary.") {
		t.Fatalf("continue step limit: phase=%v err=%q\n%s", m.ai.phase, m.ai.err, ansi.Strip(m.render()))
	}
}
