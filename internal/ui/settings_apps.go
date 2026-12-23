package ui

import (
	"log"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	appIconPixels = 64
	// maxNamedIgnoredApps is how many ignored apps fit with their names.
	maxNamedIgnoredApps = 3
)

// appFace is an app as the user sees it. Without a picture it shows the
// first letter of its name.
type appFace struct {
	Name string
	Tile *mygoui.SVG
	Icon *mygoui.Bitmap
}

func (f appFace) render(c *mygoui.Context, size float32) {
	if f.Tile != nil {
		mygoui.Image(c, f.Tile).Size(size, size).Shrink(0)
		return
	}
	if f.Icon != nil {
		mygoui.Image(c, f.Icon).Size(size, size).Shrink(0)
		return
	}
	letter := "?"
	if r, _ := utf8.DecodeRuneInString(f.Name); r != utf8.RuneError {
		letter = string(unicode.ToUpper(r))
	}
	mygoui.Box(c).Size(size, size).Shrink(0).Center().Radius(size * 0.27).Background(mygoui.Hex("#5d6976")).AccessHidden(true).Children(func() {
		mygoui.Text(c, letter).FontSize(size * 0.55).FontWeight(600).TextColor(mygoui.Hex("#ffffff")).SingleLine()
	})
}

// installedApps holds the apps on this computer and their icons. It asks
// the system on goroutines and answers from what has arrived.
type installedApps struct {
	list   func() ([]domain.SourceApp, error)
	icon   func(path string, size int) ([]byte, error)
	notify func()

	mu    sync.Mutex
	apps  []domain.SourceApp
	icons map[string]*mygoui.Bitmap
}

func (i *installedApps) refresh() {
	go func() {
		apps, err := i.list()
		if err != nil {
			log.Printf("openpaste: list installed apps: %v", err)
			return
		}
		i.mu.Lock()
		i.apps = apps
		i.mu.Unlock()
		i.notify()
	}()
}

func (i *installedApps) all() []domain.SourceApp {
	if i == nil {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.apps
}

// iconFor returns the icon of the app at path, or nil while it loads.
func (i *installedApps) iconFor(path string) *mygoui.Bitmap {
	if i == nil || path == "" {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if bitmap, asked := i.icons[path]; asked {
		return bitmap
	}
	if i.icons == nil {
		i.icons = map[string]*mygoui.Bitmap{}
	}
	i.icons[path] = nil
	go func() {
		data, err := i.icon(path, appIconPixels)
		if err != nil {
			return
		}
		bitmap, err := mygoui.DecodeBitmapScaled(data, appIconPixels)
		if err != nil {
			return
		}
		i.mu.Lock()
		i.icons[path] = bitmap
		i.mu.Unlock()
		i.notify()
	}()
	return nil
}

func sameApp(a, b domain.AppID) bool {
	return strings.EqualFold(string(a), string(b))
}

func containsApp(apps []domain.SourceApp, id domain.AppID) bool {
	return slices.ContainsFunc(apps, func(a domain.SourceApp) bool { return sameApp(a.AppID, id) })
}

func (v *settingsView) appFace(id domain.AppID) appFace {
	for _, apps := range [][]domain.SourceApp{v.hooks.SourceApps, v.hooks.Installed.all()} {
		if i := slices.IndexFunc(apps, func(a domain.SourceApp) bool { return sameApp(a.AppID, id) }); i >= 0 {
			return v.sourceAppFace(apps[i])
		}
	}
	return appFace{Name: string(id)}
}

func (v *settingsView) sourceAppFace(a domain.SourceApp) appFace {
	icon := v.hooks.Bitmaps.Get(a.IconPath, appIconPixels)
	if icon == nil {
		icon = v.hooks.Installed.iconFor(a.AppPath)
	}
	return appFace{Name: sourceAppName(a), Icon: icon}
}

func sourceAppName(a domain.SourceApp) string {
	if name := strings.TrimSpace(a.DisplayName); name != "" {
		return name
	}
	return string(a.AppID)
}

func (v *settingsView) ignoredAppsControl(_ settingsRow, title string) {
	c, ignored := v.c, v.settings.IgnoredApps
	mygoui.Row(c).Key("ignored-apps").Wrap().Justify(mygoui.End).AlignItems(mygoui.Center).Gap(6).MaxWidth(480).Shrink(1).Children(func() {
		for _, id := range ignored {
			v.ignoredAppChip(id, len(ignored) > maxNamedIgnoredApps)
		}
		v.addIgnoredAppButton(title)
	})
}

func (v *settingsView) ignoredAppChip(id domain.AppID, compact bool) {
	c, face := v.c, v.appFace(id)
	chip := mygoui.Row(c).Key("ignored-" + string(id)).Height(32).Shrink(0).Radius(16).AlignItems(mygoui.Center).Background(v.colors.Well).
		Role(mygoui.RoleGroup).Label(face.Name)
	if compact {
		chip.Padding(0, 3, 0, 6).Gap(3).Tooltip(face.Name)
	} else {
		chip.Padding(0, 5, 0, 6).Gap(7)
	}
	chip.Children(func() {
		face.render(c, 22)
		if !compact {
			mygoui.Text(c, face.Name).FontSize(13).TextColor(v.colors.Ink).SingleLine().TruncateMiddle().MaxWidth(190)
		}
		if v.miniButton("remove", removeIcon, 10, 22, i18n.Tf(v.lang, i18n.KeySettingsIgnoredAppRemove, face.Name)).Clicked() {
			v.update(func(s *app.Settings) {
				s.IgnoredApps = slices.DeleteFunc(slices.Clone(s.IgnoredApps), func(other domain.AppID) bool { return sameApp(other, id) })
			})
		}
	})
}

func (v *settingsView) addIgnoredAppButton(title string) {
	c, st := v.c, v.st
	add := mygoui.ButtonBase(c).Key("ignored-add").Height(32).Padding(0, 13, 0, 10).Radius(16).Gap(5).AlignItems(mygoui.Center).
		Border(1, v.colors.WellStrong).Label(i18n.T(v.lang, i18n.KeySettingsIgnoredAppAdd)).FocusRingColor(v.colors.On).HasPopup(mygoui.PopupDialog).Expanded(st.AddingApp)
	if add.Hovered() || st.AddingApp {
		add.Background(v.colors.Well)
	}
	add.Children(func() {
		mygoui.Icon(c, plusIcon).Size(14, 14).TextColor(v.colors.Ink)
		mygoui.Text(c, i18n.T(v.lang, i18n.KeyButtonAdd)).FontSize(13).TextColor(v.colors.Ink).SingleLine()
	})
	if add.Clicked() {
		st.AddingApp = !st.AddingApp
		st.AppQuery, st.AppHighlight, st.AppList = "", 0, mygoui.ListState{}
	}
	mygoui.PopoverBase(c, add, &st.AddingApp, func(panel mygoui.Element) {
		panel.Label(title).Column().Width(280).MarginY(6).Padding(7).Gap(4).Radius(16).Background(v.colors.Popover).
			Shadow(0, 14, 44, 0, mygoui.RGBA(0, 0, 0, 0.34)).Shadow(0, 0, 0, 0.5, v.colors.Edge)
		if id, ok := v.appPicker(panel); ok {
			st.AddingApp = false
			v.update(func(s *app.Settings) { s.IgnoredApps = append(slices.Clone(s.IgnoredApps), id) })
			add.Focus()
		}
	})
}

// appChoice is a line of the list to pick an app from: a heading, or an app.
type appChoice struct {
	Heading string
	App     domain.SourceApp
	AsTyped bool
}

// appChoices lists the apps that match the search and are not ignored yet.
// What the user typed is a choice too when no app on the list is that one.
func appChoices(query string, recent, installed []domain.SourceApp, ignored []domain.AppID, lang i18n.Lang) []appChoice {
	query = strings.TrimSpace(query)
	needle := strings.ToLower(query)
	var choices []appChoice
	exact := false
	add := func(heading i18n.Key, apps, except []domain.SourceApp) {
		first := true
		for _, a := range apps {
			exact = exact || strings.EqualFold(string(a.AppID), query)
			if slices.ContainsFunc(ignored, func(id domain.AppID) bool { return sameApp(id, a.AppID) }) || containsApp(except, a.AppID) {
				continue
			}
			if !strings.Contains(strings.ToLower(sourceAppName(a)), needle) && !strings.Contains(strings.ToLower(string(a.AppID)), needle) {
				continue
			}
			if first {
				choices = append(choices, appChoice{Heading: i18n.T(lang, heading)})
				first = false
			}
			choices = append(choices, appChoice{App: a})
		}
	}
	add(i18n.KeySettingsIgnoredAppRecent, recent, nil)
	add(i18n.KeySettingsIgnoredAppInstalled, installed, recent)

	id, err := domain.ParseAppID(query)
	known := exact || slices.ContainsFunc(ignored, func(other domain.AppID) bool { return sameApp(other, id) })
	// An ID can be part of a listed one, and IDs have a dot in them.
	if err == nil && !known && (len(choices) == 0 || strings.Contains(query, ".")) {
		choices = append(choices, appChoice{App: domain.SourceApp{AppID: id}, AsTyped: true})
	}
	return choices
}

func (v *settingsView) appPicker(panel mygoui.Element) (picked domain.AppID, ok bool) {
	c, st := v.c, v.st
	search := mygoui.TextInput(c.Key("app-search"), &st.AppQuery).FillWidth().Height(32).FontSize(13).Radius(9).
		Placeholder(i18n.T(v.lang, i18n.KeySettingsIgnoredAppSearch)).Label(i18n.T(v.lang, i18n.KeySettingsIgnoredAppSearch)).FocusRingColor(v.colors.On).AutoFocus()
	if search.Changed() {
		st.AppHighlight = 0
		st.AppList.ScrollTo(0, mygoui.Start)
	}
	choices := appChoices(st.AppQuery, v.hooks.SourceApps, v.hooks.Installed.all(), v.settings.IgnoredApps, v.lang)

	var pickable []int
	for i, choice := range choices {
		if choice.Heading == "" {
			pickable = append(pickable, i)
		}
	}
	if len(pickable) == 0 {
		mygoui.Text(c, i18n.T(v.lang, i18n.KeySettingsIgnoredAppNoMatch)).FontSize(13).TextColor(v.colors.Muted).Padding(8, 9)
		return "", false
	}
	st.AppHighlight = min(st.AppHighlight, len(pickable)-1)
	move := 0
	if panel.Shortcut(0, mygoui.KeyDown) {
		move = 1
	}
	if panel.Shortcut(0, mygoui.KeyUp) {
		move = -1
	}
	if move != 0 {
		st.AppHighlight = (st.AppHighlight + move + len(pickable)) % len(pickable)
		st.AppList.ScrollIntoView(pickable[st.AppHighlight])
	}
	if search.Submitted() {
		return choices[pickable[st.AppHighlight]].App.AppID, true
	}

	const rowHeight, headingHeight = 34, 25
	height := float32(0)
	for _, choice := range choices {
		if choice.Heading != "" {
			height += headingHeight
		} else {
			height += rowHeight
		}
	}
	mygoui.List(c.Key("app-choices"), &st.AppList, len(choices), func(i int) {
		choice := choices[i]
		if choice.Heading != "" {
			mygoui.Text(c, choice.Heading).FontSize(12).TextColor(v.colors.Muted).Height(headingHeight).Padding(5, 9, 4, 9).SingleLine()
			return
		}
		face, label := v.sourceAppFace(choice.App), sourceAppName(choice.App)
		if choice.AsTyped {
			label = i18n.Tf(v.lang, i18n.KeySettingsIgnoredAppAsTyped, label)
		}
		row := mygoui.ButtonBase(c).Key("app").FillWidth().Height(rowHeight).Padding(0, 8).Gap(9).Radius(9).Justify(mygoui.Start).AlignItems(mygoui.Center).
			Role(mygoui.RoleOption).Label(label).TabStop(false)
		highlighted := pickable[st.AppHighlight] == i
		row.Selected(highlighted)
		if highlighted {
			search.ActiveDescendant(row)
		}
		if highlighted || row.Hovered() {
			row.Background(v.colors.WellStrong)
		}
		row.Children(func() {
			face.render(c, 22)
			mygoui.Text(c, label).FontSize(13.5).TextColor(v.colors.Ink).Shrink(1).SingleLine().TruncateMiddle()
		})
		if row.Clicked() {
			picked, ok = choice.App.AppID, true
		}
	}).FillWidth().Height(min(height, 236)).Role(mygoui.RoleListBox).Label(i18n.T(v.lang, i18n.KeySettingsIgnoredApps))
	return picked, ok
}
