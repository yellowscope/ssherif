package ui

import (
	"charm.land/bubbles/v2/key"

	"ssherif/internal/config"
)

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
	AI             key.Binding
	AITechnical    key.Binding
	Watch          key.Binding
	Keys           key.Binding
	Help           key.Binding
	Quit           key.Binding

	New    key.Binding
	Kill   key.Binding
	Clear  key.Binding
	Save   key.Binding
	Cancel key.Binding

	NextField  key.Binding
	PrevField  key.Binding
	AuthPrev   key.Binding
	AuthNext   key.Binding
	Toggle     key.Binding
	BrowseKeys key.Binding
}

func DefaultKeyMap() KeyMap {
	return KeyMapForStyle(config.DefaultKeyStyle)
}

// KeyMapForStyle builds the key bindings for the configured key style. In the
// Ctrl style, action shortcuts require Ctrl while navigation and text input
// stay unmodified. Unknown styles fall back to the default Ctrl style.
func KeyMapForStyle(style string) KeyMap {
	if style != config.KeyStyleSingle {
		style = config.KeyStyleCtrl
	}
	action := func(single, ctrl []string, singleHelp, ctrlHelp, desc string) key.Binding {
		if style == config.KeyStyleSingle {
			return key.NewBinding(key.WithKeys(single...), key.WithHelp(singleHelp, desc))
		}
		return key.NewBinding(key.WithKeys(ctrl...), key.WithHelp(ctrlHelp, desc))
	}

	return KeyMap{
		Up:             key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "move up")),
		Down:           key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "move down")),
		Open:           key.NewBinding(key.WithKeys("enter", "right", "l"), key.WithHelp("enter", "open/connect")),
		ForegroundOpen: action([]string{"f"}, []string{"ctrl+f"}, "f", "ctrl+f", "foreground ssh"),
		Back:           key.NewBinding(key.WithKeys("left", "h", "backspace", "esc"), key.WithHelp("←/h", "go up")),
		Search:         action([]string{"/"}, []string{"ctrl+w", "/"}, "/", "ctrl+w", "search"),
		Tags:           action([]string{"t"}, []string{"ctrl+t"}, "t", "ctrl+t", "tags"),
		AddServer:      action([]string{"a"}, []string{"ctrl+a"}, "a", "ctrl+a", "add server"),
		AddGroup:       action([]string{"g"}, []string{"ctrl+g"}, "g", "ctrl+g", "add group"),
		ImportHosts:    action([]string{"i"}, []string{"ctrl+u"}, "i", "ctrl+u", "import hosts"),
		Edit:           action([]string{"e"}, []string{"ctrl+e"}, "e", "ctrl+e", "edit"),
		Delete:         action([]string{"d", "delete"}, []string{"ctrl+d", "delete"}, "d/del", "ctrl+d/del", "delete"),
		Password:       action([]string{"p"}, []string{"ctrl+p"}, "p", "ctrl+p", "set password"),
		Credentials:    action([]string{"C"}, []string{"ctrl+k"}, "C", "ctrl+k", "credentials"),
		Refresh:        action([]string{"r"}, []string{"ctrl+r"}, "r", "ctrl+r", "refresh status"),
		Reload:         action([]string{"R"}, []string{"ctrl+l"}, "R", "ctrl+l", "reload config"),
		Sessions:       action([]string{"s"}, []string{"ctrl+o"}, "s", "ctrl+o", "sessions"),
		Settings:       action([]string{"S"}, []string{"ctrl+s"}, "S", "ctrl+s", "settings"),
		AI:             action([]string{"A"}, []string{"ctrl+y"}, "A", "ctrl+y", "AI assistant"),
		AITechnical:    key.NewBinding(key.WithKeys("ctrl+t"), key.WithHelp("ctrl+t", "technical breakdown")),
		Watch:          key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "watch")),
		Keys:           action([]string{"f1"}, []string{"f1"}, "F1", "F1", "keys"),
		Help:           action([]string{"f2", "?"}, []string{"f2"}, "F2", "F2", "manual"),
		Quit:           action([]string{"q", "ctrl+c"}, []string{"ctrl+q", "ctrl+c"}, "q", "ctrl+q", "quit"),
		New:            action([]string{"n"}, []string{"ctrl+n"}, "n", "ctrl+n", "new"),
		Kill:           action([]string{"x", "d"}, []string{"ctrl+x"}, "x", "ctrl+x", "kill"),
		Clear:          action([]string{"c"}, []string{"ctrl+x"}, "c", "ctrl+x", "clear tags"),
		Save:           key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "save")),
		Cancel:         key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
		NextField:      key.NewBinding(key.WithKeys("tab", "enter", "down"), key.WithHelp("tab", "next field")),
		PrevField:      key.NewBinding(key.WithKeys("shift+tab", "up"), key.WithHelp("shift+tab", "previous field")),
		AuthPrev:       key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/→", "change auth")),
		AuthNext:       key.NewBinding(key.WithKeys("right", "l", "space"), key.WithHelp("←/→", "change auth")),
		Toggle:         key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle")),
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
		{k.Settings, k.AI, k.Keys, k.Help, k.Quit},
	}
}
