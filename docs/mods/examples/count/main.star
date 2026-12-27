title = tr("Monsters killed", "Убито монстров")

def tally(v):
    return ui.window(title, ui.value(title, v.kills), ui.check("show"))

def line(v):
    if v.settings.show:
        return ui.value(title, v.kills)

ui.entry("panel", title, tally, key=True)
ui.hud(line)
