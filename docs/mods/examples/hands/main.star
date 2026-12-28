def on_weapon(e):
    a = e.settings
    if e.phase == "attack" and not e.current.allowed:
        if e.second.ready and e.second.allowed:
            return 2
        if e.first.ready and e.first.allowed:
            return 1
        return None
    if e.phase == "attack" and a.distance and e.current.reach < e.distance:
        if e.second.ready and e.second.allowed and e.second.reach >= e.distance:
            return 2
    if (a.magic and e.casting) or e.hero.hp * 100 < e.hero.max_hp * a.low:
        return 1 if e.first.ready and e.first.allowed else None
    if a.distance:
        if e.distance <= 2 and e.first.ready and e.first.allowed:
            return 1
        if e.distance >= 5 and e.second.ready and e.second.allowed:
            return 2

title = tr("Weapon sets", "Комплекты оружия")

def gear(v):
    return ui.window(title,
        ui.row(ui.kit(1), ui.kit(2)),
        ui.button("swap", tr("Swap I and II", "Поменять I и II")),
        ui.check("distance"), ui.check("magic"), ui.slider("low"))

def on_press(p):
    if p.id == "swap":
        return ui.swap()

ui.entry("inventory", title, gear, hero="any", key=True)
