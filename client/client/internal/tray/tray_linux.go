//go:build linux

package tray

import (
	"context"
	"errors"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"

	"github.com/carlosrabelo/denali/client/client/internal/instance"
)

const (
	sniPath      = dbus.ObjectPath("/StatusNotifierItem")
	sniInterface = "org.kde.StatusNotifierItem"

	menuPath      = dbus.ObjectPath("/Menu")
	menuInterface = "com.canonical.dbusmenu"

	watcherBus   = "org.kde.StatusNotifierWatcher"
	watcherPath  = dbus.ObjectPath("/StatusNotifierWatcher")
	watcherIface = "org.kde.StatusNotifierWatcher"

	menuIDRoot  int32 = 0
	menuIDOpen  int32 = 1
	menuIDExtra int32 = 2
	menuIDQuit  int32 = 3
)

type sniItem struct {
	menu Menu
}

func (s sniItem) Activate(_, _ int32) *dbus.Error {
	if s.menu.OnOpen != nil {
		go s.menu.OnOpen()
	}
	return nil
}

func (s sniItem) SecondaryActivate(_, _ int32) *dbus.Error {
	return s.Activate(0, 0)
}

func (s sniItem) ContextMenu(_, _ int32) *dbus.Error {
	return nil
}

func (s sniItem) Scroll(_ int32, _ string) *dbus.Error {
	return nil
}

type menuItem struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type menuProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

type menuEvent struct {
	ID        int32
	EventID   string
	Data      dbus.Variant
	Timestamp uint32
}

type dbusMenu struct {
	menu Menu
	mu   sync.Mutex
	rev  uint32
}

func (m *dbusMenu) revision() uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rev == 0 {
		m.rev = 1
	}
	return m.rev
}

func (m *dbusMenu) bump() uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rev == 0 {
		m.rev = 1
	}
	m.rev++
	return m.rev
}

func (m *dbusMenu) entries() map[int32]map[string]dbus.Variant {
	items := map[int32]map[string]dbus.Variant{
		menuIDRoot: {
			"children-display": dbus.MakeVariant("submenu"),
		},
		menuIDOpen: {
			"label": dbus.MakeVariant(openText(m.menu)),
		},
		menuIDQuit: {
			"label": dbus.MakeVariant(quitText(m.menu)),
		},
	}
	if extra := extraText(m.menu); extra != "" {
		items[menuIDExtra] = map[string]dbus.Variant{
			"label": dbus.MakeVariant(extra),
		}
	}
	return items
}

func (m *dbusMenu) buildNode(id, depth int32) menuItem {
	entries := m.entries()
	props := entries[id]
	if props == nil {
		props = map[string]dbus.Variant{}
	}
	node := menuItem{
		ID:       id,
		Props:    props,
		Children: []dbus.Variant{},
	}
	if id != menuIDRoot || depth == 0 {
		return node
	}

	childDepth := depth - 1
	if depth < 0 {
		childDepth = -1
	}
	node.Children = append(node.Children, dbus.MakeVariant(m.buildNode(menuIDOpen, childDepth)))
	if _, ok := entries[menuIDExtra]; ok {
		node.Children = append(node.Children, dbus.MakeVariant(m.buildNode(menuIDExtra, childDepth)))
	}
	node.Children = append(node.Children, dbus.MakeVariant(m.buildNode(menuIDQuit, childDepth)))
	return node
}

func (m *dbusMenu) GetLayout(parentID, recursionDepth int32, _ []string) (uint32, menuItem, *dbus.Error) {
	return m.revision(), m.buildNode(parentID, recursionDepth), nil
}

func (m *dbusMenu) GetGroupProperties(ids []int32, _ []string) ([]menuProps, *dbus.Error) {
	entries := m.entries()
	out := make([]menuProps, 0, len(ids))
	for _, id := range ids {
		if props, ok := entries[id]; ok {
			out = append(out, menuProps{ID: id, Props: props})
		}
	}
	return out, nil
}

func (m *dbusMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	entries := m.entries()
	if props, ok := entries[id]; ok {
		if val, found := props[name]; found {
			return val, nil
		}
	}
	return dbus.Variant{}, nil
}

func (m *dbusMenu) Event(id int32, eventID string, _ dbus.Variant, _ uint32) *dbus.Error {
	if eventID != "clicked" {
		return nil
	}
	switch id {
	case menuIDOpen:
		if m.menu.OnOpen != nil {
			go m.menu.OnOpen()
		}
	case menuIDExtra:
		if m.menu.OnExtra != nil {
			go m.menu.OnExtra()
		}
	case menuIDQuit:
		if m.menu.OnQuit != nil {
			go m.menu.OnQuit()
		}
	}
	return nil
}

func (m *dbusMenu) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	for _, ev := range events {
		_ = m.Event(ev.ID, ev.EventID, ev.Data, ev.Timestamp)
	}
	return []int32{}, nil
}

func (m *dbusMenu) AboutToShow(_ int32) (bool, *dbus.Error) {
	return true, nil
}

func (m *dbusMenu) AboutToShowGroup(_ []int32) ([]int32, []int32, *dbus.Error) {
	return []int32{menuIDRoot}, []int32{}, nil
}

func run(ctx context.Context, menu Menu) error {
	release, already, err := instance.Acquire(menu.OnOpen)
	if err == nil && already {
		return nil
	}
	if release != nil {
		defer release()
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	if err := exportStatusNotifier(conn, menu); err != nil {
		return err
	}
	dm, err := exportMenu(conn, menu)
	if err != nil {
		return err
	}

	if menu.Bind != nil {
		menu.Bind(func() {
			rev := dm.bump()
			_ = conn.Emit(menuPath, menuInterface+".LayoutUpdated", rev, menuIDRoot)
		})
	}

	names := conn.Names()
	if len(names) == 0 {
		return errors.New("dbus connection has no bus name")
	}
	call := conn.Object(watcherBus, watcherPath).Call(watcherIface+".RegisterStatusNotifierItem", 0, names[0])
	if call.Err != nil {
		return call.Err
	}

	<-ctx.Done()
	return nil
}

func exportStatusNotifier(conn *dbus.Conn, menu Menu) error {
	if err := conn.Export(sniItem{menu: menu}, sniPath, sniInterface); err != nil {
		return err
	}
	props, err := prop.Export(conn, sniPath, prop.Map{
		sniInterface: {
			"Category":   {Value: "ApplicationStatus", Emit: prop.EmitConst},
			"Id":         {Value: "denali-client", Emit: prop.EmitConst},
			"Title":      {Value: "Denali", Emit: prop.EmitConst},
			"Status":     {Value: "Active", Emit: prop.EmitConst},
			"IconName":   {Value: "printer-symbolic", Emit: prop.EmitConst},
			"ItemIsMenu": {Value: false, Emit: prop.EmitConst},
			"Menu":       {Value: menuPath, Emit: prop.EmitConst},
		},
	})
	if err != nil {
		return err
	}
	node := &introspect.Node{
		Name: string(sniPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       sniInterface,
				Methods:    introspect.Methods(sniItem{}),
				Properties: props.Introspection(sniInterface),
			},
		},
	}
	return conn.Export(introspect.NewIntrospectable(node), sniPath, "org.freedesktop.DBus.Introspectable")
}

func exportMenu(conn *dbus.Conn, menu Menu) (*dbusMenu, error) {
	dm := &dbusMenu{menu: menu, rev: 1}
	if err := conn.Export(dm, menuPath, menuInterface); err != nil {
		return nil, err
	}
	props, err := prop.Export(conn, menuPath, prop.Map{
		menuInterface: {
			"Version":       {Value: uint32(3), Emit: prop.EmitConst},
			"TextDirection": {Value: "ltr", Emit: prop.EmitConst},
			"Status":        {Value: "normal", Emit: prop.EmitConst},
			"IconThemePath": {Value: []string{}, Emit: prop.EmitConst},
		},
	})
	if err != nil {
		return nil, err
	}
	node := &introspect.Node{
		Name: string(menuPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       menuInterface,
				Methods:    introspect.Methods(dm),
				Properties: props.Introspection(menuInterface),
				Signals: []introspect.Signal{
					{
						Name: "LayoutUpdated",
						Args: []introspect.Arg{
							{Name: "revision", Type: "u"},
							{Name: "parent", Type: "i"},
						},
					},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), menuPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return nil, err
	}
	return dm, nil
}
