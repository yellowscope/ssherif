package ui

import "charm.land/lipgloss/v2"

// Styles is the single source of truth for every color and emphasis used by
// the interface. Build it from a palette so light and dark terminals stay
// legible, and pass it through the model instead of styling inside render
// loops.
type Styles struct {
	Brand        lipgloss.Style
	BrandMark    lipgloss.Style
	CrumbCurrent lipgloss.Style
	CrumbParent  lipgloss.Style
	CrumbSep     lipgloss.Style
	Subtle       lipgloss.Style
	Faint        lipgloss.Style
	Accent       lipgloss.Style
	Section      lipgloss.Style
	Body         lipgloss.Style
	Rule         lipgloss.Style
	Frame        lipgloss.Style

	Error  lipgloss.Style
	Notice lipgloss.Style

	Selected lipgloss.Style
	Cursor   lipgloss.Style
	Group    lipgloss.Style
	Server   lipgloss.Style
	Tag      lipgloss.Style
	Details  lipgloss.Style

	StatusUp      lipgloss.Style
	StatusDown    lipgloss.Style
	StatusPending lipgloss.Style
	StatusUnknown lipgloss.Style

	FooterKey  lipgloss.Style
	FooterDesc lipgloss.Style
	FooterSep  lipgloss.Style

	FormLabel   lipgloss.Style
	FormFocused lipgloss.Style
	FormError   lipgloss.Style

	Modal       lipgloss.Style
	ModalBorder lipgloss.Style
	ModalTitle  lipgloss.Style
}

// DefaultStyles builds the palette for the given background. Callers should
// rebuild it from tea.BackgroundColorMsg so light terminals get dark ink
// instead of near-white text on white.
func DefaultStyles(isDark bool) Styles {
	ld := lipgloss.LightDark(isDark)

	ink := ld(lipgloss.Color("#1F2937"), lipgloss.Color("#E5E7EB"))
	muted := ld(lipgloss.Color("#6B7280"), lipgloss.Color("#9CA3AF"))
	faint := ld(lipgloss.Color("#9CA3AF"), lipgloss.Color("#6B7280"))
	accent := ld(lipgloss.Color("#0E7490"), lipgloss.Color("#22D3EE"))
	group := ld(lipgloss.Color("#6D28D9"), lipgloss.Color("#C084FC"))
	tag := ld(lipgloss.Color("#1D4ED8"), lipgloss.Color("#93C5FD"))
	up := ld(lipgloss.Color("#15803D"), lipgloss.Color("#4ADE80"))
	down := ld(lipgloss.Color("#B91C1C"), lipgloss.Color("#F87171"))
	warn := ld(lipgloss.Color("#B45309"), lipgloss.Color("#FBBF24"))

	return Styles{
		Brand:        lipgloss.NewStyle().Bold(true).Foreground(accent),
		BrandMark:    lipgloss.NewStyle().Bold(true).Foreground(accent),
		CrumbCurrent: lipgloss.NewStyle().Bold(true).Foreground(ink),
		CrumbParent:  lipgloss.NewStyle().Foreground(muted),
		CrumbSep:     lipgloss.NewStyle().Foreground(faint),
		Subtle:       lipgloss.NewStyle().Foreground(muted),
		Faint:        lipgloss.NewStyle().Foreground(faint),
		Accent:       lipgloss.NewStyle().Bold(true).Foreground(accent),
		Section:      lipgloss.NewStyle().Bold(true).Foreground(ink),
		Body:         lipgloss.NewStyle().Foreground(ink),
		Rule:         lipgloss.NewStyle().Foreground(faint),
		Frame:        lipgloss.NewStyle().Foreground(faint),

		Error:  lipgloss.NewStyle().Bold(true).Foreground(down),
		Notice: lipgloss.NewStyle().Foreground(up),

		Selected: lipgloss.NewStyle().Bold(true).Foreground(accent),
		Cursor:   lipgloss.NewStyle().Bold(true).Foreground(accent),
		Group:    lipgloss.NewStyle().Bold(true).Foreground(group),
		Server:   lipgloss.NewStyle().Foreground(ink),
		Tag:      lipgloss.NewStyle().Foreground(tag),
		Details:  lipgloss.NewStyle().Foreground(muted),

		StatusUp:      lipgloss.NewStyle().Foreground(up),
		StatusDown:    lipgloss.NewStyle().Foreground(down),
		StatusPending: lipgloss.NewStyle().Foreground(warn),
		StatusUnknown: lipgloss.NewStyle().Foreground(faint),

		FooterKey:  lipgloss.NewStyle().Bold(true).Foreground(accent),
		FooterDesc: lipgloss.NewStyle().Foreground(muted),
		FooterSep:  lipgloss.NewStyle().Foreground(faint),

		FormLabel:   lipgloss.NewStyle().Foreground(muted),
		FormFocused: lipgloss.NewStyle().Bold(true).Foreground(accent),
		FormError:   lipgloss.NewStyle().Bold(true).Foreground(down),

		// No fixed Background: a hard-coded fill clashes with terminal themes
		// and renders inconsistently. The border and padding carry the dialog.
		Modal: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(1, 2),
		ModalBorder: lipgloss.NewStyle().Foreground(accent),
		ModalTitle:  lipgloss.NewStyle().Bold(true).Foreground(accent),
	}
}
