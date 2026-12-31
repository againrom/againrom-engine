NAME = tr("Vampire", "Вампир")

def on_damage(e):
    a = e.attacker
    if e.party and a.hp > 0 and e.target and e.target.owner != a.owner:
        gain = min(e.damage * e.settings.share // 100, a.max_hp - a.hp)
        if gain > 0:
            modify_hp(a, gain)
            modify_state("drunk", gain, hero=a)
            ui.float_text(a, "+", gain, color=0xff4040)

def page(v):
    return ui.window(NAME, ui.slider("share"),
        ui.value(tr("Health taken", "Выпито здоровья"), v.hero.state.drunk))

ui.entry("hero", NAME, page, hero="any")
