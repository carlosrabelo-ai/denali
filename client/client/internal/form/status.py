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
frame > border {
    border-color: #d7d2c7;
    border-radius: 6px;
}
button.suggested-action {
    background-image: none;
    background-color: #0f6e56;
    color: #ffffff;
    border-radius: 6px;
    padding: 6px 14px;
}
"""

RESPONSE_STATION = 101
RESPONSE_LEAVE = 102


def main():
    data = json.load(sys.stdin)
    provider = Gtk.CssProvider()
    provider.load_from_data(CSS)
    screen = Gdk.Screen.get_default()
    if screen is not None:
        Gtk.StyleContext.add_provider_for_screen(
            screen, provider, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION
        )

    win = Gtk.Dialog(title=data.get("Title") or "Denali")
    win.set_default_size(460, -1)
    win.set_resizable(False)
    win.set_position(Gtk.WindowPosition.CENTER)

    if data.get("Leave"):
        win.add_button(data["Leave"], RESPONSE_LEAVE)
    if data.get("Station"):
        station_btn = win.add_button(data["Station"], RESPONSE_STATION)
        station_btn.get_style_context().add_class("suggested-action")
    close_label = data.get("Close") or "Close"
    win.add_button(close_label, Gtk.ResponseType.CLOSE)
    win.set_default_response(Gtk.ResponseType.CLOSE)

    box = win.get_content_area()
    box.set_spacing(10)
    box.set_margin_top(16)
    box.set_margin_bottom(12)
    box.set_margin_start(16)
    box.set_margin_end(16)

    for key in ("Text", "Online", "User"):
        val = data.get(key) or ""
        if val:
            lbl = Gtk.Label(label=val)
            lbl.set_line_wrap(True)
            lbl.set_xalign(0.0)
            box.pack_start(lbl, False, False, 0)

    stats = Gtk.Grid(column_spacing=12, row_spacing=4)
    row = 0
    for lbl_key, val_key in (("PagesLabel", "Pages"), ("LimitLabel", "Limit")):
        lbl_text = data.get(lbl_key) or ""
        val_text = data.get(val_key) or ""
        if lbl_text or val_text:
            left = Gtk.Label(label=lbl_text)
            left.set_xalign(0.0)
            right = Gtk.Label(label=val_text)
            right.set_xalign(0.0)
            stats.attach(left, 0, row, 1, 1)
            stats.attach(right, 1, row, 1, 1)
            row += 1
    if row > 0:
        box.pack_start(stats, False, False, 0)

    prints_lbl = data.get("PrintsLabel") or ""
    if prints_lbl:
        hdr = Gtk.Label(label=prints_lbl)
        hdr.set_xalign(0.0)
        box.pack_start(hdr, False, False, 0)

    prints = data.get("Prints") or []
    if prints:
        lines = []
        for item in prints:
            when = item.get("When") or ""
            doc = item.get("Document") or ""
            printer = item.get("Printer") or ""
            pages = item.get("Pages") or ""
            lines.append(f"{when}  {doc}  ({printer})  {pages}".strip())
        tv = Gtk.Label(label="\n".join(lines))
        tv.set_xalign(0.0)
        tv.set_line_wrap(True)
        box.pack_start(tv, False, False, 0)
    else:
        empty = Gtk.Label(label=data.get("Empty") or "")
        empty.set_xalign(0.0)
        box.pack_start(empty, False, False, 0)

    win.show_all()
    resp = win.run()
    win.destroy()

    if resp == RESPONSE_STATION:
        sys.stdout.write("station\n")
    elif resp == RESPONSE_LEAVE:
        sys.stdout.write("leave\n")


if __name__ == "__main__":
    main()
