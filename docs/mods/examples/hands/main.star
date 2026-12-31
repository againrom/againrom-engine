def on_weapon(e):
    if e.by_hand:
        return None
    a = e.settings
    if e.phase == "attack" and not e.current.allowed:
        if fit(e.second):
            return 2
        if fit(e.first):
            return 1
        return None
    if e.phase == "attack" and a.distance and e.current.reach < e.distance:
        if fit(e.second) and e.second.reach >= e.distance:
            return 2
    if (a.magic and e.casting) or e.hero.hp * 100 < e.hero.max_hp * a.low:
        return 1 if fit(e.first) else None
    if a.distance:
        if e.distance <= 2 and fit(e.first):
            return 1
        if e.distance >= 5 and fit(e.second):
            return 2

# A set that lost its weapon may hold a shield alone: no fight with bare hands.
def fit(s):
    return s.ready and s.allowed and s.weapon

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
