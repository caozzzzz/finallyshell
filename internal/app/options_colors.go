package app

import (
	"slices"
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/termcolor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// matchingThemes are the names of the themes holding each word of query,
// of any case, in the order GhosttyThemes sorts them.
func matchingThemes(query string) []string {
	names := terminal.GhosttyThemes()
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return names
	}
	return slices.DeleteFunc(names, func(name string) bool {
		name = strings.ToLower(name)
		for _, w := range words {
			if !strings.Contains(name, w) {
				return true
			}
		}
		return false
	})
}

// colorsPage is the Color scheme page: Ghostty's themes to search and
// choose from, each with its colors, over a preview of the one chosen.
func (a *App) colorsPage(c *ui.Context) {
	st := &a.look
	if !st.themeTargetSet {
		st.themeDark, st.themeTargetSet = c.Theme().Dark, true
	}
	follow := a.settings.TermFollowAppearance
	if ui.Checkbox(c, &follow, locales.TermFollowAppearance()).Changed() {
		a.changeTerminalSettings(func() { a.settings.TermFollowAppearance = follow })
		st.themeDark, st.themeScrolled = c.Theme().Dark, false
	}
	if follow {
		chosen := st.themeDark
		ui.RadioGroup(c, func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Radio(c, &chosen, false, locales.TermLightTheme())
				widgets.Muted(c, themeNameFor(a.settings, false)).SingleLine().Ellipsis("…").MinWidth(0)
			})
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Radio(c, &chosen, true, locales.TermDarkTheme())
				widgets.Muted(c, themeNameFor(a.settings, true)).SingleLine().Ellipsis("…").MinWidth(0)
			})
		}).Gap(6).Label(locales.OptionsColorScheme())
		if chosen != st.themeDark {
			st.themeDark, st.themeScrolled = chosen, false
		}
		widgets.Muted(c, locales.TermFollowAppearanceNote()).FontSize(12)
	}
	current := themeNameFor(a.settings, st.themeDark)
	ui.SearchField(c, &st.themeQuery).Placeholder(locales.SearchThemes()).Label(locales.SearchThemes()).Width(280)
	names := matchingThemes(st.themeQuery)
	row := slices.Index(names, current)
	if !st.themeScrolled && row >= 0 {
		st.themeScrolled = true
		st.themeList.ScrollTo(row, ui.Center)
	}
	st.themeList.Selected = &row
	st.themeList.Key = func(i int) any { return names[i] }
	st.themeList.Label = func(i int) string { return names[i] }
	ui.Column(c).Height(184).Border(1, theme.Border).Radius(6).Clip().Children(func() {
		ui.List(c, &st.themeList, len(names), func(i int) {
			a.themeRow(c, names[i], i == row, follow && !st.themeDark)
		}).Grow(1).Padding(4).Label(locales.OptionsColorScheme()).Children(func() {
			if len(names) == 0 {
				widgets.Muted(c, locales.NoMatchingThemes()).Padding(12, 10)
			}
		})
	})
	if row >= 0 && row < len(names) && names[row] != current {
		name := names[row]
		a.changeTerminalSettings(func() {
			switch {
			case !follow:
				a.settings.TermTheme = orZero(name, config.DefaultTermTheme)
			case st.themeDark:
				a.settings.TermDarkTheme = orZero(name, config.DefaultTermTheme)
			default:
				a.settings.TermLightTheme = orZero(name, config.DefaultTermLightTheme)
			}
		})
	}
	preview := a.termColors()
	if follow {
		preview = a.termColorsFor(st.themeDark)
	}
	a.commandOutputColorsSection(c)
	a.lookPreviewTheme(c, true, preview)
	a.lookFooter(c, locales.ThemesSource(), func() {
		a.settings.TermTheme, a.settings.TermLightTheme, a.settings.TermDarkTheme = "", "", ""
		a.settings.TermFollowAppearance = false
		a.settings.TermHighlightCommands = false
		a.settings.TermCommandColor, a.settings.TermOutputColor = "", ""
		st.cmdColorInput, st.outColorInput = "", ""
		st.themeScrolled = false
	}, !follow && a.settings.TermTheme == "" && a.settings.TermLightTheme == "" && a.settings.TermDarkTheme == "" &&
		!a.settings.TermHighlightCommands && a.settings.TermCommandColor == "" && a.settings.TermOutputColor == "")
}

var (
	commandColorPresets = []string{"#ffd166", "#7dd3fc", "#4ade80", "#f472b6", "#fb923c", "#c084fc"}
	outputColorPresets  = []string{"#a9b1d6", "#e2e8f0", "#cbd5e1", "#bbf7d0", "#fde68a", "#94a3b8"}
)

// commandOutputColorsSection lets the user enable distinct foreground colors
// for typed commands and command output, with preset swatches and hex inputs.
func (a *App) commandOutputColorsSection(c *ui.Context) {
	st := &a.look
	highlight := a.settings.TermHighlightCommands
	if ui.Checkbox(c, &highlight, locales.TermHighlightCommands()).Changed() {
		a.changeTerminalSettings(func() { a.settings.TermHighlightCommands = highlight })
	}
	if !highlight {
		return
	}
	widgets.Muted(c, locales.TermHighlightCommandsNote()).FontSize(12)
	a.colorPickerRow(c, "cmd-color", locales.TermCommandColor(), commandColorHex(a.settings), config.DefaultTermCommandColor, commandColorPresets, &st.cmdColorInput, func(hex string) {
		a.changeTerminalSettings(func() {
			a.settings.TermCommandColor = orZero(hex, config.DefaultTermCommandColor)
		})
	})
	a.colorPickerRow(c, "out-color", locales.TermOutputColor(), outputColorHex(a.settings), config.DefaultTermOutputColor, outputColorPresets, &st.outColorInput, func(hex string) {
		a.changeTerminalSettings(func() {
			a.settings.TermOutputColor = orZero(hex, config.DefaultTermOutputColor)
		})
	})
}

func (a *App) colorPickerRow(c *ui.Context, key, label, active, def string, presets []string, inputBuf *string, onPick func(hex string)) {
	if *inputBuf == "" {
		*inputBuf = active
	}
	ui.Row(c.Key(key)).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(96).SingleLine()
		ui.Box(c).Size(18, 18).Radius(4).Background(ui.Hex(active)).Border(1, theme.Border)
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, hex := range presets {
				borderW := float32(1)
				borderCol := theme.Border
				if hex == active {
					borderW = 2
					borderCol = theme.Accent
				}
				if ui.Box(c.Key(hex)).Size(18, 18).Radius(4).Background(ui.Hex(hex)).
					Border(borderW, borderCol).Cursor(ui.CursorPointer).
					Role(ui.RoleButton).Label(hex).Tooltip(hex).Clicked() {
					*inputBuf = hex
					onPick(hex)
				}
			}
		})
		if ui.TextInput(c, inputBuf).Width(92).Placeholder(def).Label(label).Changed() {
			if norm := termcolor.NormalizeHex(*inputBuf); norm != "" && norm != active {
				onPick(norm)
			}
		}
	})
}

// themeRow is the row of the theme name in the list: its name, and its
// background with its first eight colors.
func (a *App) themeRow(c *ui.Context, name string, chosen, light bool) {
	color := theme.Text
	if chosen {
		color = theme.AccentText
	}
	ui.Row(c).Gap(10).Padding(4, 8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).SingleLine().TextColor(color).Grow(1).MinWidth(0)
		def := config.DefaultTermTheme
		if light {
			def = config.DefaultTermLightTheme
		}
		if name == def {
			ui.Text(c, locales.ThemeDefault()).FontSize(11).TextColor(color.Alpha(0.75))
		}
		th := a.cachedTheme(name)
		if th == nil {
			return
		}
		ui.Row(c).Gap(2).Padding(3).Radius(4).Background(th.Background).Border(1, theme.Border).Children(func() {
			ui.Text(c, "Aa").FontSize(11).TextColor(th.Foreground).Padding(0, 4, 0, 2)
			for _, col := range th.Palette[1:7] {
				ui.Box(c).Size(10, 10).Radius(2).Background(col)
			}
		})
	})
}

// paletteSwatches are the 16 colors of th, as programs number them, in
// two rows: the normal ones over the bright ones.
func paletteSwatches(c *ui.Context, th *terminal.Theme) {
	ui.Column(c).Gap(4).Children(func() {
		for r := range 2 {
			ui.Row(c).Gap(4).Children(func() {
				for i := range 8 {
					n := r*8 + i
					ui.Box(c).Height(22).Grow(1).Basis(0).Radius(3).Background(th.Palette[n]).Center().Children(func() {
						ui.Text(c, strconv.Itoa(n)).FontSize(10).TextColor(contrastText(th.Palette[n]))
					})
				}
			})
		}
	})
}

// contrastText is black or white, whichever reads better on bg.
func contrastText(bg ui.Color) ui.Color {
	if 299*int(bg.R)+587*int(bg.G)+114*int(bg.B) < 140*1000 {
		return ui.Hex("#ffffff")
	}
	return ui.Hex("#000000")
}
