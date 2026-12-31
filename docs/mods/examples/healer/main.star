NAME = tr("Healer", "Лекарь")
PRICE = 50
HEAL = 20


def healer(v):
    return ui.window(NAME,
        ui.value(tr("Gold", "Золото"), v.gold),
        ui.value(tr("Health", "Здоровье"), v.hero.hp),
        ui.value(tr("Price", "Цена"), PRICE),
        ui.button("heal", tr("Heal", "Лечить"), on_press=heal))


def heal(p):
    wounds = p.hero.max_hp - p.hero.hp
    if wounds <= 0:
        refuse(tr("This hero is not wounded.", "Этот герой не ранен."))
    pay(PRICE)
    modify_hp(p.hero, min(HEAL, wounds))
    ui.message(tr("The wounds are dressed.", "Раны перевязаны."))


ui.entry("panel", NAME, healer, hero="any")
ui.entry("town", NAME, healer, hero="any")
