def on_walk_cast(e):
    if not e.settings.walk:
        return
    for s in e.spells:
        if s.word == "Heal":
            for t in s.targets:
                if t.hp * 100 < e.settings.below * t.max_hp:
                    return (s.id, t.id)
    for s in e.spells:
        if s.word == "Haste":
            return (s.id, s.targets[0].id)

title = tr("Help on the march", "Помощь в пути")

def march(v):
    return ui.window(title, ui.check("walk"), ui.slider("below"))

ui.entry("book", title, march, hero = "mage", key = True)
