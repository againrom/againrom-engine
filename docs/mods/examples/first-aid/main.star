PRICE = 50
AID = tr("First aid", "Первая помощь")
MANA = tr("Mana potion", "Зелье маны")
SHORT = tr("Not enough gold", "Не хватает золота")
FULL = tr("Not wounded", "Не ранен")


def aid(v):
    off = None
    if v.gold < PRICE:
        off = SHORT
    elif v.hero.hp >= v.hero.max_hp:
        off = FULL
    return ui.icon("heal", AID, "Potion Big Healing",
                   tip=tr("Dresses the wounds for 50 gold", "Перевязывает раны за 50 золотых"),
                   off=off, on_press=heal)


def heal(p):
    wounds = p.hero.max_hp - p.hero.hp
    if wounds <= 0:
        refuse(tr("This hero is not wounded.", "Этот герой не ранен."))
    pay(PRICE)
    modify_hp(p.hero, wounds)
    ui.message(tr("The wounds are dressed.", "Раны перевязаны."))


def mana(v):
    off = None if v.gold >= PRICE else SHORT
    return ui.icon("buy", MANA, "Potion Big Mana",
                   tip=tr("For 50 gold", "За 50 золотых"),
                   off=off, on_press=buy)


def buy(p):
    pay(PRICE)
    give_item(p.hero, "Potion Big Mana")
    ui.message(tr("The mana potion is in the pack.", "Зелье маны в сумке."))


ui.entry("stats-bottom-left", AID, aid, hero="any")
ui.entry("stats-bottom-right", MANA, mana, hero="any")
