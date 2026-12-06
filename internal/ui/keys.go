package ui

import "charm.land/bubbles/v2/key"

type KeyMap struct {
	Up             key.Binding
	Down           key.Binding
	Open           key.Binding
	ForegroundOpen key.Binding
	Back           key.Binding
	Search         key.Binding
	Tags           key.Binding
	AddServer      key.Binding
	AddGroup       key.Binding
	ImportHosts    key.Binding
	Edit           key.Binding
	Delete         key.Binding
	Password       key.Binding
	Credentials    key.Binding
	Refresh        key.Binding
	Reload         key.Binding
	Sessions       key.Binding
	Settings       key.Binding
	Help           key.Binding
	Quit           key.Binding

	Save       key.Binding
	Cancel     key.Binding
	NextField  key.Binding
	PrevField  key.Binding
	AuthPrev   key.Binding
	AuthNext   key.Binding
	Toggle     key.Binding
	Clear      key.Binding
	BrowseKeys key.Binding
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:             key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "move up")),
		Down:           key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "move down")),
		Open:           key.NewBinding(key.WithKeys("enter", "right", "l"), key.WithHelp("enter", "open/connect")),
		ForegroundOpen: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "foreground ssh")),
		Back:           key.NewBinding(key.WithKeys("left", "h", "backspace", "esc"), key.WithHelp("←/h", "go up")),
		Search:         key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		Tags:           key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tags")),
		AddServer:      key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add server")),
		AddGroup:       key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "add group")),
		ImportHosts:    key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "import hosts")),
		Edit:           key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
		Delete:         key.NewBinding(key.WithKeys("d", "delete"), key.WithHelp("d/del", "delete")),
		Password:       key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "set password")),
		Credentials:    key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "credentials")),
		Refresh:        key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh status")),
		Reload:         key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "reload config")),
		Sessions:       key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sessions")),
		Settings:       key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "settings")),
		Help:           key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:           key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Save:           key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "save")),
		Cancel:         key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
		NextField:      key.NewBinding(key.WithKeys("tab", "enter", "down"), key.WithHelp("tab", "next field")),
		PrevField:      key.NewBinding(key.WithKeys("shift+tab", "up"), key.WithHelp("shift+tab", "previous field")),
		AuthPrev:       key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/→", "change auth")),
		AuthNext:       key.NewBinding(key.WithKeys("right", "l", "space"), key.WithHelp("←/→", "change auth")),
		Toggle:         key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle")),
		Clear:          key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "clear tags")),
		BrowseKeys:     key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "browse keys")),
	}
}

func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Open, k.Search, k.Tags, k.AddServer, k.AddGroup, k.Edit, k.Delete, k.Sessions, k.Help, k.Quit}
}

func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Open, k.ForegroundOpen, k.Back},
		{k.Search, k.Tags, k.Refresh, k.Reload, k.Sessions},
		{k.AddServer, k.AddGroup, k.ImportHosts, k.Edit, k.Delete, k.Password, k.Credentials, k.BrowseKeys},
		{k.Settings, k.Help, k.Quit},
	}
}
