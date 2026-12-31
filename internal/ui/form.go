package ui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
)

type formKind int

const (
	formServer formKind = iota
	formGroup
	formCredential
	formSettings
)

const (
	serverFieldDisplayName = iota
	serverFieldGroup
	serverFieldHost
	serverFieldPort
	serverFieldAuth
	serverFieldCredential
	serverFieldUsername
	serverFieldPassword
	serverFieldKeyPath
	serverFieldDescription
	serverFieldTags
)

const (
	groupFieldName = iota
	groupFieldTags
)

const (
	credentialFieldName = iota
	credentialFieldUsername
)

const (
	settingsFieldSSH = iota
	settingsFieldTmux
	settingsFieldSessions
	settingsFieldKeyStyle
	settingsFieldTypeToSearch
	settingsFieldAIBaseURL
	settingsFieldAIModel
	settingsFieldAIKeyRef
	settingsFieldAIAuditLog
	settingsFieldAIAutoApprove
)

func isSettingsSelectField(idx int) bool {
	return idx == settingsFieldSessions ||
		idx == settingsFieldKeyStyle ||
		idx == settingsFieldTypeToSearch ||
		idx == settingsFieldAIAuditLog ||
		idx == settingsFieldAIAutoApprove
}

var aiAuditLogLabels = []string{"Off", "On"}

func aiAuditLogValue(enabled bool) int {
	if enabled {
		return 1
	}
	return 0
}

func aiAuditLogAt(value int) bool {
	return value == 1
}

var aiAutoApproveLabels = []string{"Ask first", "Read-only"}

func aiAutoApproveValue(enabled bool) int {
	if enabled {
		return 1
	}
	return 0
}

func aiAutoApproveAt(value int) bool {
	return value == 1
}

// sessionModeValues maps the Settings select to the config sessionMode strings.
// "Always" requires tmux; "Never" runs ssh directly.
var sessionModeValues = []string{
	config.SessionModeAuto,
	config.SessionModeTmux,
	config.SessionModeSingle,
}

var sessionModeLabels = []string{"Auto", "Always", "Never"}

func sessionModeValue(mode string) int {
	for i, value := range sessionModeValues {
		if value == mode {
			return i
		}
	}
	return 0
}

func sessionModeAt(value int) string {
	if value < 0 || value >= len(sessionModeValues) {
		return config.SessionModeAuto
	}
	return sessionModeValues[value]
}

// keyStyleValues maps the Settings select to the config keyStyle strings.
var keyStyleValues = []string{
	config.KeyStyleCtrl,
	config.KeyStyleSingle,
}

var keyStyleLabels = []string{"Ctrl shortcuts", "Single keys"}

func keyStyleValue(style string) int {
	for i, value := range keyStyleValues {
		if value == style {
			return i
		}
	}
	return 0
}

func keyStyleAt(value int) string {
	if value < 0 || value >= len(keyStyleValues) {
		return config.DefaultKeyStyle
	}
	return keyStyleValues[value]
}

// typeToSearchValues maps the Settings select to the config typeToSearch strings.
var typeToSearchValues = []string{
	config.TypeToSearchAuto,
	config.TypeToSearchOn,
	config.TypeToSearchOff,
}

var typeToSearchLabels = []string{"Auto", "On", "Off"}

func typeToSearchValue(mode string) int {
	for i, value := range typeToSearchValues {
		if value == mode {
			return i
		}
	}
	return 0
}

func typeToSearchAt(value int) string {
	if value < 0 || value >= len(typeToSearchValues) {
		return config.DefaultTypeToSearch
	}
	return typeToSearchValues[value]
}

type fieldKind int

const (
	fieldText fieldKind = iota
	fieldSelect
	fieldGroup
	fieldCredential
)

type formField struct {
	Label   string
	Kind    fieldKind
	Input   textinput.Model
	Options []string
	Value   int
}

// authMode is the explicit authentication choice shown in the server form.
// It is derived from keyPath/passwordRef when editing and mapped back to those
// fields when saving; the config schema itself is unchanged.
type authMode int

const (
	authSSH authMode = iota
	authKey
	authPassword
	authKeyPassword
	authSaved
	authKeySaved
)

var authModeLabels = []string{
	"SSH config/agent",
	"Key file",
	"Password",
	"Key + password",
	"Saved credential",
	"Key + saved credential",
}

func (a authMode) hasKey() bool {
	return a == authKey || a == authKeyPassword || a == authKeySaved
}

// hasPassword is the legacy per-server password mode.
func (a authMode) hasPassword() bool {
	return a == authPassword || a == authKeyPassword
}

func (a authMode) hasCredential() bool {
	return a == authSaved || a == authKeySaved
}

func (a authMode) description() string {
	switch a {
	case authKey:
		return "Uses the selected key (IdentitiesOnly)."
	case authPassword:
		return "Stores this server's password in the OS keychain."
	case authKeyPassword:
		return "Key first, then this server's keychain password."
	case authSaved:
		return "Uses a named username/password saved credential."
	case authKeySaved:
		return "Key first, then the saved credential's password."
	default:
		return "Uses ssh config, agent, and default keys."
	}
}

func authModeFromServer(s config.Server) authMode {
	hasKey := strings.TrimSpace(s.KeyPath) != ""
	if strings.TrimSpace(s.CredentialID) != "" {
		if hasKey {
			return authKeySaved
		}
		return authSaved
	}
	hasPassword := strings.TrimSpace(s.PasswordRef) != ""
	switch {
	case hasKey && hasPassword:
		return authKeyPassword
	case hasKey:
		return authKey
	case hasPassword:
		return authPassword
	default:
		return authSSH
	}
}

type Form struct {
	Kind               formKind
	Editing            bool
	Path               []string // where the form was opened, or the server's current group
	DestPath           []string // group the server will be stored in on save
	TargetID           string
	Title              string
	Fields             []formField
	Focus              int
	Err                string
	Auth               authMode
	PasswordRef        string // legacy per-server keychain reference; never rendered
	PasswordSet        bool   // a secret already exists for PasswordRef
	CredentialID       string // saved credential reference; never rendered
	Credential         string // human-readable selected credential name
	CredentialUsername string // login name supplied by the selected credential
	Original           formSnapshot
}

// formSnapshot captures the raw, editable server fields so cancel can tell
// whether the form actually changed (including an invalid intermediate state).
type formSnapshot struct {
	DisplayName  string
	Host         string
	Port         string
	Username     string
	Auth         authMode
	KeyPath      string
	Password     string
	CredentialID string
	Description  string
	Tags         string
	DestPath     string
}

func (f *Form) snapshot() formSnapshot {
	snap := formSnapshot{
		Auth:         f.Auth,
		CredentialID: f.CredentialID,
		DestPath:     strings.Join(f.DestPath, "/"),
	}
	if f.Kind != formServer || len(f.Fields) <= serverFieldTags {
		return snap
	}
	snap.DisplayName = f.Fields[serverFieldDisplayName].Input.Value()
	snap.Host = f.Fields[serverFieldHost].Input.Value()
	snap.Port = f.Fields[serverFieldPort].Input.Value()
	snap.Username = f.Fields[serverFieldUsername].Input.Value()
	snap.KeyPath = f.Fields[serverFieldKeyPath].Input.Value()
	snap.Password = f.Fields[serverFieldPassword].Input.Value()
	snap.Description = f.Fields[serverFieldDescription].Input.Value()
	snap.Tags = f.Fields[serverFieldTags].Input.Value()
	return snap
}

func (f *Form) isDirty() bool {
	return f != nil && f.Kind == formServer && f.snapshot() != f.Original
}

func newServerForm(path []string, existing *config.Server, width int) *Form {
	f := &Form{
		Kind:     formServer,
		Path:     append([]string(nil), path...),
		DestPath: append([]string(nil), path...),
		Title:    "Add server",
	}
	if existing != nil {
		f.Editing = true
		f.TargetID = existing.ID
		f.Title = "Edit server"
	}

	labels := []string{
		"Display name",
		"Group",
		"Host",
		"Port",
		"Auth",
		"Credential",
		"Username",
		"Password",
		"Key path",
		"Description",
		"Tags",
	}
	keyChoices := discoverSSHKeys()
	placeholders := []string{
		"web-01",
		"",
		"hostname or IP",
		"22",
		"",
		"",
		"login user",
		"blank = prompt at login",
		"~/.ssh/id_ed25519 (tab completes)",
		"short note",
		"web, prod",
	}
	values := []string{"", "", "", "22", "", "", "", "", "", "", ""}
	auth := authSSH
	if existing != nil {
		values = []string{
			existing.DisplayName,
			"",
			existing.Host,
			strconv.Itoa(existing.EffectivePort()),
			"",
			"",
			existing.Username,
			"",
			existing.KeyPath,
			existing.Description,
			strings.Join(existing.Tags, ", "),
		}
		auth = authModeFromServer(*existing)
		f.PasswordRef = existing.PasswordRef
		f.CredentialID = existing.CredentialID
		f.Credential = existing.CredentialID
	}
	f.Auth = auth

	for i, label := range labels {
		if label == "Group" {
			f.Fields = append(f.Fields, formField{Label: label, Kind: fieldGroup})
			continue
		}
		if label == "Auth" {
			f.Fields = append(f.Fields, formField{
				Label:   label,
				Kind:    fieldSelect,
				Options: authModeLabels,
				Value:   int(auth),
			})
			continue
		}
		if label == "Credential" {
			f.Fields = append(f.Fields, formField{Label: label, Kind: fieldCredential})
			continue
		}
		input := textinput.New()
		input.Prompt = ""
		input.Placeholder = placeholders[i]
		input.SetValue(values[i])
		input.SetWidth(fieldWidth(label, width))
		input.CharLimit = 200
		if label == "Port" {
			input.CharLimit = 5
			input.SetWidth(8)
		}
		if label == "Password" {
			input.EchoMode = textinput.EchoPassword
			input.EchoCharacter = '*'
			input.CharLimit = 500
		}
		if label == "Key path" {
			input.ShowSuggestions = true
			input.SetSuggestions(keyChoices)
		}
		f.Fields = append(f.Fields, formField{Label: label, Input: input})
	}
	f.Original = f.snapshot()
	return f
}

func newGroupForm(path []string, existing *config.Group, width int) *Form {
	f := &Form{
		Kind:  formGroup,
		Path:  append([]string(nil), path...),
		Title: "Add group",
	}
	if existing != nil {
		f.Editing = true
		f.TargetID = existing.ID
		f.Title = "Edit group"
	}
	name := textinput.New()
	name.Prompt = ""
	name.Placeholder = "Production"
	name.SetWidth(fieldWidth("Group name", width))
	name.CharLimit = 100

	tags := textinput.New()
	tags.Prompt = ""
	tags.Placeholder = "aws, cloud"
	tags.SetWidth(fieldWidth("Tags", width))
	tags.CharLimit = 200

	if existing != nil {
		name.SetValue(existing.Name)
		tags.SetValue(strings.Join(existing.Tags, ", "))
	}
	f.Fields = append(f.Fields,
		formField{Label: "Group name", Input: name},
		formField{Label: "Tags", Input: tags},
	)
	return f
}

func newCredentialForm(existing *config.Credential, width int) *Form {
	f := &Form{
		Kind:  formCredential,
		Title: "Add credential",
	}
	if existing != nil {
		f.Editing = true
		f.TargetID = existing.ID
		f.Title = "Edit credential"
		f.PasswordRef = existing.PasswordRef
	}

	name := textinput.New()
	name.Prompt = ""
	name.Placeholder = "prod-admin"
	name.SetWidth(fieldWidth("Name", width))
	name.CharLimit = 100

	username := textinput.New()
	username.Prompt = ""
	username.Placeholder = "deploy"
	username.SetWidth(fieldWidth("Username", width))
	username.CharLimit = 100

	if existing != nil {
		name.SetValue(existing.Name)
		username.SetValue(existing.Username)
	}
	f.Fields = append(f.Fields,
		formField{Label: "Name", Input: name},
		formField{Label: "Username", Input: username},
	)
	return f
}

func newSettingsForm(cfg *config.Config, width int) *Form {
	f := &Form{Kind: formSettings, Title: "Settings"}

	ssh := textinput.New()
	ssh.Prompt = ""
	ssh.Placeholder = "ssh (PATH lookup)"
	ssh.SetWidth(fieldWidth("SSH binary", width))
	ssh.CharLimit = 300

	tmux := textinput.New()
	tmux.Prompt = ""
	tmux.Placeholder = "tmux (PATH lookup)"
	tmux.SetWidth(fieldWidth("Tmux binary", width))
	tmux.CharLimit = 300

	aiBaseURL := textinput.New()
	aiBaseURL.Prompt = ""
	aiBaseURL.Placeholder = "https://api.openai.com/v1"
	aiBaseURL.SetWidth(fieldWidth("AI base URL", width))
	aiBaseURL.CharLimit = 500

	aiModel := textinput.New()
	aiModel.Prompt = ""
	aiModel.Placeholder = "gpt-4o-mini"
	aiModel.SetWidth(fieldWidth("AI model", width))
	aiModel.CharLimit = 200

	aiKeyRef := textinput.New()
	aiKeyRef.Prompt = ""
	aiKeyRef.Placeholder = config.DefaultAIKeyRef
	aiKeyRef.SetWidth(fieldWidth("AI key ref", width))
	aiKeyRef.CharLimit = 200

	if cfg != nil {
		ssh.SetValue(strings.TrimSpace(cfg.Settings.SSHBinary))
		tmux.SetValue(strings.TrimSpace(cfg.Settings.TmuxBinary))
		aiBaseURL.SetValue(strings.TrimSpace(cfg.Settings.AIBaseURL))
		aiModel.SetValue(strings.TrimSpace(cfg.Settings.AIModel))
		aiKeyRef.SetValue(strings.TrimSpace(cfg.Settings.AIKeyRef))
	}
	sessionValue := 0
	keyStyleIdx := 0
	typeToSearchIdx := 0
	aiAuditLogIdx := 1
	aiAutoApproveIdx := 0
	if cfg != nil {
		sessionValue = sessionModeValue(cfg.Settings.SessionMode)
		keyStyleIdx = keyStyleValue(cfg.Settings.KeyStyle)
		typeToSearchIdx = typeToSearchValue(cfg.Settings.TypeToSearch)
		aiAuditLogIdx = aiAuditLogValue(cfg.Settings.AIAuditLog)
		aiAutoApproveIdx = aiAutoApproveValue(cfg.Settings.AIAutoApproveReadOnly)
	}
	f.Fields = append(f.Fields,
		formField{Label: "SSH binary", Input: ssh},
		formField{Label: "Tmux binary", Input: tmux},
		formField{
			Label:   "Use tmux",
			Kind:    fieldSelect,
			Options: sessionModeLabels,
			Value:   sessionValue,
		},
		formField{
			Label:   "Key style",
			Kind:    fieldSelect,
			Options: keyStyleLabels,
			Value:   keyStyleIdx,
		},
		formField{
			Label:   "Type to search",
			Kind:    fieldSelect,
			Options: typeToSearchLabels,
			Value:   typeToSearchIdx,
		},
		formField{Label: "AI base URL", Input: aiBaseURL},
		formField{Label: "AI model", Input: aiModel},
		formField{Label: "AI key ref", Input: aiKeyRef},
		formField{
			Label:   "AI audit log",
			Kind:    fieldSelect,
			Options: aiAuditLogLabels,
			Value:   aiAuditLogIdx,
		},
		formField{
			Label:   "AI auto-approve",
			Kind:    fieldSelect,
			Options: aiAutoApproveLabels,
			Value:   aiAutoApproveIdx,
		},
	)
	return f
}

// formLabelWidth is the fixed label column used by the inline field layout.
const formLabelWidth = 14

func fieldWidth(label string, width int) int {
	if width <= 0 {
		width = 80
	}
	if label == "Port" {
		return 8
	}
	limit := width - 2 - formLabelWidth - 3
	if limit < 8 {
		limit = 8
	}
	if limit > 60 {
		limit = 60
	}
	return limit
}

// labelWidth returns the width of the label column for this form.
func (f *Form) labelWidth() int {
	w := 0
	for _, field := range f.Fields {
		if n := len(field.Label); n > w {
			w = n
		}
	}
	if w > formLabelWidth {
		w = formLabelWidth
	}
	return w
}

// fieldVisible reports whether a field is shown for the current auth mode.
func (f *Form) fieldVisible(i int) bool {
	if i < 0 || i >= len(f.Fields) {
		return false
	}
	if f.Kind != formServer {
		return true
	}
	switch i {
	case serverFieldPassword:
		return f.Auth.hasPassword()
	case serverFieldKeyPath:
		return f.Auth.hasKey()
	case serverFieldCredential:
		return f.Auth.hasCredential()
	}
	return true
}

// fieldFocusable reports whether navigation can stop on a visible field. The
// username is read-only while a saved credential supplies it.
func (f *Form) fieldFocusable(i int) bool {
	if !f.fieldVisible(i) {
		return false
	}
	if f.Kind == formServer && i == serverFieldUsername && f.Auth.hasCredential() {
		return false
	}
	return true
}

func (f *Form) visibleFieldIndices() []int {
	out := make([]int, 0, len(f.Fields))
	for i := range f.Fields {
		if f.fieldVisible(i) {
			out = append(out, i)
		}
	}
	return out
}

// formRow is one rendered row in a form: a field, a section gap, or a note.
type formRow struct {
	Field     int
	Separator bool
	Note      string
}

// formRows expands visible fields into rendered rows with section separators.
// Server forms group Connection, Authentication, and Metadata.
func (f *Form) formRows() []formRow {
	var rows []formRow
	for _, idx := range f.visibleFieldIndices() {
		if f.Kind == formServer && (idx == serverFieldAuth || idx == serverFieldDescription) && len(rows) > 0 {
			rows = append(rows, formRow{Field: -1, Separator: true})
		}
		if f.Kind == formSettings && idx == settingsFieldAIBaseURL {
			rows = append(rows, formRow{Field: -1, Note: "⚠ AI is experimental — review every command carefully."})
		}
		rows = append(rows, formRow{Field: idx})
	}
	return rows
}

func (f *Form) focusRowIndex(rows []formRow) int {
	for i, row := range rows {
		if !row.Separator && row.Note == "" && row.Field == f.Focus {
			return i
		}
	}
	return 0
}

func (f *Form) focusPosition(visible []int) int {
	for pos, idx := range visible {
		if idx == f.Focus {
			return pos
		}
	}
	return 0
}

// cycleAuth moves the auth selector by delta, wrapping around.
func (f *Form) cycleAuth(delta int) {
	n := int(f.Auth) + delta
	if n < 0 {
		n = len(authModeLabels) - 1
	}
	if n >= len(authModeLabels) {
		n = 0
	}
	f.Auth = authMode(n)
	if serverFieldAuth < len(f.Fields) {
		f.Fields[serverFieldAuth].Value = n
	}
}

// cycleField moves a select field by delta, wrapping around.
func (f *Form) cycleField(index, delta int) {
	if index < 0 || index >= len(f.Fields) {
		return
	}
	field := &f.Fields[index]
	if field.Kind != fieldSelect || len(field.Options) == 0 {
		return
	}
	field.Value = (field.Value + delta + len(field.Options)) % len(field.Options)
}

func (f *Form) focusCmd(index int) tea.Cmd {
	if len(f.Fields) == 0 {
		return nil
	}
	if index < 0 {
		index = len(f.Fields) - 1
	}
	if index >= len(f.Fields) {
		index = 0
	}

	for k := 0; k < len(f.Fields); k++ {
		j := (index + k) % len(f.Fields)
		if f.fieldFocusable(j) {
			return f.setFocus(j)
		}
	}
	return nil
}

func (f *Form) setFocus(target int) tea.Cmd {
	if f.Focus >= 0 && f.Focus < len(f.Fields) && f.Fields[f.Focus].Kind == fieldText {
		f.Fields[f.Focus].Input.Blur()
	}
	f.Focus = target
	if f.Fields[target].Kind == fieldText {
		return f.Fields[target].Input.Focus()
	}
	return nil
}

// focusStep moves one visible field in the given direction, wrapping around.
func (f *Form) focusStep(dir int) tea.Cmd {
	if len(f.Fields) == 0 {
		return nil
	}
	for k := 1; k <= len(f.Fields); k++ {
		j := f.Focus + dir*k
		j %= len(f.Fields)
		if j < 0 {
			j += len(f.Fields)
		}
		if f.fieldFocusable(j) {
			return f.setFocus(j)
		}
	}
	return nil
}

func (f *Form) next() tea.Cmd {
	return f.focusStep(1)
}

func (f *Form) prev() tea.Cmd {
	return f.focusStep(-1)
}

func (f *Form) keyPathFocused() bool {
	return f.Kind == formServer && f.Auth.hasKey() && f.Focus == serverFieldKeyPath
}

func (f *Form) credentialFocused() bool {
	return f.Kind == formServer && f.Auth.hasCredential() && f.Focus == serverFieldCredential
}

// markPasswordSet updates the inline password field's placeholder to show
// whether a secret already exists in the keychain.
func (f *Form) markPasswordSet(set bool) {
	f.PasswordSet = set
	if f.Kind != formServer || serverFieldPassword >= len(f.Fields) {
		return
	}
	input := &f.Fields[serverFieldPassword].Input
	if set {
		input.Placeholder = "***** already set — type to replace"
	} else {
		input.Placeholder = "blank = prompt at login"
	}
}

// typedPassword returns the password the user entered inline, if any.
func (f *Form) typedPassword() string {
	if f.Kind != formServer || serverFieldPassword >= len(f.Fields) {
		return ""
	}
	return f.Fields[serverFieldPassword].Input.Value()
}

// setCredential records the chosen saved credential for the form.
func (f *Form) setCredential(id, name, username string) {
	f.CredentialID = id
	f.Credential = name
	f.CredentialUsername = username
}

// canCompleteKeyPath reports whether Tab should accept an inline key-path
// completion instead of moving to the next field.
func (f *Form) canCompleteKeyPath() bool {
	if !f.keyPathFocused() || serverFieldKeyPath >= len(f.Fields) {
		return false
	}
	input := f.Fields[serverFieldKeyPath].Input
	suggestion := input.CurrentSuggestion()
	if suggestion == "" || suggestion == input.Value() {
		return false
	}
	return strings.HasPrefix(strings.ToLower(suggestion), strings.ToLower(input.Value()))
}

func (f *Form) resize(width int) {
	for i := range f.Fields {
		if f.Fields[i].Kind != fieldText {
			continue
		}
		f.Fields[i].Input.SetWidth(fieldWidth(f.Fields[i].Label, width))
		if f.Fields[i].Label == "Port" {
			f.Fields[i].Input.SetWidth(8)
		}
	}
}

func (f *Form) serverValue() (config.Server, error) {
	if f.Kind != formServer {
		return config.Server{}, fmt.Errorf("not a server form")
	}
	displayName := strings.TrimSpace(f.Fields[serverFieldDisplayName].Input.Value())
	host := strings.TrimSpace(f.Fields[serverFieldHost].Input.Value())
	portText := strings.TrimSpace(f.Fields[serverFieldPort].Input.Value())
	username := strings.TrimSpace(f.Fields[serverFieldUsername].Input.Value())
	description := strings.TrimSpace(f.Fields[serverFieldDescription].Input.Value())
	tags := parseTags(f.Fields[serverFieldTags].Input.Value())

	var keyPath, passwordRef, credentialID string
	if f.Auth.hasKey() {
		keyPath = strings.TrimSpace(f.Fields[serverFieldKeyPath].Input.Value())
	}
	if f.Auth.hasPassword() {
		passwordRef = strings.TrimSpace(f.PasswordRef)
	}
	if f.Auth.hasCredential() {
		credentialID = strings.TrimSpace(f.CredentialID)
		username = ""
	}

	if displayName == "" {
		return config.Server{}, fmt.Errorf("display name is required")
	}
	if host == "" {
		return config.Server{}, fmt.Errorf("host is required")
	}
	if f.Auth.hasKey() && keyPath == "" {
		return config.Server{}, fmt.Errorf("select a key file or choose a different auth mode")
	}
	if f.Auth.hasCredential() && credentialID == "" {
		return config.Server{}, fmt.Errorf("choose a saved credential or create one first")
	}
	port := config.DefaultSSHPort
	if portText != "" {
		n, err := strconv.Atoi(portText)
		if err != nil {
			return config.Server{}, fmt.Errorf("port must be a number")
		}
		port = n
	}
	if port < 1 || port > 65535 {
		return config.Server{}, fmt.Errorf("port must be between 1 and 65535")
	}

	return config.Server{
		ID:           f.TargetID,
		DisplayName:  displayName,
		Host:         host,
		Port:         port,
		Username:     username,
		KeyPath:      keyPath,
		PasswordRef:  passwordRef,
		CredentialID: credentialID,
		Description:  description,
		Tags:         tags,
	}, nil
}

func (f *Form) groupValue() (string, []string, error) {
	if f.Kind != formGroup {
		return "", nil, fmt.Errorf("not a group form")
	}
	name := strings.TrimSpace(f.Fields[groupFieldName].Input.Value())
	if name == "" {
		return "", nil, fmt.Errorf("group name is required")
	}
	tags := parseTags(f.Fields[groupFieldTags].Input.Value())
	return name, tags, nil
}

func (f *Form) credentialValue() (config.Credential, error) {
	if f.Kind != formCredential {
		return config.Credential{}, fmt.Errorf("not a credential form")
	}
	name := strings.TrimSpace(f.Fields[credentialFieldName].Input.Value())
	if name == "" {
		return config.Credential{}, fmt.Errorf("name is required")
	}
	username := strings.TrimSpace(f.Fields[credentialFieldUsername].Input.Value())
	if username == "" {
		return config.Credential{}, fmt.Errorf("username is required")
	}
	return config.Credential{
		ID:          f.TargetID,
		Name:        name,
		Username:    username,
		PasswordRef: f.PasswordRef,
	}, nil
}

func parseTags(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';'
	})
	seen := map[string]bool{}
	var out []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key := strings.ToLower(part)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, part)
	}
	return out
}

type confirmKind int

const (
	confirmDelete confirmKind = iota
	confirmKillSession
)

type Confirm struct {
	Kind    confirmKind
	Title   string
	Body    string
	Path    []string
	ID      string
	IsGroup bool

	// Session kill payload.
	SessionName  string
	SessionLabel string
	SessionAI    bool
}

// destructiveLabel names the destructive option in the confirmation dialog.
func (c *Confirm) destructiveLabel() string {
	if c == nil {
		return "Delete"
	}
	if c.Kind == confirmKillSession {
		if c.SessionAI {
			return "Kill AI session"
		}
		return "Kill session"
	}
	if c.IsGroup {
		return "Delete group"
	}
	return "Delete server"
}

type secretTarget int

const (
	secretTargetServer secretTarget = iota
	secretTargetCredential
	secretTargetAI
)

type SecretPrompt struct {
	Ref      string
	Target   secretTarget
	TargetID string
	First    textinput.Model
	Second   textinput.Model
	Focus    int
	Err      string
}

func newSecretPrompt(ref, serverID string) *SecretPrompt {
	return newSecretPromptFor(secretTargetServer, ref, serverID)
}

func newCredentialSecretPrompt(ref, credentialID string) *SecretPrompt {
	return newSecretPromptFor(secretTargetCredential, ref, credentialID)
}

func newAISecretPrompt(ref string) *SecretPrompt {
	prompt := newSecretPromptFor(secretTargetAI, ref, "")
	prompt.First.Placeholder = "API key"
	prompt.Second.Placeholder = "Repeat API key"
	return prompt
}

func newSecretPromptFor(target secretTarget, ref, targetID string) *SecretPrompt {
	first := textinput.New()
	first.Prompt = ""
	first.Placeholder = "Password"
	first.EchoMode = textinput.EchoPassword
	first.EchoCharacter = '*'
	first.CharLimit = 500
	first.SetWidth(40)

	second := textinput.New()
	second.Prompt = ""
	second.Placeholder = "Repeat password"
	second.EchoMode = textinput.EchoPassword
	second.EchoCharacter = '*'
	second.CharLimit = 500
	second.SetWidth(40)

	return &SecretPrompt{Ref: ref, Target: target, TargetID: targetID, First: first, Second: second}
}

func (s *SecretPrompt) focusCmd() tea.Cmd {
	if s.Focus == 0 {
		s.Second.Blur()
		return s.First.Focus()
	}
	s.First.Blur()
	return s.Second.Focus()
}
