def on_clear_path(e):
    return e.ally == 0 or e.settings.allies == 1

title = tr("Clear a passage", "Расчистить проход")

def passage(v):
    return ui.window(title, ui.check("allies"))

ui.entry("panel", title, passage, key=True)
