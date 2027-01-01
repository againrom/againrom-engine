# A skeleton leaves a bone to its killer. Five bones buy a ring.
def on_kill(e):
    if e.attacker and e.target.kind == "skeleton":
        give_item(e.attacker, "bone")


def page(v):
    return ui.window(tr("Five bones", "Пять костей"),
                     ui.value(tr("Bones", "Кости"), count_item(v.hero, "bone")),
                     ui.button("trade", tr("Take a ring", "Взять кольцо"), on_press=trade))


def trade(p):
    # The bones go first: without five of them the press stops here.
    take_item(p.hero, "bone", 5)
    give_item(p.hero, "Uncommon Silver Ring")


ui.entry("hero", tr("Bones", "Кости"), page, hero="any")
