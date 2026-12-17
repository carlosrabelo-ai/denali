import json
import sys

try:
    import gi

    gi.require_version("Gtk", "3.0")
    from gi.repository import Gdk, Gtk

    if not Gtk.init_check([])[0]:
        sys.exit(2)
except Exception:
    sys.exit(2)

CSS = b"""
window {
    background-color: #f3f0e8;
    color: #1a2c3a;
}
label {
    color: #1a2c3a;
}
entry {
    background-color: #ffffff;
    color: #1a2c3a;
    border-radius: 6px;
    padding: 6px 10px;
}
button.suggested-action {
    background-image: none;
    background-color: #0f6e56;
    color: #ffffff;
    border-radius: 6px;
    padding: 6px 14px;
}
"""


def main():
    data = json.load(sys.stdin)
    provider = Gtk.CssProvider()
    provider.load_from_data(CSS)
    screen = Gdk.Screen.get_default()
    if screen is not None:
        Gtk.StyleContext.add_provider_for_screen(
            screen, provider, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION
        )

    values = data.get("Values") or {}
    show_pass = bool(data.get("Password"))

    win = Gtk.Dialog(title=data.get("Title") or "Denali")
    win.set_default_size(400, -1)
    win.set_resizable(False)
    win.set_position(Gtk.WindowPosition.CENTER)

    cancel_label = data.get("Cancel") or "Cancel"
    ok_label = data.get("OK") or "OK"
    win.add_button(cancel_label, Gtk.ResponseType.CANCEL)
    ok_btn = win.add_button(ok_label, Gtk.ResponseType.OK)
    ok_btn.get_style_context().add_class("suggested-action")
    win.set_default_response(Gtk.ResponseType.OK)

    box = win.get_content_area()
    box.set_spacing(10)
    box.set_margin_top(16)
    box.set_margin_bottom(12)
    box.set_margin_start(16)
    box.set_margin_end(16)

    lead_text = data.get("Text") or ""
    if lead_text:
        lead = Gtk.Label(label=lead_text)
        lead.set_line_wrap(True)
        lead.set_xalign(0.0)
        box.pack_start(lead, False, False, 0)

    grid = Gtk.Grid(column_spacing=10, row_spacing=8)
    box.pack_start(grid, True, True, 0)

    def add_row(row, label_text, initial, secret=False):
        lbl = Gtk.Label(label=label_text)
        lbl.set_xalign(0.0)
        entry = Gtk.Entry()
        entry.set_hexpand(True)
        entry.set_activates_default(True)
        if initial:
            entry.set_text(initial)
        if secret:
            entry.set_visibility(False)
        grid.attach(lbl, 0, row, 1, 1)
        grid.attach(entry, 1, row, 1, 1)
        return entry

    server_entry = add_row(0, data.get("Server") or "Server", values.get("Server") or "")
    user_entry = add_row(1, data.get("User") or "User", values.get("User") or "")
    pass_entry = None
    if show_pass:
        pass_entry = add_row(
            2, data.get("Password") or "Password", values.get("Password") or "", secret=True
        )

    win.show_all()
    if values.get("Server") and values.get("User") and pass_entry is not None:
        pass_entry.grab_focus()
    elif values.get("Server") and not values.get("User"):
        user_entry.grab_focus()
    else:
        server_entry.grab_focus()

    resp = win.run()
    server = server_entry.get_text()
    user = user_entry.get_text()
    password = pass_entry.get_text() if pass_entry is not None else ""
    win.destroy()

    if resp != Gtk.ResponseType.OK:
        sys.exit(1)

    if show_pass:
        sys.stdout.write(f"{server}\x1f{user}\x1f{password}\n")
    else:
        sys.stdout.write(f"{server}\x1f{user}\n")


if __name__ == "__main__":
    main()
