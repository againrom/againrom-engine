def on_training(e):
    if e.miss:
        return e.settings.miss
    return e.settings.taken

title = tr("Practice", "Обучение")

def practice(v):
    return ui.window(title,
        ui.value(tr("Miss (%)", "Промах (%)"), v.settings.miss),
        ui.value(tr("Blow taken (%)", "Полученный удар (%)"), v.settings.taken))

ui.entry("town", title, practice)
