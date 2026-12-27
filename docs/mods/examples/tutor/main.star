def on_cast(e):
    a = e.settings
    mana = e.hero.mana - (e.heal_cost if a.heal else a.reserve)
    risk = a.risk
    lead = a.lead
    zones = a.zones
    ok = [x for x in e.attacks if x.damage and x.cost <= mana and x.friends <= risk and (lead or not x.lead) and (zones or not x.overlap)]
    if not ok:
        return
    floor = max([x.damage for x in ok]) * (100 - a.loss)
    # One number orders by the weaker school, then the weaker victim, then damage.
    school = 1000000000000 if a.train else 0
    victim = 1000000 if a.weak else 0
    top = None
    for x in ok:
        if x.damage * 100 >= floor:
            rank = x.damage - x.level * school - x.hp * victim
            if top == None or rank > top:
                top = rank
                best = x
    return best.pick

title = tr("Mage tactics", "Тактика мага")

def tactics(v):
    return ui.window(title,
        ui.tabs("plan",
            ui.page(title, ui.check("train"), ui.check("weak"), ui.check("lead"),
                ui.check("zones"), ui.check("heal"), ui.slider("reserve")),
            ui.page(tr("Risk limits", "Пределы риска"),
                ui.text(tr("The first game never aims at your own; risk is for the second.", "В первой игре по своим не бьет; риск нужен во второй.")),
                ui.slider("risk"), ui.slider("loss"))),
        ui.button("reset", tr("Reset", "Сброс")))

def on_press(p):
    if p.id == "reset":
        return ui.reset()

ui.entry("book", title, tactics, hero = "mage", key = True)
