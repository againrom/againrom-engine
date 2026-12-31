def on_kill(e):
    # In a network game every person settles his own relations.
    if e.attacker == None or e.mission == 0 or e.target.owner == 0:
        return
    hero = e.attacker.owner
    side = e.target.owner
    for p in get_players():
        if p.id == hero and not p.human:
            return
        if p.id == side and (p.human or p.units == 0 or p.units > e.settings.left):
            return
    if get_relation(side, hero) == "hostile":
        set_relation(side, hero, "ally")
        set_relation(hero, side, "ally")
        ui.float_text(e.attacker, "Truce", color=0x60ff90)
